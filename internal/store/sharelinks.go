package store

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type shareLinkNode struct {
	Name  string
	Proxy map[string]any
}

func parseShareLinks(body string) []shareLinkNode {
	lines := strings.Split(body, "\n")
	nodes := make([]shareLinkNode, 0, len(lines))
	names := map[string]int{}
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		proxy, name := parseShareLink(line)
		if proxy == nil {
			continue
		}
		if name == "" {
			name = fmt.Sprintf("节点 %d", len(nodes)+1)
		}
		base := name
		if count := names[base]; count > 0 {
			names[base] = count + 1
			name = fmt.Sprintf("%s (%d)", base, count+1)
		} else {
			names[base] = 1
		}
		proxy["name"] = name
		nodes = append(nodes, shareLinkNode{Name: name, Proxy: proxy})
	}
	return nodes
}

func parseShareLink(line string) (map[string]any, string) {
	scheme, payload, ok := strings.Cut(line, "://")
	if !ok {
		return nil, ""
	}
	switch strings.ToLower(scheme) {
	case "vmess":
		return parseVMess(payload)
	case "vless":
		return parseVLESS(line)
	case "trojan":
		return parseTrojan(line)
	case "ss":
		return parseShadowsocks(payload)
	case "ssr":
		return parseShadowsocksR(payload)
	case "hysteria2", "hy2":
		return parseHysteria2(line)
	case "hysteria":
		return parseHysteria(line)
	case "tuic":
		return parseTUIC(line)
	default:
		return nil, ""
	}
}

func parseVMess(payload string) (map[string]any, string) {
	decoded, err := decodeBase64(strings.TrimSpace(payload))
	if err != nil {
		return nil, ""
	}
	var data map[string]any
	if err := json.Unmarshal(decoded, &data); err != nil {
		return nil, ""
	}
	server := anyString(data["add"])
	port := anyInt(data["port"])
	uuid := anyString(data["id"])
	if server == "" || port <= 0 || uuid == "" {
		return nil, ""
	}
	network := strings.ToLower(anyString(data["net"]))
	host := anyString(data["host"])
	path := anyString(data["path"])
	sni := anyString(data["sni"])
	if sni == "" {
		sni = host
	}
	tlsOn := strings.EqualFold(anyString(data["tls"]), "tls") ||
		strings.EqualFold(anyString(data["security"]), "tls") ||
		strings.EqualFold(anyString(data["security"]), "reality")
	proxy := map[string]any{
		"type":    "vmess",
		"server":  server,
		"port":    port,
		"uuid":    uuid,
		"alterId": anyInt(data["aid"]),
		"cipher":  firstNonEmpty(anyString(data["scy"]), anyString(data["security"]), "auto"),
		"udp":     true,
	}
	if network != "" {
		proxy["network"] = normalizeNetwork(network)
	}
	if tlsOn {
		proxy["tls"] = true
		if sni != "" {
			proxy["servername"] = sni
		}
	}
	applyTransport(proxy, network, host, path)
	applyALPN(proxy, anyString(data["alpn"]))
	if fingerprint := firstNonEmpty(anyString(data["fp"]), anyString(data["fingerprint"])); fingerprint != "" {
		proxy["client-fingerprint"] = fingerprint
	}
	if truthy(anyString(data["allowInsecure"])) || truthy(anyString(data["skip-cert-verify"])) {
		proxy["skip-cert-verify"] = true
	}
	return proxy, anyString(data["ps"])
}

func parseVLESS(line string) (map[string]any, string) {
	parsed, err := url.Parse(line)
	if err != nil || parsed.Hostname() == "" {
		return nil, ""
	}
	port := parsePort(parsed.Port())
	if port <= 0 || parsed.User == nil {
		return nil, ""
	}
	uuid := parsed.User.Username()
	if uuid == "" {
		return nil, ""
	}
	query := parsed.Query()
	network := strings.ToLower(firstNonEmpty(query.Get("type"), "tcp"))
	host := firstNonEmpty(query.Get("host"), query.Get("sni"), parsed.Hostname())
	sni := firstNonEmpty(query.Get("sni"), query.Get("peer"), host)
	proxy := map[string]any{
		"type":   "vless",
		"server": parsed.Hostname(),
		"port":   port,
		"uuid":   uuid,
		"udp":    true,
	}
	security := strings.ToLower(query.Get("security"))
	if security == "tls" || security == "reality" {
		proxy["tls"] = true
		proxy["servername"] = sni
	}
	if security == "reality" {
		reality := map[string]any{}
		if publicKey := firstNonEmpty(query.Get("pbk"), query.Get("public-key")); publicKey != "" {
			reality["public-key"] = publicKey
		}
		if shortID := firstNonEmpty(query.Get("sid"), query.Get("short-id")); shortID != "" {
			reality["short-id"] = shortID
		}
		if len(reality) > 0 {
			proxy["reality-opts"] = reality
		}
	}
	if flow := query.Get("flow"); flow != "" {
		proxy["flow"] = flow
	}
	applyTransport(proxy, network, host, firstNonEmpty(query.Get("path"), query.Get("serviceName")))
	applyALPN(proxy, query.Get("alpn"))
	if fingerprint := firstNonEmpty(query.Get("fp"), query.Get("fingerprint")); fingerprint != "" {
		proxy["client-fingerprint"] = fingerprint
	}
	if truthy(query.Get("allowInsecure")) || truthy(query.Get("insecure")) {
		proxy["skip-cert-verify"] = true
	}
	return proxy, parsed.Fragment
}

func parseTrojan(line string) (map[string]any, string) {
	parsed, err := url.Parse(line)
	if err != nil || parsed.Hostname() == "" || parsed.User == nil {
		return nil, ""
	}
	password := parsed.User.Username()
	port := parsePort(parsed.Port())
	if password == "" || port <= 0 {
		return nil, ""
	}
	query := parsed.Query()
	proxy := map[string]any{
		"type":     "trojan",
		"server":   parsed.Hostname(),
		"port":     port,
		"password": password,
		"udp":      true,
	}
	sni := firstNonEmpty(query.Get("sni"), query.Get("peer"), parsed.Hostname())
	if sni != "" {
		proxy["sni"] = sni
	}
	if truthy(query.Get("allowInsecure")) || truthy(query.Get("insecure")) {
		proxy["skip-cert-verify"] = true
	}
	network := strings.ToLower(firstNonEmpty(query.Get("type"), "tcp"))
	applyTransport(proxy, network, firstNonEmpty(query.Get("host"), query.Get("sni")), firstNonEmpty(query.Get("path"), query.Get("serviceName")))
	applyALPN(proxy, query.Get("alpn"))
	if fingerprint := firstNonEmpty(query.Get("fp"), query.Get("fingerprint")); fingerprint != "" {
		proxy["client-fingerprint"] = fingerprint
	}
	return proxy, parsed.Fragment
}

func parseShadowsocks(payload string) (map[string]any, string) {
	fragment := ""
	if before, after, ok := strings.Cut(payload, "#"); ok {
		payload = before
		if decoded, err := url.QueryUnescape(after); err == nil {
			fragment = decoded
		} else {
			fragment = after
		}
	}
	if _, _, ok := strings.Cut(payload, "@"); !ok {
		decoded, err := decodeBase64(payload)
		if err != nil {
			return nil, ""
		}
		payload = string(decoded)
	}
	parsed, err := url.Parse("ss://" + payload)
	if err != nil || parsed.Hostname() == "" || parsed.User == nil {
		return nil, ""
	}
	method := parsed.User.Username()
	password, hasPassword := parsed.User.Password()
	if !hasPassword {
		decoded, err := decodeBase64(method)
		if err != nil {
			return nil, ""
		}
		method, password, hasPassword = strings.Cut(string(decoded), ":")
	}
	port := parsePort(parsed.Port())
	if !hasPassword || method == "" || password == "" || port <= 0 {
		return nil, ""
	}
	proxy := map[string]any{
		"type":     "ss",
		"server":   parsed.Hostname(),
		"port":     port,
		"cipher":   method,
		"password": password,
		"udp":      true,
	}
	if plugin := parsed.Query().Get("plugin"); plugin != "" {
		if name, opts := shadowsocksPlugin(plugin); name != "" {
			proxy["plugin"] = name
			if len(opts) > 0 {
				proxy["plugin-opts"] = opts
			}
		}
	}
	return proxy, fragment
}

func shadowsocksPlugin(value string) (string, map[string]any) {
	parts := strings.Split(value, ";")
	if len(parts) == 0 {
		return "", nil
	}
	name := strings.ToLower(strings.TrimSpace(parts[0]))
	values := map[string]string{}
	for _, part := range parts[1:] {
		key, val, ok := strings.Cut(part, "=")
		if ok {
			values[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(val)
		}
	}
	switch name {
	case "obfs-local", "simple-obfs", "obfs":
		opts := map[string]any{}
		if mode := firstNonEmpty(values["obfs"], values["mode"]); mode != "" {
			opts["mode"] = mode
		}
		if host := firstNonEmpty(values["obfs-host"], values["host"]); host != "" {
			opts["host"] = host
		}
		return "obfs", opts
	case "v2ray-plugin":
		opts := map[string]any{"mode": firstNonEmpty(values["mode"], "websocket")}
		if host := values["host"]; host != "" {
			opts["host"] = host
		}
		if path := values["path"]; path != "" {
			opts["path"] = path
		}
		if strings.Contains(value, "tls") {
			opts["tls"] = true
		}
		return "v2ray-plugin", opts
	default:
		return "", nil
	}
}

func parseShadowsocksR(payload string) (map[string]any, string) {
	decoded, err := decodeBase64(strings.TrimSpace(payload))
	if err != nil {
		return nil, ""
	}
	main, rawQuery, _ := strings.Cut(string(decoded), "/?")
	parts := strings.SplitN(main, ":", 6)
	if len(parts) != 6 {
		return nil, ""
	}
	port := parsePort(parts[1])
	passwordRaw := parts[5]
	if decodedPassword, err := decodeBase64(passwordRaw); err == nil {
		passwordRaw = string(decodedPassword)
	}
	if parts[0] == "" || port <= 0 || passwordRaw == "" {
		return nil, ""
	}
	query, _ := url.ParseQuery(rawQuery)
	proxy := map[string]any{
		"type":     "ssr",
		"server":   parts[0],
		"port":     port,
		"protocol": parts[2],
		"cipher":   parts[3],
		"obfs":     parts[4],
		"password": passwordRaw,
		"udp":      true,
	}
	if value := decodeText(query.Get("obfsparam")); value != "" {
		proxy["obfs-param"] = value
	}
	if value := decodeText(query.Get("protoparam")); value != "" {
		proxy["protocol-param"] = value
	}
	return proxy, decodeText(query.Get("remarks"))
}

func parseHysteria2(line string) (map[string]any, string) {
	parsed, err := url.Parse(line)
	if err != nil || parsed.Hostname() == "" || parsed.User == nil {
		return nil, ""
	}
	port := parsePort(parsed.Port())
	password := parsed.User.Username()
	if port <= 0 || password == "" {
		return nil, ""
	}
	query := parsed.Query()
	proxy := map[string]any{
		"type":     "hysteria2",
		"server":   parsed.Hostname(),
		"port":     port,
		"password": password,
	}
	if sni := firstNonEmpty(query.Get("sni"), query.Get("peer")); sni != "" {
		proxy["sni"] = sni
	}
	if truthy(query.Get("insecure")) || truthy(query.Get("allowInsecure")) {
		proxy["skip-cert-verify"] = true
	}
	if obfs := query.Get("obfs"); obfs != "" {
		proxy["obfs"] = obfs
		if password := query.Get("obfs-password"); password != "" {
			proxy["obfs-password"] = password
		}
	}
	if up := query.Get("up"); up != "" {
		proxy["up"] = up
	}
	if down := query.Get("down"); down != "" {
		proxy["down"] = down
	}
	applyALPN(proxy, query.Get("alpn"))
	return proxy, parsed.Fragment
}

func parseHysteria(line string) (map[string]any, string) {
	parsed, err := url.Parse(line)
	if err != nil || parsed.Hostname() == "" {
		return nil, ""
	}
	port := parsePort(parsed.Port())
	if port <= 0 {
		return nil, ""
	}
	query := parsed.Query()
	proxy := map[string]any{
		"type":   "hysteria",
		"server": parsed.Hostname(),
		"port":   port,
	}
	if auth := firstNonEmpty(query.Get("auth"), query.Get("auth_str")); auth != "" {
		proxy["auth_str"] = auth
	}
	if up := firstNonEmpty(query.Get("upmbps"), query.Get("up")); up != "" {
		proxy["up"] = up
	}
	if down := firstNonEmpty(query.Get("downmbps"), query.Get("down")); down != "" {
		proxy["down"] = down
	}
	if obfs := query.Get("obfs"); obfs != "" {
		proxy["obfs"] = obfs
	}
	if peer := firstNonEmpty(query.Get("peer"), query.Get("sni")); peer != "" {
		proxy["sni"] = peer
	}
	if truthy(query.Get("insecure")) || truthy(query.Get("allowInsecure")) {
		proxy["skip-cert-verify"] = true
	}
	applyALPN(proxy, query.Get("alpn"))
	return proxy, parsed.Fragment
}

func parseTUIC(line string) (map[string]any, string) {
	parsed, err := url.Parse(line)
	if err != nil || parsed.Hostname() == "" || parsed.User == nil {
		return nil, ""
	}
	port := parsePort(parsed.Port())
	uuid := parsed.User.Username()
	password, _ := parsed.User.Password()
	if port <= 0 || uuid == "" {
		return nil, ""
	}
	query := parsed.Query()
	proxy := map[string]any{
		"type":   "tuic",
		"server": parsed.Hostname(),
		"port":   port,
		"uuid":   uuid,
	}
	if password != "" {
		proxy["password"] = password
	}
	if congestion := firstNonEmpty(query.Get("congestion_control"), query.Get("congestion-controller")); congestion != "" {
		proxy["congestion-controller"] = congestion
	}
	if mode := firstNonEmpty(query.Get("udp_relay_mode"), query.Get("udp-relay-mode")); mode != "" {
		proxy["udp-relay-mode"] = mode
	}
	if truthy(query.Get("reduce_rtt")) || truthy(query.Get("reduce-rtt")) {
		proxy["reduce-rtt"] = true
	}
	if sni := firstNonEmpty(query.Get("sni"), query.Get("peer")); sni != "" {
		proxy["sni"] = sni
	}
	if truthy(query.Get("allow_insecure")) || truthy(query.Get("allowInsecure")) {
		proxy["skip-cert-verify"] = true
	}
	applyALPN(proxy, query.Get("alpn"))
	return proxy, parsed.Fragment
}

func applyTransport(proxy map[string]any, network, host, path string) {
	switch normalizeNetwork(network) {
	case "ws":
		opts := map[string]any{}
		if path != "" {
			opts["path"] = path
		}
		if host != "" {
			opts["headers"] = map[string]any{"Host": host}
		}
		if len(opts) > 0 {
			proxy["ws-opts"] = opts
		}
	case "grpc":
		if path != "" {
			proxy["grpc-opts"] = map[string]any{"grpc-service-name": strings.TrimPrefix(path, "/")}
		}
	case "h2":
		opts := map[string]any{}
		if path != "" {
			opts["path"] = path
		}
		if host != "" {
			opts["host"] = []any{host}
		}
		if len(opts) > 0 {
			proxy["h2-opts"] = opts
		}
	}
}

func normalizeNetwork(network string) string {
	switch strings.ToLower(network) {
	case "websocket":
		return "ws"
	case "httpupgrade":
		return "http"
	case "http", "ws", "grpc", "h2", "quic":
		return strings.ToLower(network)
	default:
		return ""
	}
}

func applyALPN(proxy map[string]any, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	parts := strings.Split(value, ",")
	alpn := make([]any, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			alpn = append(alpn, part)
		}
	}
	if len(alpn) > 0 {
		proxy["alpn"] = alpn
	}
}

func shareLinksToMinimalYAMLObject(body string) (string, bool) {
	nodes := parseShareLinks(body)
	if len(nodes) == 0 {
		return "", false
	}
	proxies := make([]any, 0, len(nodes))
	members := make([]any, 0, len(nodes)+1)
	for _, node := range nodes {
		proxies = append(proxies, node.Proxy)
		members = append(members, node.Name)
	}
	members = append(members, "DIRECT")
	config := map[string]any{
		"proxies": proxies,
		"proxy-groups": []any{map[string]any{
			"name":    "PROXY",
			"type":    "select",
			"proxies": members,
		}},
		"rules": []any{"MATCH,PROXY"},
	}
	data, err := yaml.Marshal(config)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func anyString(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	default:
		return ""
	}
}

func anyInt(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case json.Number:
		n, _ := typed.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(typed))
		return n
	default:
		return 0
	}
}

func parsePort(value string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(value))
	if n <= 0 || n > 65535 {
		return 0
	}
	return n
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func decodeText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if decoded, err := decodeBase64(value); err == nil {
		return string(decoded)
	}
	if decoded, err := url.QueryUnescape(value); err == nil {
		return decoded
	}
	return value
}
