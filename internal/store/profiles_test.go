package store

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaybeDecodeSubscriptionHandlesBase64YAML(t *testing.T) {
	yamlText := "proxies:\n  - name: Node\n    type: ss\nrules:\n  - MATCH,DIRECT\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(yamlText))
	got := maybeDecodeSubscription(encoded)
	if got != yamlText {
		t.Fatalf("decoded text mismatch:\n%s", got)
	}
}

func TestMaybeDecodeSubscriptionConvertsBase64ShareLinks(t *testing.T) {
	links := "ss://YWVzLTI1Ni1nY206cGFzc0BleGFtcGxlLmNvbTo4Mzg4#node"
	encoded := base64.RawStdEncoding.EncodeToString([]byte(links))
	got := maybeDecodeSubscription(encoded)
	if !strings.Contains(got, "type: ss") || !strings.Contains(got, "example.com") {
		t.Fatalf("share links were not converted to proxies:\n%s", got)
	}
}

func TestMaybeDecodeSubscriptionConvertsRawShareLinks(t *testing.T) {
	links := "ss://YWVzLTI1Ni1nY206cGFzcw==@example.com:8388#node"
	got := maybeDecodeSubscription(links)
	if !strings.Contains(got, "type: ss") || !strings.Contains(got, "MATCH,PROXY") {
		t.Fatalf("raw share links were not converted to YAML:\n%s", got)
	}
}

func TestDownloadSubscriptionAcceptsBase64ShareLinks(t *testing.T) {
	links := "ss://YWVzLTI1Ni1nY206cGFzcw==@example.com:8388#node"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(links))))
	}))
	defer server.Close()
	downloaded, err := downloadSubscription(t.Context(), server.URL, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(downloaded.text, "type: ss") {
		t.Fatalf("share-link subscription was rejected or not converted:\n%s", downloaded.text)
	}
}

func TestProfilesStoreImportsFileAndPersistsSelection(t *testing.T) {
	paths := Paths{
		Home:         t.TempDir(),
		Profiles:     "",
		ProfilesJSON: "",
	}
	paths.Profiles = filepath.Join(paths.Home, "profiles")
	paths.ProfilesJSON = filepath.Join(paths.Home, "profiles.json")
	if err := os.MkdirAll(paths.Profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(paths.Home, "subscription.yaml")
	if err := os.WriteFile(source, []byte("proxies: []\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [DIRECT]\nrules:\n  - MATCH,DIRECT\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := store.AddFile(source, "Test profile")
	if err != nil {
		t.Fatal(err)
	}
	if profile.ID == "" || store.Get().CurrentID != profile.ID {
		t.Fatalf("profile not selected: %#v", store.Get())
	}
	if err := store.SetSelectedProxy(profile.ID, "PROXY", "DIRECT"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	selected := reloaded.Get().Items[0].SelectedMap["PROXY"]
	if selected != "DIRECT" {
		t.Fatalf("selection did not persist: %#v", reloaded.Get())
	}
	content, err := reloaded.Content(profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "MATCH,DIRECT") {
		t.Fatalf("profile content missing: %s", content)
	}
}

func TestProfilesStoreUpdatePreservesDisplayName(t *testing.T) {
	config := "proxies:\n  - name: Node\n    type: ss\n    server: example.com\n    port: 443\n    cipher: aes-128-gcm\n    password: secret\nrules:\n  - MATCH,DIRECT\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Provider Name.yaml"`)
		_, _ = w.Write([]byte(config))
	}))
	defer server.Close()

	home := t.TempDir()
	paths := Paths{
		Home:         home,
		Profiles:     filepath.Join(home, "profiles"),
		ProfilesJSON: filepath.Join(home, "profiles.json"),
	}
	if err := os.MkdirAll(paths.Profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	profiles, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	added, err := profiles.AddURL(t.Context(), server.URL, "My profile", "test")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := profiles.Update(t.Context(), added.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "My profile" {
		t.Fatalf("custom profile name was replaced: %q", updated.Name)
	}
}

func TestProfilesStorePersistsAdvancedOverrides(t *testing.T) {
	home := t.TempDir()
	paths := Paths{
		Home:         home,
		Profiles:     filepath.Join(home, "profiles"),
		ProfilesJSON: filepath.Join(home, "profiles.json"),
	}
	if err := os.MkdirAll(paths.Profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	profiles, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	added, err := profiles.AddContent("proxies: []\nrules:\n  - MATCH,DIRECT\n", "Advanced")
	if err != nil {
		t.Fatal(err)
	}
	overrides := `
prepend-rules:
  - DOMAIN-SUFFIX,example.test,PROXY
append-rules:
  - GEOIP,CN,DIRECT
proxies:
  - name: Local node
    type: ss
    server: example.test
    port: 443
    cipher: aes-128-gcm
    password: secret
proxy-groups:
  - name: PROXY
    type: select
    proxies: [Local node, DIRECT]
    lazy: true
proxy-providers:
  remote:
    type: http
    url: https://example.test/providers
    path: ./providers/remote.yaml
`
	updated, err := profiles.SaveOverrides(added.ID, overrides)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.PrependRules) != 1 || updated.PrependRules[0] != "DOMAIN-SUFFIX,example.test,PROXY" {
		t.Fatalf("prepend rules were not saved: %#v", updated.PrependRules)
	}
	if updated.CustomProxyGroups[0]["lazy"] != true {
		t.Fatalf("unknown proxy-group fields were dropped: %#v", updated.CustomProxyGroups[0])
	}

	reloaded, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	content, err := reloaded.Overrides(added.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"DOMAIN-SUFFIX,example.test,PROXY", "GEOIP,CN,DIRECT", "lazy: true", "proxy-providers:"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("persisted overrides missing %q:\n%s", expected, content)
		}
	}
	if _, err := reloaded.SaveOverrides(added.ID, "proxy-groups:\n  - type: select\n"); err == nil {
		t.Fatal("proxy group without a name was accepted")
	}
}

func TestProfilesStoreNewImportBecomesCurrent(t *testing.T) {
	home := t.TempDir()
	paths := Paths{
		Home:         home,
		Profiles:     filepath.Join(home, "profiles"),
		ProfilesJSON: filepath.Join(home, "profiles.json"),
	}
	if err := os.MkdirAll(paths.Profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	config := "proxies: []\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [DIRECT]\nrules:\n  - MATCH,DIRECT\n"
	first := filepath.Join(home, "first.yaml")
	second := filepath.Join(home, "second.yaml")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	profiles, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := profiles.AddFile(first, "First"); err != nil {
		t.Fatal(err)
	}
	added, err := profiles.AddFile(second, "Second")
	if err != nil {
		t.Fatal(err)
	}
	if current := profiles.Get().CurrentID; current != added.ID {
		t.Fatalf("newly imported profile was not selected: %q", current)
	}
}

func TestProfilesStoreRejectsPathLikeIDs(t *testing.T) {
	paths := Paths{Home: t.TempDir(), Profiles: t.TempDir()}
	store, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Content("../../settings"); err == nil {
		t.Fatal("path-like profile id was accepted")
	}
	if got := paths.ProfileYAML("../secret"); got != "" {
		t.Fatalf("path-like id produced path %q", got)
	}
}
