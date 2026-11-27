package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ct-jyjntc/clashnode/internal/model"
)

func TestBackupRoundTripReloadsSettingsAndProfiles(t *testing.T) {
	home := t.TempDir()
	paths := Paths{
		Home:         home,
		Profiles:     filepath.Join(home, "profiles"),
		Settings:     filepath.Join(home, "settings.json"),
		ProfilesJSON: filepath.Join(home, "profiles.json"),
	}
	if err := os.MkdirAll(paths.Profiles, 0o755); err != nil {
		t.Fatal(err)
	}
	settings, err := NewSettingsStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	initial := model.DefaultSettings()
	initial.MixedPort = 17890
	if _, err := settings.Replace(initial); err != nil {
		t.Fatal(err)
	}
	profiles, err := NewProfilesStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(home, "one.yaml")
	config := "proxies: []\nproxy-groups:\n  - name: PROXY\n    type: select\n    proxies: [DIRECT]\nrules:\n  - MATCH,DIRECT\n"
	if err := os.WriteFile(source, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := profiles.AddFile(source, "One"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(home, "backup.zip")
	if err := ExportBackup(paths, backup); err != nil {
		t.Fatal(err)
	}
	changed := initial
	changed.MixedPort = 27890
	if _, err := settings.Replace(changed); err != nil {
		t.Fatal(err)
	}
	if _, err := profiles.AddFile(source, "Two"); err != nil {
		t.Fatal(err)
	}
	if err := ImportBackup(paths, backup); err != nil {
		t.Fatal(err)
	}
	if err := settings.Reload(); err != nil {
		t.Fatal(err)
	}
	if err := profiles.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := settings.Get().MixedPort; got != 17890 {
		t.Fatalf("settings were not restored: %d", got)
	}
	if got := len(profiles.Get().Items); got != 1 {
		t.Fatalf("profiles were not restored: %d", got)
	}
}
