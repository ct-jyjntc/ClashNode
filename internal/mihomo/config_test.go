package mihomo

import (
	"strings"
	"testing"

	"github.com/ct-jyjntc/clashnode/internal/model"
	"gopkg.in/yaml.v3"
)

func TestBuildConfigAppliesDesktopSettingsAndRepairsGraph(t *testing.T) {
	settings := model.DefaultSettings()
	settings.MixedPort = 7897
	settings.Mode = model.ModeGlobal
	settings.SystemProxy = false
	settings.Tun = true
	settings.DNS.OverrideProfile = true
	settings.DNS.Nameserver = []string{"https://example.test/dns-query"}

	profile := model.Profile{
		CustomRules: []string{"DOMAIN-SUFFIX,example.test,WORK"},
		AppendRules: []string{"GEOIP,CN,DIRECT"},
	}
	input := `
proxies:
  - name: Node A
    type: ss
    server: 127.0.0.1
    port: 443
    cipher: aes-128-gcm
    password: test
proxy-groups:
  - name: WORK
    type: select
    proxies: [Node A, Missing Node]
rules:
  - MATCH,DIRECT
`
	out, warnings, err := BuildConfig(input, settings, "secret", profile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	for _, wanted := range []string{
		"mixed-port: 7897",
		"mode: global",
		"external-controller: 127.0.0.1:9090",
		"secret: secret",
		"DOMAIN-SUFFIX,example.test,WORK",
		"GEOIP,CN,DIRECT",
		"Missing Node",
	} {
		if !strings.Contains(text, wanted) {
			t.Fatalf("config does not contain %q:\n%s", wanted, text)
		}
	}
	if len(warnings) == 0 {
		t.Fatal("expected a warning for the missing node")
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["tun"] == nil || parsed["dns"] == nil {
		t.Fatalf("tun and dns blocks missing: %#v", parsed)
	}
	rules, ok := parsed["rules"].([]any)
	if !ok || len(rules) < 3 {
		t.Fatalf("rules were not prepended/appended: %#v", parsed["rules"])
	}
	if rules[len(rules)-1] != "MATCH,DIRECT" {
		t.Fatalf("MATCH rule is not last: %#v", rules)
	}
}

func TestBuildConfigCreatesEmptyProxyGroup(t *testing.T) {
	out, warnings, err := BuildConfig("proxies: []\nrules:\n  - MATCH,DIRECT\n", model.DefaultSettings(), "s", model.Profile{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "PROXY") {
		t.Fatalf("expected fallback group, got:\n%s", out)
	}
	if len(warnings) == 0 {
		t.Fatal("expected warnings for empty proxy graph")
	}
}
