//go:build darwin

package system

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPublicDNSServersFiltersInvalidValues(t *testing.T) {
	got := publicDNSServers([]string{"223.5.5.5", "https://dns.example/query", "8.8.8.8", "223.5.5.5", "fd00::1"})
	want := []string{"223.5.5.5", "8.8.8.8"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("publicDNSServers() = %#v, want %#v", got, want)
	}
}

func TestTunDNSBackupRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tun-dns-backup.json")
	backup := tunDNSBackup{Services: map[string][]string{
		"Wi-Fi":       nil,
		"Thunderbolt": {"1.1.1.1", "8.8.8.8"},
	}}
	if err := writeTunDNSBackup(path, backup); err != nil {
		t.Fatal(err)
	}
	got, err := readTunDNSBackup(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, backup) {
		t.Fatalf("backup round trip = %#v, want %#v", got, backup)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := readTunDNSBackup(path); !os.IsNotExist(err) {
		t.Fatalf("missing backup returned %v, want os.ErrNotExist", err)
	}
}
