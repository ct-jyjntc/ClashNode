package store

import (
	"encoding/json"
	"errors"
	"os"
	"sync"

	"github.com/ct-jyjntc/clashnode/internal/model"
)

type SettingsStore struct {
	mu    sync.RWMutex
	paths Paths
	value model.Settings
}

func NewSettingsStore(paths Paths) (*SettingsStore, error) {
	s := &SettingsStore{paths: paths, value: model.DefaultSettings()}
	if err := ReadJSON(paths.Settings, &s.value); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Keep the app usable when an older or partly written settings file
		// cannot be decoded. Saving later replaces it atomically.
		s.value = model.DefaultSettings()
	}
	s.normalize()
	return s, nil
}

func (s *SettingsStore) Get() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSettings(s.value)
}

func (s *SettingsStore) Patch(raw []byte) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := json.Marshal(s.value)
	if err != nil {
		return model.Settings{}, err
	}
	var base map[string]json.RawMessage
	if err := json.Unmarshal(current, &base); err != nil {
		return model.Settings{}, err
	}
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(raw, &patch); err != nil {
		return model.Settings{}, err
	}
	for k, v := range patch {
		base[k] = v
	}
	merged, err := json.Marshal(base)
	if err != nil {
		return model.Settings{}, err
	}
	next := model.DefaultSettings()
	if err := json.Unmarshal(merged, &next); err != nil {
		return model.Settings{}, err
	}
	s.value = next
	s.normalize()
	if err := WriteJSONAtomic(s.paths.Settings, s.value); err != nil {
		return model.Settings{}, err
	}
	return cloneSettings(s.value), nil
}

func (s *SettingsStore) Replace(next model.Settings) (model.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = next
	s.normalize()
	if err := WriteJSONAtomic(s.paths.Settings, s.value); err != nil {
		return model.Settings{}, err
	}
	return cloneSettings(s.value), nil
}

func (s *SettingsStore) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := model.DefaultSettings()
	if err := ReadJSON(s.paths.Settings, &next); err != nil {
		return err
	}
	s.value = next
	s.normalize()
	return nil
}

func (s *SettingsStore) normalize() {
	d := model.DefaultSettings()
	v := &s.value
	if v.SettingsVersion <= 0 {
		v.SettingsVersion = 1
	}
	if v.MixedPort <= 0 || v.MixedPort > 65535 {
		v.MixedPort = d.MixedPort
	}
	if v.Mode != model.ModeRule && v.Mode != model.ModeGlobal && v.Mode != model.ModeDirect {
		v.Mode = model.ModeRule
	}
	switch v.LogLevel {
	case "silent", "error", "warning", "info", "debug":
	default:
		v.LogLevel = "info"
	}
	if v.ExternalController == "" {
		v.ExternalController = d.ExternalController
	}
	if v.TestURL == "" {
		v.TestURL = d.TestURL
	}
	if v.AutoUpdateHours < 0 {
		v.AutoUpdateHours = 0
	}
	if len(v.BypassDomains) == 0 {
		v.BypassDomains = append([]string(nil), d.BypassDomains...)
	}
	if v.DNS.EnhancedMode == "" {
		v.DNS.EnhancedMode = d.DNS.EnhancedMode
	}
	if v.DNS.FakeIPRange == "" {
		v.DNS.FakeIPRange = d.DNS.FakeIPRange
	}
	if len(v.DNS.DefaultNameserver) == 0 {
		v.DNS.DefaultNameserver = append([]string(nil), d.DNS.DefaultNameserver...)
	}
	if len(v.DNS.Nameserver) == 0 {
		v.DNS.Nameserver = append([]string(nil), d.DNS.Nameserver...)
	}
	if len(v.DNS.Fallback) == 0 {
		v.DNS.Fallback = append([]string(nil), d.DNS.Fallback...)
	}
	if v.TextScale < 0.85 || v.TextScale > 1.25 {
		v.TextScale = 1
	}
	if v.ThemeMode != "light" && v.ThemeMode != "dark" && v.ThemeMode != "system" {
		v.ThemeMode = d.ThemeMode
	}
	if v.KeepAliveInterval <= 0 {
		v.KeepAliveInterval = d.KeepAliveInterval
	}
	if v.GeodataLoader != "standard" && v.GeodataLoader != "memconservative" {
		v.GeodataLoader = d.GeodataLoader
	}
	if v.GlobalUA == "" {
		v.GlobalUA = d.GlobalUA
	}
	if v.FindProcessMode != "off" && v.FindProcessMode != "always" && v.FindProcessMode != "strict" {
		v.FindProcessMode = d.FindProcessMode
	}
	if v.GeoxURL.GeoIP == "" {
		v.GeoxURL.GeoIP = d.GeoxURL.GeoIP
	}
	if v.GeoxURL.GeoSite == "" {
		v.GeoxURL.GeoSite = d.GeoxURL.GeoSite
	}
	if v.GeoxURL.MMDB == "" {
		v.GeoxURL.MMDB = d.GeoxURL.MMDB
	}
	if v.GeoxURL.ASN == "" {
		v.GeoxURL.ASN = d.GeoxURL.ASN
	}
	if len(v.SystemDNS.Servers) == 0 {
		v.SystemDNS.Servers = append([]string(nil), d.SystemDNS.Servers...)
	}
}

func cloneSettings(v model.Settings) model.Settings {
	data, _ := json.Marshal(v)
	var out model.Settings
	_ = json.Unmarshal(data, &out)
	return out
}
