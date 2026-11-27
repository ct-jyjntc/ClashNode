package store

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestShareLinksToMinimalYAMLBuildsUsableProxies(t *testing.T) {
	ssUser := base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:pass"))
	vmess := base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"VMess Node","add":"vmess.example.com","port":"443","id":"11111111-1111-1111-1111-111111111111","aid":"0","scy":"auto","net":"ws","host":"vmess.example.com","path":"/ws","tls":"tls","sni":"vmess.example.com"}`))
	body := strings.Join([]string{
		"ss://" + ssUser + "@ss.example.com:8388#SS%20Node",
		"vless://22222222-2222-2222-2222-222222222222@vless.example.com:443?security=tls&type=ws&path=%2Fws&host=vless.example.com#VLESS%20Node",
		"trojan://p%40ss@trojan.example.com:443?sni=trojan.example.com#Trojan%20Node",
		"vmess://" + vmess,
		"hysteria2://secret@hy2.example.com:443?sni=hy2.example.com&insecure=1#HY2%20Node",
		"tuic://33333333-3333-3333-3333-333333333333:secret@tuic.example.com:443?sni=tuic.example.com#TUIC%20Node",
	}, "\n")

	converted := shareLinksToMinimalYAML(body)
	if err := validateConfig(converted); err != nil {
		t.Fatalf("converted YAML is invalid: %v\n%s", err, converted)
	}
	var config map[string]any
	if err := yaml.Unmarshal([]byte(converted), &config); err != nil {
		t.Fatal(err)
	}
	proxies, ok := config["proxies"].([]any)
	if !ok || len(proxies) != 6 {
		t.Fatalf("expected 6 proxies, got %#v", config["proxies"])
	}
	for _, item := range proxies {
		proxy, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("proxy has unexpected shape: %#v", item)
		}
		if proxy["name"] == "" || proxy["type"] == "" || proxy["server"] == "" || proxy["port"] == nil {
			t.Fatalf("proxy is incomplete: %#v", proxy)
		}
	}
}

func TestShareLinksToMinimalYAMLRejectsUnrecognizedLinks(t *testing.T) {
	converted := shareLinksToMinimalYAML("wireguard://not-supported")
	if !strings.Contains(converted, "proxies: []") {
		t.Fatalf("unexpected fallback: %s", converted)
	}
}

func TestMaybeDecodeSubscriptionHandlesURLSafeBase64ShareLinks(t *testing.T) {
	body := "ss://YWVzLTI1Ni1nY206cGFzcw==@example.com:8388#Node"
	encoded := base64.RawURLEncoding.EncodeToString([]byte(body))
	converted := maybeDecodeSubscription(encoded)
	if !strings.Contains(converted, "type: ss") || !strings.Contains(converted, "example.com") {
		t.Fatalf("URL-safe subscription was not converted:\n%s", converted)
	}
}

func TestShareLinkNamesAreUnique(t *testing.T) {
	link := "trojan://pass@example.com:443#Same"
	converted := shareLinksToMinimalYAML(link + "\n" + link)
	var config map[string]any
	if err := yaml.Unmarshal([]byte(converted), &config); err != nil {
		t.Fatal(err)
	}
	proxies := config["proxies"].([]any)
	first := proxies[0].(map[string]any)["name"]
	second := proxies[1].(map[string]any)["name"]
	if first == second {
		t.Fatalf("duplicate node names were kept: %v", first)
	}
	if !strings.HasPrefix(fmt.Sprint(second), fmt.Sprint(first)) {
		t.Fatalf("duplicate name was not disambiguated: %v / %v", first, second)
	}
}
