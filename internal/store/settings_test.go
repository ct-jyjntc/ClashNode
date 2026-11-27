package store

import (
	"path/filepath"
	"testing"

	"github.com/ct-jyjntc/clashnode/internal/model"
)

func TestSettingsStorePatchPreservesDefaultsAndNestedValues(t *testing.T) {
	paths := Paths{Home: t.TempDir()}
	paths.Settings = filepath.Join(paths.Home, "settings.json")
	store, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatal(err)
	}

	next, err := store.Patch([]byte(`{
		"mixedPort": 7899,
		"mode": "direct",
		"dns": {"nameserver": ["https://example.test/dns-query"]},
		"tun": true
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if next.MixedPort != 7899 || next.Mode != model.ModeDirect || !next.Tun {
		t.Fatalf("patch not applied: %#v", next)
	}
	if len(next.DNS.DefaultNameserver) == 0 || next.DNS.EnhancedMode != "fake-ip" {
		t.Fatalf("defaults were not retained: %#v", next.DNS)
	}
	if len(next.DNS.Nameserver) != 1 || next.DNS.Nameserver[0] != "https://example.test/dns-query" {
		t.Fatalf("nested patch not applied: %#v", next.DNS.Nameserver)
	}

	reloaded, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Get(); got.MixedPort != 7899 || got.Mode != model.ModeDirect || !got.Tun {
		t.Fatalf("settings did not persist: %#v", got)
	}
}

func TestSettingsStoreNormalizesInvalidValues(t *testing.T) {
	paths := Paths{Home: t.TempDir()}
	paths.Settings = filepath.Join(paths.Home, "settings.json")
	store, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	next, err := store.Patch([]byte(`{
		"mixedPort": -1,
		"mode": "unknown",
		"logLevel": "verbose",
		"textScale": 10,
		"findProcessMode": "whatever"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if next.MixedPort != 7890 || next.Mode != model.ModeRule || next.LogLevel != "info" {
		t.Fatalf("basic normalization failed: %#v", next)
	}
	if next.TextScale != 1 || next.FindProcessMode != "strict" {
		t.Fatalf("advanced normalization failed: %#v", next)
	}
}
