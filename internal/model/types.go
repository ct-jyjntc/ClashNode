package model

import "time"

type ProxyMode string

const (
	ModeRule   ProxyMode = "rule"
	ModeGlobal ProxyMode = "global"
	ModeDirect ProxyMode = "direct"
)

type CoreStatus string

const (
	CoreStopped  CoreStatus = "stopped"
	CoreStarting CoreStatus = "starting"
	CoreRunning  CoreStatus = "running"
	CoreStopping CoreStatus = "stopping"
	CoreError    CoreStatus = "error"
)

type DNSSettings struct {
	Enable            bool     `json:"enable"`
	OverrideProfile   bool     `json:"overrideProfile"`
	EnhancedMode      string   `json:"enhancedMode"`
	FakeIPRange       string   `json:"fakeIpRange"`
	DefaultNameserver []string `json:"defaultNameserver"`
	Nameserver        []string `json:"nameserver"`
	Fallback          []string `json:"fallback"`
}

type PortSettings struct {
	Port       int `json:"port"`
	SocksPort  int `json:"socksPort"`
	RedirPort  int `json:"redirPort"`
	TproxyPort int `json:"tproxyPort"`
}

type SystemDNSSettings struct {
	Enabled bool     `json:"enabled"`
	Servers []string `json:"servers"`
}

type GeoxURLSettings struct {
	GeoIP   string `json:"geoip"`
	GeoSite string `json:"geosite"`
	MMDB    string `json:"mmdb"`
	ASN     string `json:"asn"`
}

type HotkeySettings struct {
	ShowWindow        string `json:"showWindow"`
	ToggleCore        string `json:"toggleCore"`
	ToggleSystemProxy string `json:"toggleSystemProxy"`
	ToggleTun         string `json:"toggleTun"`
}

type Settings struct {
	SettingsVersion     int               `json:"settingsVersion"`
	MixedPort           int               `json:"mixedPort"`
	AllowLan            bool              `json:"allowLan"`
	Mode                ProxyMode         `json:"mode"`
	LogLevel            string            `json:"logLevel"`
	SystemProxy         bool              `json:"systemProxy"`
	Tun                 bool              `json:"tun"`
	IPv6                bool              `json:"ipv6"`
	TestURL             string            `json:"testUrl"`
	AutoUpdateHours     int               `json:"autoUpdateHours"`
	ExternalController  string            `json:"externalController"`
	StartOnLaunch       bool              `json:"startOnLaunch"`
	AutoStartCore       bool              `json:"autoStartCore"`
	MinimizeToTray      bool              `json:"minimizeToTray"`
	ShowTrayTitle       bool              `json:"showTrayTitle"`
	BypassDomains       []string          `json:"bypassDomains"`
	DNS                 DNSSettings       `json:"dns"`
	Ports               PortSettings      `json:"ports"`
	AccentColor         string            `json:"accentColor"`
	ThemeMode           string            `json:"themeMode"`
	TextScale           float64           `json:"textScale"`
	CheckUpdateOnLaunch bool              `json:"checkUpdateOnLaunch"`
	KeepAliveInterval   int               `json:"keepAliveInterval"`
	GeodataLoader       string            `json:"geodataLoader"`
	GlobalUA            string            `json:"globalUa"`
	UnifiedDelay        bool              `json:"unifiedDelay"`
	TCPConcurrent       bool              `json:"tcpConcurrent"`
	FindProcessMode     string            `json:"findProcessMode"`
	GlobalPrependRules  []string          `json:"globalPrependRules"`
	GeoxURL             GeoxURLSettings   `json:"geoxUrl"`
	SystemDNS           SystemDNSSettings `json:"systemDns"`
	Hotkeys             HotkeySettings    `json:"hotkeys"`
}

func DefaultSettings() Settings {
	return Settings{
		SettingsVersion:    1,
		MixedPort:          7890,
		AllowLan:           false,
		Mode:               ModeRule,
		LogLevel:           "info",
		SystemProxy:        true,
		Tun:                false,
		IPv6:               false,
		TestURL:            "https://www.gstatic.com/generate_204",
		AutoUpdateHours:    24,
		ExternalController: "127.0.0.1:9090",
		StartOnLaunch:      false,
		AutoStartCore:      false,
		MinimizeToTray:     true,
		ShowTrayTitle:      true,
		BypassDomains: []string{
			"127.0.0.1",
			"192.168.0.0/16",
			"10.0.0.0/8",
			"172.16.0.0/12",
			"localhost",
			"*.local",
			"timestamp.apple.com",
			"sequoia.apple.com",
			"seed-sequoia.siri.apple.com",
		},
		DNS: DNSSettings{
			Enable:          true,
			OverrideProfile: false,
			EnhancedMode:    "fake-ip",
			FakeIPRange:     "198.18.0.1/16",
			DefaultNameserver: []string{
				"223.5.5.5",
				"8.8.8.8",
			},
			Nameserver: []string{
				"https://doh.pub/dns-query",
				"https://dns.alidns.com/dns-query",
			},
			Fallback: []string{
				"https://dns.google/dns-query",
				"https://cloudflare-dns.com/dns-query",
			},
		},
		Ports:               PortSettings{},
		ThemeMode:           "system",
		TextScale:           1,
		CheckUpdateOnLaunch: true,
		KeepAliveInterval:   30,
		GeodataLoader:       "memconservative",
		GlobalUA:            "clash.meta/v1.19.28 FlClash/v0.8.94 clash-verge",
		UnifiedDelay:        true,
		TCPConcurrent:       true,
		FindProcessMode:     "strict",
		GlobalPrependRules:  []string{},
		GeoxURL: GeoxURLSettings{
			GeoIP:   "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/geoip.dat",
			GeoSite: "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/geosite.dat",
			MMDB:    "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/country.mmdb",
			ASN:     "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/GeoLite2-ASN.mmdb",
		},
		SystemDNS: SystemDNSSettings{
			Enabled: false,
			Servers: []string{"223.5.5.5", "119.29.29.29"},
		},
	}
}

type SubscriptionInfo struct {
	Upload   int64 `json:"upload,omitempty"`
	Download int64 `json:"download,omitempty"`
	Total    int64 `json:"total,omitempty"`
	Expire   int64 `json:"expire,omitempty"`
}

type Profile struct {
	ID                   string                    `json:"id"`
	Name                 string                    `json:"name"`
	Type                 string                    `json:"type"`
	URL                  string                    `json:"url,omitempty"`
	FilePath             string                    `json:"filePath,omitempty"`
	AutoUpdate           bool                      `json:"autoUpdate"`
	LastUpdated          string                    `json:"lastUpdated,omitempty"`
	CreatedAt            string                    `json:"createdAt"`
	SubscriptionInfo     *SubscriptionInfo         `json:"subscriptionInfo,omitempty"`
	Error                string                    `json:"error,omitempty"`
	SelectedMap          map[string]string         `json:"selectedMap,omitempty"`
	PrependRules         []string                  `json:"prependRules,omitempty"`
	CustomRules          []string                  `json:"customRules,omitempty"`
	AppendRules          []string                  `json:"appendRules,omitempty"`
	CustomProxyGroups    []map[string]any          `json:"customProxyGroups,omitempty"`
	CustomProxies        []map[string]any          `json:"customProxies,omitempty"`
	CustomProxyProviders map[string]map[string]any `json:"customProxyProviders,omitempty"`
}

type ProfilesState struct {
	ProfilesVersion int       `json:"profilesVersion"`
	CurrentID       string    `json:"currentId"`
	Items           []Profile `json:"items"`
}

type CoreState struct {
	Status      CoreStatus `json:"status"`
	Version     string     `json:"version,omitempty"`
	PID         int        `json:"pid,omitempty"`
	Error       string     `json:"error,omitempty"`
	Controller  string     `json:"controller"`
	MixedPort   int        `json:"mixedPort"`
	SystemProxy bool       `json:"systemProxy"`
	ProxyActive bool       `json:"proxyActive"`
	Tun         bool       `json:"tun"`
	Mode        ProxyMode  `json:"mode"`
}

type TrafficSnapshot struct {
	Up        int64 `json:"up"`
	Down      int64 `json:"down"`
	UpTotal   int64 `json:"upTotal"`
	DownTotal int64 `json:"downTotal"`
}

type LogLine struct {
	Seq     int64  `json:"seq"`
	Time    string `json:"time"`
	Type    string `json:"type"`
	Payload string `json:"payload"`
}

func (l LogLine) Timestamp() time.Time {
	t, err := time.Parse(time.RFC3339Nano, l.Time)
	if err != nil {
		return time.Now()
	}
	return t
}

type GeoFile struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Size   int64  `json:"size"`
	Mtime  string `json:"mtime,omitempty"`
}

type Snapshot struct {
	AppVersion string          `json:"appVersion"`
	Platform   string          `json:"platform"`
	Arch       string          `json:"arch"`
	DataDir    string          `json:"dataDir"`
	ConfigPath string          `json:"configPath"`
	BinaryPath string          `json:"binaryPath"`
	Core       CoreState       `json:"core"`
	Settings   Settings        `json:"settings"`
	Profiles   ProfilesState   `json:"profiles"`
	Traffic    TrafficSnapshot `json:"traffic"`
	LogSeq     int64           `json:"logSeq"`
}
