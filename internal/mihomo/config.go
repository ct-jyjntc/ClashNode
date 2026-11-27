package mihomo

import (
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"

	"github.com/ct-jyjntc/clashnode/internal/model"
	"gopkg.in/yaml.v3"
)

var builtinTargets = map[string]bool{
	"DIRECT": true, "REJECT": true, "REJECT-DROP": true,
	"PASS": true, "COMPATIBLE": true,
}

var matchRule = regexp.MustCompile(`(?i)^MATCH\b`)

func BuildConfig(profileYAML string, settings model.Settings, secret string, profile model.Profile) ([]byte, []string, error) {
	base := map[string]any{
		"proxies":      []any{},
		"proxy-groups": []any{},
		"rules":        []any{"MATCH,DIRECT"},
	}
	if strings.TrimSpace(profileYAML) != "" {
		var parsed map[string]any
		if err := yaml.Unmarshal([]byte(profileYAML), &parsed); err != nil {
			return nil, nil, fmt.Errorf("订阅 YAML 无效: %w", err)
		}
		if parsed != nil {
			base = parsed
		}
	}

	delete(base, "external-ui")
	delete(base, "external-ui-url")
	delete(base, "external-ui-name")

	base["mixed-port"] = settings.MixedPort
	base["allow-lan"] = settings.AllowLan
	base["mode"] = string(settings.Mode)
	base["log-level"] = settings.LogLevel
	base["external-controller"] = settings.ExternalController
	base["secret"] = secret
	base["ipv6"] = settings.IPv6
	base["unified-delay"] = settings.UnifiedDelay
	base["tcp-concurrent"] = settings.TCPConcurrent
	base["find-process-mode"] = settings.FindProcessMode
	base["keep-alive-interval"] = settings.KeepAliveInterval
	base["geodata-loader"] = settings.GeodataLoader

	if settings.GlobalUA != "" {
		base["global-ua"] = settings.GlobalUA
	}
	setOrDeletePort(base, "port", settings.Ports.Port)
	setOrDeletePort(base, "socks-port", settings.Ports.SocksPort)
	setOrDeletePort(base, "redir-port", settings.Ports.RedirPort)
	setOrDeletePort(base, "tproxy-port", settings.Ports.TproxyPort)

	tun := map[string]any{}
	if prev, ok := asMap(base["tun"]); ok {
		tun = prev
	}
	tun["enable"] = settings.Tun
	if _, ok := tun["stack"]; !ok {
		tun["stack"] = "mixed"
	}
	tun["auto-route"] = true
	tun["auto-detect-interface"] = true
	if _, ok := tun["dns-hijack"]; !ok {
		tun["dns-hijack"] = []any{"any:53"}
	}
	tun["device"] = "ClashNode"
	if _, ok := tun["strict-route"]; !ok {
		tun["strict-route"] = false
	}
	if runtime.GOOS == "windows" {
		if _, ok := tun["auto-redirect"]; !ok {
			tun["auto-redirect"] = true
		}
	}
	delete(tun, "route-address")
	base["tun"] = tun

	hasProfileDNS := false
	if dns, ok := asMap(base["dns"]); ok && len(dns) > 0 {
		hasProfileDNS = true
	}
	if settings.DNS.OverrideProfile || !hasProfileDNS {
		base["dns"] = dnsBlock(settings.DNS)
	} else if !settings.DNS.Enable {
		if dns, ok := asMap(base["dns"]); ok {
			dns["enable"] = false
			base["dns"] = dns
		}
	}

	if settings.GeoxURL.GeoIP != "" || settings.GeoxURL.GeoSite != "" || settings.GeoxURL.MMDB != "" || settings.GeoxURL.ASN != "" {
		base["geox-url"] = map[string]any{
			"geoip":   settings.GeoxURL.GeoIP,
			"geosite": settings.GeoxURL.GeoSite,
			"mmdb":    settings.GeoxURL.MMDB,
			"asn":     settings.GeoxURL.ASN,
		}
	}

	if len(profile.CustomProxies) > 0 {
		mergeCustomProxies(base, profile.CustomProxies)
	}
	if len(profile.CustomProxyProviders) > 0 {
		mergeCustomProviders(base, profile.CustomProxyProviders)
	}
	if len(profile.CustomProxyGroups) > 0 {
		mergeCustomGroups(base, profile.CustomProxyGroups)
	}

	prepend := profile.CustomRules
	if len(prepend) == 0 {
		prepend = profile.PrependRules
	}
	applyRules(base, settings.GlobalPrependRules, prepend, profile.AppendRules)

	profileBlock := map[string]any{}
	if prev, ok := asMap(base["profile"]); ok {
		profileBlock = prev
	}
	profileBlock["store-selected"] = false
	base["profile"] = profileBlock

	warnings := sanitizeProxyGraph(base)
	out, err := yaml.Marshal(base)
	if err != nil {
		return nil, warnings, err
	}
	return out, warnings, nil
}

func setOrDeletePort(base map[string]any, key string, port int) {
	if port > 0 {
		base[key] = port
	} else {
		delete(base, key)
	}
}

func dnsBlock(dns model.DNSSettings) map[string]any {
	def := []string{"223.5.5.5", "8.8.8.8"}
	ns := []string{"https://doh.pub/dns-query", "https://dns.alidns.com/dns-query"}
	if len(dns.DefaultNameserver) > 0 {
		def = dns.DefaultNameserver
	}
	if len(dns.Nameserver) > 0 {
		ns = dns.Nameserver
	}
	out := map[string]any{
		"enable":             dns.Enable,
		"ipv6":               false,
		"enhanced-mode":      dns.EnhancedMode,
		"fake-ip-range":      dns.FakeIPRange,
		"default-nameserver": def,
		"nameserver":         ns,
	}
	if len(dns.Fallback) > 0 {
		out["fallback"] = dns.Fallback
		out["fallback-filter"] = map[string]any{
			"geoip":  true,
			"ipcidr": []any{"240.0.0.0/4", "0.0.0.0/32"},
		}
	}
	return out
}

func mergeCustomProxies(base map[string]any, custom []map[string]any) {
	proxies, _ := asSlice(base["proxies"])
	out := append([]any(nil), proxies...)
	for _, node := range custom {
		name, _ := node["name"].(string)
		if name == "" {
			continue
		}
		replaced := false
		for i, existing := range out {
			m, ok := asMap(existing)
			if !ok || m["name"] != name {
				continue
			}
			for k, v := range node {
				m[k] = v
			}
			out[i] = m
			replaced = true
			break
		}
		if !replaced {
			out = append(out, node)
		}
	}
	base["proxies"] = out
}

func mergeCustomProviders(base map[string]any, custom map[string]map[string]any) {
	providers, _ := asMap(base["proxy-providers"])
	if providers == nil {
		providers = map[string]any{}
	}
	for name, provider := range custom {
		if name == "" {
			continue
		}
		if prev, ok := asMap(providers[name]); ok {
			for k, v := range provider {
				prev[k] = v
			}
			providers[name] = prev
		} else {
			providers[name] = provider
		}
	}
	base["proxy-providers"] = providers
}

func mergeCustomGroups(base map[string]any, custom []map[string]any) {
	groups, _ := asSlice(base["proxy-groups"])
	out := append([]any(nil), groups...)
	for _, group := range custom {
		name, _ := group["name"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		entry := make(map[string]any, len(group)+2)
		for key, value := range group {
			entry[key] = value
		}
		typeName, _ := entry["type"].(string)
		if typeName == "" {
			entry["type"] = "select"
		}
		if _, ok := entry["proxies"]; !ok {
			entry["proxies"] = []any{}
		}
		typeName, _ = entry["type"].(string)
		if typeName == "url-test" || typeName == "fallback" || typeName == "load-balance" {
			if _, ok := entry["url"]; !ok {
				entry["url"] = "http://www.gstatic.com/generate_204"
			}
			if _, ok := entry["interval"]; !ok {
				entry["interval"] = 300
			}
		}
		replaced := false
		for i, existing := range out {
			m, ok := asMap(existing)
			if !ok || m["name"] != name {
				continue
			}
			for k, v := range entry {
				m[k] = v
			}
			out[i] = m
			replaced = true
			break
		}
		if !replaced {
			out = append(out, entry)
		}
	}
	base["proxy-groups"] = out
}

func applyRules(base map[string]any, globalPrepend, prepend, appendRules []string) {
	raw, _ := asSlice(base["rules"])
	rules := make([]string, 0, len(raw)+len(globalPrepend)+len(prepend)+len(appendRules))
	for _, item := range raw {
		if value, ok := item.(string); ok && strings.TrimSpace(value) != "" {
			rules = append(rules, strings.TrimSpace(value))
		}
	}
	if len(rules) == 0 {
		rules = []string{"MATCH,DIRECT"}
	}
	head := make([]string, 0, len(globalPrepend)+len(prepend))
	for _, item := range append(append([]string{}, globalPrepend...), prepend...) {
		if item = strings.TrimSpace(item); item != "" {
			head = append(head, item)
		}
	}
	rules = append(head, rules...)

	tail := make([]string, 0, len(appendRules))
	for _, item := range appendRules {
		if item = strings.TrimSpace(item); item != "" {
			tail = append(tail, item)
		}
	}
	if len(tail) > 0 {
		matchIndex := -1
		for i := len(rules) - 1; i >= 0; i-- {
			if matchRule.MatchString(rules[i]) {
				matchIndex = i
				break
			}
		}
		if matchIndex >= 0 {
			next := make([]string, 0, len(rules)+len(tail))
			next = append(next, rules[:matchIndex]...)
			next = append(next, tail...)
			next = append(next, rules[matchIndex:]...)
			rules = next
		} else {
			rules = append(rules, tail...)
		}
	}
	out := make([]any, len(rules))
	for i, item := range rules {
		out[i] = item
	}
	base["rules"] = out
}

func sanitizeProxyGraph(base map[string]any) []string {
	warnings := make([]string, 0)
	proxies, _ := asSlice(base["proxies"])
	groups, _ := asSlice(base["proxy-groups"])
	providers, _ := asMap(base["proxy-providers"])

	known := map[string]bool{}
	for name := range builtinTargets {
		known[name] = true
	}
	for _, raw := range proxies {
		if item, ok := asMap(raw); ok {
			if name, _ := item["name"].(string); name != "" {
				known[name] = true
			}
		}
	}
	for _, raw := range groups {
		if item, ok := asMap(raw); ok {
			if name, _ := item["name"].(string); name != "" {
				known[name] = true
			}
		}
	}
	for name := range providers {
		known[name] = true
	}

	missing := map[string]bool{}
	for _, raw := range groups {
		group, ok := asMap(raw)
		if !ok {
			continue
		}
		members, _ := asSlice(group["proxies"])
		for _, rawName := range members {
			name, _ := rawName.(string)
			if name != "" && !known[name] {
				missing[name] = true
			}
		}
	}
	for name := range missing {
		groups = append(groups, map[string]any{
			"name": name, "type": "select", "proxies": []any{"DIRECT", "REJECT"},
		})
		known[name] = true
		warnings = append(warnings, fmt.Sprintf("缺少节点/策略组 %q，已补为 DIRECT/REJECT", name))
	}

	for _, raw := range groups {
		group, ok := asMap(raw)
		if !ok {
			continue
		}
		members, _ := asSlice(group["proxies"])
		use, _ := asSlice(group["use"])
		filtered := make([]any, 0, len(members))
		for _, member := range members {
			name, _ := member.(string)
			if known[name] {
				filtered = append(filtered, name)
			}
		}
		if len(filtered) == 0 && len(use) == 0 {
			group["proxies"] = []any{"DIRECT"}
			warnings = append(warnings, fmt.Sprintf("策略组 %q 没有有效节点，回退到 DIRECT", group["name"]))
		} else if len(filtered) != len(members) {
			group["proxies"] = filtered
		}
	}
	base["proxy-groups"] = groups
	if len(proxies) == 0 && len(groups) == 0 {
		base["proxy-groups"] = []any{map[string]any{
			"name": "PROXY", "type": "select", "proxies": []any{"DIRECT", "REJECT"},
		}}
		warnings = append(warnings, "订阅没有节点，已创建空 PROXY 策略组")
	}
	return warnings
}

func asMap(v any) (map[string]any, bool) {
	switch value := v.(type) {
	case map[string]any:
		return value, true
	case map[any]any:
		out := make(map[string]any, len(value))
		for k, v := range value {
			out[fmt.Sprint(k)] = v
		}
		return out, true
	default:
		return nil, false
	}
}

func asSlice(v any) ([]any, bool) {
	switch value := v.(type) {
	case []any:
		return value, true
	default:
		return nil, false
	}
}

func BuildMinimalConfig(settings model.Settings, secret string) ([]byte, error) {
	out, _, err := BuildConfig("", settings, secret, model.Profile{})
	return out, err
}

func ValidateConfigYAML(data []byte) error {
	var parsed map[string]any
	if err := yaml.Unmarshal(data, &parsed); err != nil {
		return err
	}
	if parsed == nil {
		return errors.New("empty YAML")
	}
	return nil
}
