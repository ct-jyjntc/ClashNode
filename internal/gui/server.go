package gui

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ct-jyjntc/clashnode/internal/mihomo"
	"github.com/ct-jyjntc/clashnode/internal/model"
	"github.com/ct-jyjntc/clashnode/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed assets
var webAssets embed.FS

type Server struct {
	version  string
	paths    store.Paths
	settings *store.SettingsStore
	profiles *store.ProfilesStore
	core     *mihomo.Supervisor

	app    *application.App
	window *application.WebviewWindow

	hotkeyMu          sync.Mutex
	registeredHotkeys map[string]hotkeyBinding
}

func NewServer(
	version string,
	paths store.Paths,
	settings *store.SettingsStore,
	profiles *store.ProfilesStore,
	core *mihomo.Supervisor,
) *Server {
	return &Server{
		version:           version,
		paths:             paths,
		settings:          settings,
		profiles:          profiles,
		core:              core,
		registeredHotkeys: map[string]hotkeyBinding{},
	}
}

func (s *Server) SetHost(app *application.App, window *application.WebviewWindow) {
	s.app = app
	s.window = window
	if err := s.syncHotkeys(s.settings.Get()); err != nil {
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
	}
}

func (s *Server) Handler() http.Handler {
	staticFS, err := fs.Sub(webAssets, "assets")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/update-check", s.handleUpdateCheck)
	mux.HandleFunc("GET /api/logs", s.handleLogs)
	mux.HandleFunc("GET /api/runtime-config", s.handleRuntimeConfig)
	mux.HandleFunc("POST /api/core/start", s.handleCoreStart)
	mux.HandleFunc("POST /api/core/stop", s.handleCoreStop)
	mux.HandleFunc("POST /api/core/restart", s.handleCoreRestart)
	mux.HandleFunc("POST /api/core/reload", s.handleCoreReload)
	mux.HandleFunc("PATCH /api/settings", s.handleSettings)
	mux.HandleFunc("POST /api/system-proxy", s.handleSystemProxy)
	mux.HandleFunc("POST /api/tun/authorize", s.handleTunAuthorize)
	mux.HandleFunc("GET /api/proxies", s.handleProxies)
	mux.HandleFunc("POST /api/proxies/select", s.handleSelectProxy)
	mux.HandleFunc("POST /api/proxies/delay", s.handleDelay)
	mux.HandleFunc("GET /api/connections", s.handleConnections)
	mux.HandleFunc("DELETE /api/connections", s.handleCloseConnections)
	mux.HandleFunc("GET /api/rules", s.handleRules)
	mux.HandleFunc("GET /api/providers", s.handleProviders)
	mux.HandleFunc("POST /api/providers/update", s.handleProviderUpdate)
	mux.HandleFunc("POST /api/providers/healthcheck", s.handleProviderHealthcheck)
	mux.HandleFunc("GET /api/rule-providers", s.handleRuleProviders)
	mux.HandleFunc("POST /api/rule-providers/update", s.handleRuleProviderUpdate)
	mux.HandleFunc("POST /api/cache/flush", s.handleFlushCache)
	mux.HandleFunc("POST /api/geo/upgrade", s.handleUpgradeGeo)
	mux.HandleFunc("GET /api/geo", s.handleGeoList)
	mux.HandleFunc("POST /api/geo/download", s.handleGeoDownload)
	mux.HandleFunc("GET /api/profiles", s.handleProfiles)
	mux.HandleFunc("POST /api/profiles/url", s.handleProfileURL)
	mux.HandleFunc("POST /api/profiles/file", s.handleProfileFile)
	mux.HandleFunc("POST /api/profiles/clipboard", s.handleProfileClipboard)
	mux.HandleFunc("POST /api/profiles/pick", s.handlePickProfile)
	mux.HandleFunc("POST /api/profiles/update", s.handleProfileUpdate)
	mux.HandleFunc("POST /api/profiles/reorder", s.handleProfileReorder)
	mux.HandleFunc("POST /api/profiles/duplicate", s.handleProfileDuplicate)
	mux.HandleFunc("POST /api/profiles/{id}/current", s.handleProfileCurrent)
	mux.HandleFunc("GET /api/profiles/{id}/content", s.handleProfileContent)
	mux.HandleFunc("PUT /api/profiles/{id}/content", s.handleProfileSaveContent)
	mux.HandleFunc("GET /api/profiles/{id}/overrides", s.handleProfileOverrides)
	mux.HandleFunc("PUT /api/profiles/{id}/overrides", s.handleProfileSaveOverrides)
	mux.HandleFunc("PATCH /api/profiles/{id}", s.handleProfileEdit)
	mux.HandleFunc("DELETE /api/profiles/{id}", s.handleProfileDelete)
	mux.HandleFunc("POST /api/open-data", s.handleOpenData)
	mux.HandleFunc("POST /api/open-url", s.handleOpenURL)
	mux.HandleFunc("POST /api/backup/export", s.handleBackupExport)
	mux.HandleFunc("POST /api/backup/import", s.handleBackupImport)
	mux.HandleFunc("GET /api/clipboard", s.handleReadClipboard)
	mux.HandleFunc("POST /api/clipboard", s.handleWriteClipboard)
	mux.HandleFunc("POST /api/quit", s.handleQuit)
	return withHeaders(mux)
}

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, model.Snapshot{
		AppVersion: s.version,
		Platform:   runtime.GOOS,
		Arch:       runtime.GOARCH,
		DataDir:    s.paths.Home,
		ConfigPath: s.paths.Config,
		BinaryPath: s.paths.Binary(),
		Core:       s.core.State(),
		Settings:   s.settings.Get(),
		Profiles:   s.profiles.Get(),
		Traffic:    s.core.Traffic(),
		LogSeq:     s.core.LastLogSeq(),
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	writeJSON(w, map[string]any{
		"items": s.core.Logs(after),
		"seq":   s.core.LastLogSeq(),
	})
}

func (s *Server) handleRuntimeConfig(w http.ResponseWriter, r *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	data, err := client.RuntimeConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleCoreStart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	state, err := s.core.Start(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, state)
}

func (s *Server) handleCoreStop(w http.ResponseWriter, _ *http.Request) {
	state, err := s.core.Stop()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, state)
}

func (s *Server) handleCoreRestart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	state, err := s.core.Restart(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, state)
}

func (s *Server) handleCoreReload(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	state, err := s.core.ReloadConfig(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, state)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	old := s.settings.Get()
	next, err := s.settings.Patch(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.syncHotkeys(next); err != nil {
		_, _ = s.settings.Replace(old)
		_ = s.syncHotkeys(old)
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if next.Tun && !old.Tun {
		if err := s.core.AuthorizeTun(); err != nil {
			_, _ = s.settings.Replace(old)
			_ = s.syncHotkeys(old)
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	if old.StartOnLaunch != next.StartOnLaunch {
		if err := s.setAutostart(next.StartOnLaunch); err != nil {
			_, _ = s.settings.Replace(old)
			_ = s.syncHotkeys(old)
			writeError(w, http.StatusBadGateway, err)
			return
		}
	}
	if _, err := s.core.ApplySettings(old, next); err != nil {
		_, _ = s.settings.Replace(old)
		if old.StartOnLaunch != next.StartOnLaunch {
			_ = s.setAutostart(old.StartOnLaunch)
		}
		_ = s.syncHotkeys(old)
		_, _ = s.core.ApplySettings(next, old)
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if old.SystemProxy != next.SystemProxy || old.MixedPort != next.MixedPort || !equalStrings(old.BypassDomains, next.BypassDomains) {
		if err := s.core.SyncSystemProxy(); err != nil {
			s.core.AppendLog("warning", "[proxy] "+err.Error())
		}
	}
	writeJSON(w, s.settings.Get())
}

func (s *Server) setAutostart(enabled bool) error {
	if s.app == nil || s.app.Autostart == nil {
		return errors.New("开机启动服务不可用")
	}
	if enabled {
		return s.app.Autostart.Enable()
	}
	return s.app.Autostart.Disable()
}

func (s *Server) handleSystemProxy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	old := s.settings.Get()
	raw, _ := json.Marshal(map[string]bool{"systemProxy": body.Enabled})
	settings, err := s.settings.Patch(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.core.SyncSystemProxy(); err != nil {
		_, _ = s.settings.Replace(old)
		_ = s.core.SyncSystemProxy()
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, settings)
}

func (s *Server) handleTunAuthorize(w http.ResponseWriter, _ *http.Request) {
	if err := s.core.AuthorizeTun(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.core.AppendLog("info", "[tun] mihomo 已完成管理员授权")
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleProxies(w http.ResponseWriter, _ *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	data, err := client.Proxies(context.Background())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleSelectProxy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Group string `json:"group"`
		Name  string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Group == "" || body.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少字段"))
		return
	}
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if err := client.SelectProxy(ctx, body.Group, body.Name); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if profiles := s.profiles.Get(); profiles.CurrentID != "" {
		if err := s.profiles.SetSelectedProxy(profiles.CurrentID, body.Group, body.Name); err != nil {
			s.core.AppendLog("warning", "[profile] 保存节点选择失败: "+err.Error())
		}
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleDelay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string `json:"name"`
		URL       string `json:"url"`
		TimeoutMS int    `json:"timeoutMs"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少节点名"))
		return
	}
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	settings := s.settings.Get()
	testURL := settings.TestURL
	if candidate := strings.TrimSpace(body.URL); candidate != "" {
		parsed, parseErr := url.Parse(candidate)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			writeError(w, http.StatusBadRequest, errors.New("测试地址必须是 HTTP(S) URL"))
			return
		}
		testURL = candidate
	}
	timeout := 5 * time.Second
	if body.TimeoutMS >= 1000 && body.TimeoutMS <= 15000 {
		timeout = time.Duration(body.TimeoutMS) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout+4*time.Second)
	defer cancel()
	data, err := client.Delay(ctx, body.Name, testURL, timeout)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleConnections(w http.ResponseWriter, _ *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	data, err := client.Connections(context.Background())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleCloseConnections(w http.ResponseWriter, r *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		err = client.CloseAllConnections(r.Context())
	} else {
		err = client.CloseConnection(r.Context(), id)
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleRules(w http.ResponseWriter, _ *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	data, err := client.Rules(context.Background())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleProviders(w http.ResponseWriter, _ *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	data, err := client.Providers(context.Background())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleProviderUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少 Provider 名称"))
		return
	}
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 65*time.Second)
	defer cancel()
	if err := client.UpdateProvider(ctx, body.Name); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleProviderHealthcheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少 Provider 名称"))
		return
	}
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 125*time.Second)
	defer cancel()
	if err := client.HealthcheckProvider(ctx, body.Name); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleRuleProviders(w http.ResponseWriter, _ *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	data, err := client.RuleProviders(context.Background())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeRawJSON(w, data)
}

func (s *Server) handleRuleProviderUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少规则集名称"))
		return
	}
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 65*time.Second)
	defer cancel()
	if err := client.UpdateRuleProvider(ctx, body.Name); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleFlushCache(w http.ResponseWriter, r *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	kind := r.URL.Query().Get("kind")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	switch kind {
	case "fakeip":
		err = client.FlushFakeIP(ctx)
	case "dns":
		err = client.FlushDNS(ctx)
	default:
		err = errors.New("未知缓存类型")
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleUpgradeGeo(w http.ResponseWriter, r *http.Request) {
	client, err := s.core.Client()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 125*time.Second)
	defer cancel()
	if err := client.UpgradeGeo(ctx); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleGeoList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, store.ListGeo(s.paths))
}

func (s *Server) handleGeoDownload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		All  bool   `json:"all"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if body.All {
		writeJSON(w, store.DownloadAllGeo(ctx, s.paths))
		return
	}
	file, err := store.DownloadGeo(ctx, s.paths, body.Name)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, file)
}

func (s *Server) handleProfiles(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.profiles.Get())
}

func (s *Server) handleProfileURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL  string `json:"url"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.URL) == "" {
		writeError(w, http.StatusBadRequest, errors.New("订阅地址不能为空"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	profile, err := s.profiles.AddURL(ctx, body.URL, body.Name, s.settings.Get().GlobalUA)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.reloadIfRunning()
	writeJSON(w, profile)
}

func (s *Server) handleProfileFile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Path) == "" {
		writeError(w, http.StatusBadRequest, errors.New("文件路径不能为空"))
		return
	}
	profile, err := s.profiles.AddFile(body.Path, body.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.reloadIfRunning()
	writeJSON(w, profile)
}

func (s *Server) handleProfileClipboard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
		Name    string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Content) == "" {
		writeError(w, http.StatusBadRequest, errors.New("剪贴板配置内容为空"))
		return
	}
	profile, err := s.profiles.AddContent(body.Content, body.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.reloadIfRunning()
	writeJSON(w, profile)
}

func (s *Server) handlePickProfile(w http.ResponseWriter, r *http.Request) {
	if s.app == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("文件选择器尚未就绪"))
		return
	}
	dialog := s.app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Clash / mihomo YAML", "*.yaml;*.yml").
		SetTitle("选择订阅配置")
	if s.window != nil {
		dialog.AttachToWindow(s.window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]string{"path": path})
}

func (s *Server) handleProfileUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ID == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少订阅 ID"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	profile, err := s.profiles.Update(ctx, body.ID, s.settings.Get().GlobalUA)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	s.reloadProfileIfCurrent(profile)
	writeJSON(w, profile)
}

func (s *Server) handleProfileReorder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("缺少订阅排序列表"))
		return
	}
	state, err := s.profiles.Reorder(body.IDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, state)
}

func (s *Server) handleProfileDuplicate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &body); err != nil || body.ID == "" {
		writeError(w, http.StatusBadRequest, errors.New("缺少订阅 ID"))
		return
	}
	profile, err := s.profiles.Duplicate(body.ID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, profile)
}

func (s *Server) handleProfileCurrent(w http.ResponseWriter, r *http.Request) {
	state, err := s.profiles.SetCurrent(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.reloadIfRunning()
	writeJSON(w, state)
}

func (s *Server) handleProfileEdit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		URL        string `json:"url"`
		AutoUpdate *bool  `json:"autoUpdate"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	profile, err := s.profiles.Edit(r.PathValue("id"), body.Name, body.URL, body.AutoUpdate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, profile)
}

func (s *Server) handleProfileDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	wasCurrent := s.profiles.Get().CurrentID == id
	state, err := s.profiles.Delete(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if wasCurrent {
		s.reloadIfRunning()
	}
	writeJSON(w, state)
}

func (s *Server) handleProfileContent(w http.ResponseWriter, r *http.Request) {
	content, err := s.profiles.Content(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, map[string]string{"content": content})
}

func (s *Server) handleProfileSaveContent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	profile, err := s.profiles.SaveContent(r.PathValue("id"), body.Content)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.reloadProfileIfCurrent(profile)
	writeJSON(w, profile)
}

func (s *Server) handleProfileOverrides(w http.ResponseWriter, r *http.Request) {
	content, err := s.profiles.Overrides(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, map[string]string{"content": content})
}

func (s *Server) handleProfileSaveOverrides(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	profile, err := s.profiles.SaveOverrides(r.PathValue("id"), body.Content)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.reloadProfileIfCurrent(profile)
	writeJSON(w, profile)
}

func (s *Server) reloadProfileIfCurrent(profile model.Profile) {
	if s.profiles.Get().CurrentID == profile.ID {
		s.reloadIfRunning()
	}
}

func (s *Server) reloadIfRunning() {
	if s.core.State().Status != model.CoreRunning {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		_, _ = s.core.ReloadConfig(ctx)
	}()
}

func (s *Server) handleOpenData(w http.ResponseWriter, _ *http.Request) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", s.paths.Home)
	case "windows":
		cmd = exec.Command("explorer", s.paths.Home)
	default:
		cmd = exec.Command("xdg-open", s.paths.Home)
	}
	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleOpenURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	target, err := url.Parse(strings.TrimSpace(body.URL))
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		writeError(w, http.StatusBadRequest, errors.New("只能打开 HTTP(S) 链接"))
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target.String())
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target.String())
	default:
		cmd = exec.Command("xdg-open", target.String())
	}
	if err := cmd.Start(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleBackupExport(w http.ResponseWriter, _ *http.Request) {
	if s.app == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("文件选择器尚未就绪"))
		return
	}
	dialog := s.app.Dialog.SaveFile().
		SetMessage("导出 ClashNode 备份").
		SetButtonText("导出").
		SetFilename("ClashNode-backup-"+time.Now().Format("20060102-150405")+".zip").
		AddFilter("ZIP 备份", "*.zip")
	if s.window != nil {
		dialog.AttachToWindow(s.window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if path == "" {
		writeJSON(w, map[string]string{"path": ""})
		return
	}
	if err := store.ExportBackup(s.paths, path); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]string{"path": path})
}

func (s *Server) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	if s.app == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("文件选择器尚未就绪"))
		return
	}
	dialog := s.app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("ClashNode ZIP 备份", "*.zip").
		SetTitle("导入 ClashNode 备份")
	if s.window != nil {
		dialog.AttachToWindow(s.window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if path == "" {
		writeJSON(w, map[string]bool{"ok": false})
		return
	}
	if err := store.ImportBackup(s.paths, path); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.settings.Reload(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.syncHotkeys(s.settings.Get()); err != nil {
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
	}
	if err := s.profiles.Reload(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	if s.core.State().Status == model.CoreRunning {
		if _, err := s.core.Restart(ctx); err != nil {
			s.core.AppendLog("warning", "[backup] 备份已恢复，但重启内核失败: "+err.Error())
		}
	} else {
		_, _ = s.core.ReloadConfig(ctx)
	}
	if settings := s.settings.Get(); settings.StartOnLaunch {
		_ = s.setAutostart(true)
	} else {
		_ = s.setAutostart(false)
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleReadClipboard(w http.ResponseWriter, _ *http.Request) {
	if s.app == nil || s.app.Clipboard == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("剪贴板尚未就绪"))
		return
	}
	text, ok := s.app.Clipboard.Text()
	if !ok {
		writeError(w, http.StatusBadRequest, errors.New("无法读取剪贴板"))
		return
	}
	writeJSON(w, map[string]string{"text": text})
}

func (s *Server) handleWriteClipboard(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if s.app == nil || s.app.Clipboard == nil || !s.app.Clipboard.SetText(body.Text) {
		writeError(w, http.StatusServiceUnavailable, errors.New("无法写入剪贴板"))
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleQuit(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]bool{"ok": true})
	if s.app != nil {
		go s.app.Quit()
	}
}

func readBody(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 26<<20))
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		return nil, errors.New("请求内容为空")
	}
	return body, nil
}

func decodeJSON(r *http.Request, v any) error {
	body, err := readBody(r)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("JSON 无效: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(v)
}

func writeRawJSON(w http.ResponseWriter, data []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
