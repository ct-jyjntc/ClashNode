package mihomo

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/ct-jyjntc/clashnode/internal/model"
	"github.com/ct-jyjntc/clashnode/internal/store"
	"github.com/ct-jyjntc/clashnode/internal/system"
)

type Supervisor struct {
	paths    store.Paths
	settings *store.SettingsStore
	profiles *store.ProfilesStore
	embedded []byte

	startMu sync.Mutex
	mu      sync.RWMutex

	status       model.CoreStatus
	version      string
	errorText    string
	pid          int
	cmd          *exec.Cmd
	waitDone     chan struct{}
	secret       string
	runtimeTun   bool
	runtimeProxy bool
	traffic      model.TrafficSnapshot
	logs         []model.LogLine
	logSeq       int64
	lastTested   string
	restarting   bool
	shuttingDown bool
	stopStream   context.CancelFunc
}

var logLevelPattern = regexp.MustCompile(`\blevel=(\w+)`)

func NewSupervisor(paths store.Paths, settings *store.SettingsStore, profiles *store.ProfilesStore, embedded []byte) *Supervisor {
	s := &Supervisor{
		paths:    paths,
		settings: settings,
		profiles: profiles,
		embedded: embedded,
		status:   model.CoreStopped,
		logs:     make([]model.LogLine, 0, 512),
	}
	s.secret = s.loadOrCreateSecret()
	return s
}

func (s *Supervisor) Init(ctx context.Context) error {
	if err := system.RestoreTunDNS(s.tunDNSBackupPath()); err != nil {
		s.appendLog("warning", "[tun] "+err.Error())
	}
	if err := s.ensureBinary(); err != nil {
		s.appendLog("error", "[core] "+err.Error())
		return err
	}
	if version := s.binaryVersion(ctx); version != "" {
		s.mu.Lock()
		s.version = version
		s.mu.Unlock()
	}
	return nil
}

func (s *Supervisor) State() model.CoreState {
	settings := s.settings.Get()
	s.mu.RLock()
	defer s.mu.RUnlock()
	tun := settings.Tun
	if s.status == model.CoreRunning {
		tun = s.runtimeTun
	}
	return model.CoreState{
		Status:      s.status,
		Version:     s.version,
		PID:         s.pid,
		Error:       s.errorText,
		Controller:  settings.ExternalController,
		MixedPort:   settings.MixedPort,
		SystemProxy: settings.SystemProxy,
		ProxyActive: s.runtimeProxy,
		Tun:         tun,
		Mode:        settings.Mode,
	}
}

func (s *Supervisor) Traffic() model.TrafficSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.traffic
}

func (s *Supervisor) Logs(after int64) []model.LogLine {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.LogLine, 0, len(s.logs))
	for _, line := range s.logs {
		if line.Seq > after {
			out = append(out, line)
		}
	}
	return out
}

func (s *Supervisor) LastLogSeq() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.logSeq
}

func (s *Supervisor) AppendLog(level, payload string) {
	s.appendLog(level, payload)
}

func (s *Supervisor) Client() (*Client, error) {
	s.mu.RLock()
	status := s.status
	s.mu.RUnlock()
	if status != model.CoreRunning {
		return nil, errors.New("内核未运行")
	}
	settings := s.settings.Get()
	return NewClient(settings.ExternalController, s.secret), nil
}

func (s *Supervisor) Start(ctx context.Context) (model.CoreState, error) {
	s.startMu.Lock()
	defer s.startMu.Unlock()

	s.mu.RLock()
	status := s.status
	s.mu.RUnlock()
	if status == model.CoreRunning {
		return s.State(), nil
	}

	s.setStatus(model.CoreStarting, "")
	settings := s.settings.Get()
	binary := s.paths.Binary()
	if err := s.ensureBinary(); err != nil {
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}
	if settings.Tun && !system.TunAuthorized(binary) {
		err := errors.New("TUN 尚未授权，请先在设置中完成授权")
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}
	s.ensureGeo(ctx)

	profile, configYAML, err := s.writeRuntimeConfig(settings)
	if err != nil {
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}

	hash := sha256.Sum256(configYAML)
	hashText := hex.EncodeToString(hash[:])
	s.mu.RLock()
	tested := s.lastTested
	s.mu.RUnlock()
	if tested != hashText {
		s.appendLog("info", "[core] 正在校验配置…")
		if err := s.testConfig(ctx, binary, s.paths.Config); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				s.appendLog("warning", "[core] 配置校验超时，继续尝试启动")
			} else {
				s.setStatus(model.CoreError, err.Error())
				return s.State(), err
			}
		} else {
			s.mu.Lock()
			s.lastTested = hashText
			s.mu.Unlock()
		}
	}

	cmd := exec.Command(binary, "-d", s.paths.Home, "-f", s.paths.Config)
	cmd.Dir = s.paths.Home
	cmd.Env = os.Environ()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}
	if err := cmd.Start(); err != nil {
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}

	s.mu.Lock()
	s.cmd = cmd
	s.waitDone = make(chan struct{})
	s.pid = cmd.Process.Pid
	s.runtimeTun = settings.Tun
	s.traffic = model.TrafficSnapshot{}
	s.errorText = ""
	s.mu.Unlock()
	s.appendLog("info", fmt.Sprintf("[core] mihomo 已启动，PID %d", cmd.Process.Pid))
	go s.scanPipe(stdout, "info")
	go s.scanPipe(stderr, "error")
	go s.waitProcess(cmd)

	client := NewClient(settings.ExternalController, s.secret)
	version, err := WaitForAPI(ctx, client, 25*time.Second)
	if err != nil {
		_ = s.stopProcess(false)
		s.setStatus(model.CoreError, err.Error())
		return s.State(), err
	}
	version = strings.TrimPrefix(version, "v")
	if settings.Tun {
		if err := system.ConfigureTunDNS(s.tunDNSBackupPath(), settings.DNS.DefaultNameserver); err != nil {
			_ = s.stopProcess(false)
			message := "配置 TUN DNS 失败: " + err.Error()
			s.setStatus(model.CoreError, message)
			return s.State(), errors.New(message)
		}
		s.appendLog("info", "[tun] 系统 DNS 已接入 TUN")
	}
	s.mu.Lock()
	s.version = version
	s.status = model.CoreRunning
	s.pid = cmd.Process.Pid
	s.errorText = ""
	s.mu.Unlock()
	s.appendLog("info", "[core] API 就绪，mihomo "+version)
	s.startTrafficStream(settings)

	if settings.SystemProxy {
		if err := system.EnableProxy(settings.MixedPort, settings.BypassDomains); err != nil {
			s.mu.Lock()
			s.runtimeProxy = false
			s.mu.Unlock()
			s.appendLog("warning", "[proxy] 系统代理开启失败: "+err.Error())
		} else {
			s.mu.Lock()
			s.runtimeProxy = true
			s.mu.Unlock()
			s.appendLog("info", "[proxy] 系统代理已开启")
		}
	} else {
		s.mu.Lock()
		s.runtimeProxy = false
		s.mu.Unlock()
	}
	s.applySelected(profile)
	return s.State(), nil
}

func (s *Supervisor) Stop() (model.CoreState, error) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	_ = s.stopProcess(true)
	s.setStatus(model.CoreStopped, "")
	if err := system.DisableProxy(); err != nil {
		s.appendLog("warning", "[proxy] 关闭系统代理失败: "+err.Error())
	}
	s.mu.Lock()
	s.runtimeProxy = false
	s.mu.Unlock()
	return s.State(), nil
}

func (s *Supervisor) Restart(ctx context.Context) (model.CoreState, error) {
	_, _ = s.Stop()
	return s.Start(ctx)
}

func (s *Supervisor) ReloadConfig(ctx context.Context) (model.CoreState, error) {
	settings := s.settings.Get()
	_, _, err := s.writeRuntimeConfig(settings)
	if err != nil {
		return s.State(), err
	}
	s.mu.RLock()
	status := s.status
	s.mu.RUnlock()
	if status != model.CoreRunning {
		return s.State(), nil
	}
	client := NewClient(settings.ExternalController, s.secret)
	if err := client.PutConfigs(ctx, s.paths.Config); err != nil {
		s.appendLog("warning", "[core] 热重载失败，改为重启: "+err.Error())
		return s.Restart(ctx)
	}
	s.mu.Lock()
	s.lastTested = ""
	s.mu.Unlock()
	s.appendLog("info", "[core] 配置已热重载")
	return s.State(), nil
}

func (s *Supervisor) ApplySettings(old, next model.Settings) (model.CoreState, error) {
	s.mu.RLock()
	status := s.status
	s.mu.RUnlock()
	if status != model.CoreRunning {
		_, _, err := s.writeRuntimeConfig(next)
		return s.State(), err
	}

	needsRestart := old.MixedPort != next.MixedPort ||
		old.ExternalController != next.ExternalController ||
		old.Tun != next.Tun
	needsReload := !reflect.DeepEqual(old.DNS, next.DNS) ||
		!reflect.DeepEqual(old.GeoxURL, next.GeoxURL) ||
		old.Ports != next.Ports ||
		old.KeepAliveInterval != next.KeepAliveInterval ||
		old.GeodataLoader != next.GeodataLoader ||
		old.GlobalUA != next.GlobalUA ||
		old.UnifiedDelay != next.UnifiedDelay ||
		old.TCPConcurrent != next.TCPConcurrent ||
		old.FindProcessMode != next.FindProcessMode ||
		!equalStrings(old.GlobalPrependRules, next.GlobalPrependRules)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if needsRestart {
		return s.Restart(ctx)
	}
	if needsReload {
		return s.ReloadConfig(ctx)
	}

	client := NewClient(next.ExternalController, s.secret)
	if err := client.PatchConfigs(ctx, map[string]any{
		"mode":       string(next.Mode),
		"log-level":  next.LogLevel,
		"allow-lan":  next.AllowLan,
		"mixed-port": next.MixedPort,
		"ipv6":       next.IPv6,
	}); err != nil {
		return s.State(), err
	}
	_, _, err := s.writeRuntimeConfig(next)
	return s.State(), err
}

func (s *Supervisor) SyncSystemProxy() error {
	settings := s.settings.Get()
	s.mu.RLock()
	running := s.status == model.CoreRunning
	s.mu.RUnlock()
	if running && settings.SystemProxy {
		err := system.EnableProxy(settings.MixedPort, settings.BypassDomains)
		s.mu.Lock()
		s.runtimeProxy = err == nil
		s.mu.Unlock()
		return err
	}
	err := system.DisableProxy()
	s.mu.Lock()
	s.runtimeProxy = false
	s.mu.Unlock()
	return err
}

func (s *Supervisor) AuthorizeTun() error {
	if system.TunAuthorized(s.paths.Binary()) {
		return nil
	}
	if err := s.ensureBinary(); err != nil {
		return err
	}
	return system.AuthorizeTun(s.paths.Binary())
}

func (s *Supervisor) TunAuthorized() bool {
	return system.TunAuthorized(s.paths.Binary())
}

func (s *Supervisor) Close() {
	s.mu.Lock()
	s.shuttingDown = true
	s.mu.Unlock()
	_, _ = s.Stop()
}

func (s *Supervisor) writeRuntimeConfig(settings model.Settings) (model.Profile, []byte, error) {
	profile, profileYAML, err := s.profiles.Current()
	if err != nil {
		s.appendLog("warning", "[config] 读取当前订阅失败: "+err.Error())
	}
	configYAML, warnings, err := BuildConfig(profileYAML, settings, s.secret, profile)
	if err != nil {
		return profile, nil, err
	}
	for _, warning := range warnings {
		s.appendLog("warning", "[config] "+warning)
	}
	if err := store.WriteFileAtomic(s.paths.Config, configYAML, 0o600); err != nil {
		return profile, nil, err
	}
	return profile, configYAML, nil
}

func (s *Supervisor) testConfig(parent context.Context, binary, configPath string) error {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-t", "-d", s.paths.Home, "-f", configPath)
	cmd.Dir = s.paths.Home
	cmd.Env = append(os.Environ(), "SKIP_GEOIP_UPDATE=1")
	output, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if err == nil {
		return nil
	}
	message := strings.TrimSpace(string(output))
	if message == "" {
		message = err.Error()
	}
	lines := strings.Split(message, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			message = line
			break
		}
	}
	if len(message) > 800 {
		message = message[:800]
	}
	return errors.New("配置校验失败: " + message)
}

func (s *Supervisor) ensureBinary() error {
	target := s.paths.Binary()
	if len(s.embedded) == 0 {
		if _, err := os.Stat(target); err == nil {
			return nil
		}
		return fmt.Errorf("当前平台没有内置 mihomo: %s", target)
	}
	hash := sha256.Sum256(s.embedded)
	hashText := hex.EncodeToString(hash[:])
	hashPath := target + ".sha256"
	if existingHash, err := os.ReadFile(hashPath); err == nil && strings.TrimSpace(string(existingHash)) == hashText {
		if _, err := os.Stat(target); err == nil {
			return nil
		}
	}
	mode := os.FileMode(0o755)
	if st, err := os.Stat(target); err == nil {
		mode = st.Mode().Perm()
		if st.Mode()&os.ModeSetuid != 0 {
			mode |= os.ModeSetuid
		}
	}
	if err := store.WriteFileAtomic(target, s.embedded, mode); err != nil {
		return fmt.Errorf("释放 mihomo 失败: %w", err)
	}
	if err := store.WriteFileAtomic(hashPath, []byte(hashText+"\n"), 0o600); err != nil {
		return err
	}
	s.appendLog("info", "[core] mihomo 已释放到 "+target)
	return nil
}

func (s *Supervisor) ensureGeo(parent context.Context) {
	missing := store.CriticalGeoMissing(s.paths)
	if len(missing) == 0 {
		return
	}
	s.appendLog("info", "[geo] 正在补齐 Geo 数据: "+strings.Join(missing, ", "))
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	if err := store.EnsureCriticalGeo(ctx, s.paths); err != nil {
		s.appendLog("warning", "[geo] Geo 数据下载不完整，将继续启动: "+err.Error())
		return
	}
	s.appendLog("info", "[geo] Geo 数据已就绪")
}

func (s *Supervisor) loadOrCreateSecret() string {
	if data, err := os.ReadFile(s.paths.Secret); err == nil {
		if value := strings.TrimSpace(string(data)); value != "" {
			return value
		}
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	value := hex.EncodeToString(raw[:])
	_ = store.WriteFileAtomic(s.paths.Secret, []byte(value+"\n"), 0o600)
	return value
}

func (s *Supervisor) binaryVersion(parent context.Context) string {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.paths.Binary(), "-v")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`\bv?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)\b`)
	if match := re.FindStringSubmatch(string(output)); len(match) > 1 {
		return match[1]
	}
	return ""
}

func (s *Supervisor) scanPipe(reader io.Reader, level string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 16*1024), 512*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		entryLevel := level
		if match := logLevelPattern.FindStringSubmatch(line); len(match) > 1 {
			switch match[1] {
			case "error", "warning", "info", "debug":
				entryLevel = match[1]
			}
		}
		s.appendLog(entryLevel, line)
	}
}

func (s *Supervisor) waitProcess(cmd *exec.Cmd) {
	err := cmd.Wait()
	s.mu.Lock()
	if s.waitDone != nil {
		close(s.waitDone)
		s.waitDone = nil
	}
	if s.cmd != cmd {
		s.mu.Unlock()
		return
	}
	s.cmd = nil
	s.pid = 0
	stopping := s.shuttingDown || s.status == model.CoreStopping
	unexpected := !stopping
	errorText := s.errorText
	if unexpected {
		if err != nil {
			s.errorText = "mihomo 已退出: " + err.Error()
		} else {
			s.errorText = "mihomo 已退出"
		}
		errorText = s.errorText
		s.status = model.CoreError
	}
	stopStream := s.stopStream
	s.stopStream = nil
	s.mu.Unlock()
	if stopStream != nil {
		stopStream()
	}
	if unexpected {
		s.appendLog("error", "[core] "+errorText)
		_ = system.DisableProxy()
		if err := system.RestoreTunDNS(s.tunDNSBackupPath()); err != nil {
			s.appendLog("warning", "[tun] 恢复系统 DNS 失败: "+err.Error())
		}
		s.mu.Lock()
		s.runtimeProxy = false
		s.traffic = model.TrafficSnapshot{}
		s.mu.Unlock()
		go s.retryAfterExit()
	}
}

func (s *Supervisor) retryAfterExit() {
	s.mu.Lock()
	if s.restarting || s.shuttingDown {
		s.mu.Unlock()
		return
	}
	s.restarting = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.restarting = false
		s.mu.Unlock()
	}()
	for attempt := 1; attempt <= 2; attempt++ {
		time.Sleep(time.Duration(attempt) * 1200 * time.Millisecond)
		s.mu.RLock()
		if s.shuttingDown {
			s.mu.RUnlock()
			return
		}
		s.mu.RUnlock()
		s.appendLog("warning", fmt.Sprintf("[core] 第 %d 次自动重启", attempt))
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		_, err := s.Start(ctx)
		cancel()
		if err == nil {
			return
		}
	}
}

func (s *Supervisor) stopProcess(disableProxy bool) error {
	s.mu.Lock()
	s.status = model.CoreStopping
	s.errorText = ""
	if stop := s.stopStream; stop != nil {
		stop()
		s.stopStream = nil
	}
	cmd := s.cmd
	done := s.waitDone
	s.cmd = nil
	s.pid = 0
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(os.Interrupt)
		if done != nil {
			select {
			case <-done:
			case <-time.After(1400 * time.Millisecond):
				_ = cmd.Process.Kill()
				<-done
			}
		}
	}
	if disableProxy {
		_ = system.DisableProxy()
	}
	if err := system.RestoreTunDNS(s.tunDNSBackupPath()); err != nil {
		s.appendLog("warning", "[tun] 恢复系统 DNS 失败: "+err.Error())
	}
	s.mu.Lock()
	s.status = model.CoreStopped
	s.runtimeTun = false
	s.runtimeProxy = false
	s.traffic = model.TrafficSnapshot{}
	s.mu.Unlock()
	return nil
}

func (s *Supervisor) tunDNSBackupPath() string {
	return filepath.Join(s.paths.Home, "tun-dns-backup.json")
}

func (s *Supervisor) setStatus(status model.CoreStatus, errorText string) {
	s.mu.Lock()
	s.status = status
	s.errorText = errorText
	if status != model.CoreRunning {
		s.runtimeTun = false
	}
	s.mu.Unlock()
}

func (s *Supervisor) appendLog(level, payload string) {
	payload = strings.TrimRight(payload, "\r\n")
	if payload == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logSeq++
	entry := model.LogLine{
		Seq:     s.logSeq,
		Time:    time.Now().UTC().Format(time.RFC3339Nano),
		Type:    level,
		Payload: payload,
	}
	s.logs = append(s.logs, entry)
	if len(s.logs) > 800 {
		s.logs = append([]model.LogLine(nil), s.logs[len(s.logs)-800:]...)
	}
}

func (s *Supervisor) startTrafficStream(settings model.Settings) {
	s.mu.Lock()
	if s.stopStream != nil {
		s.stopStream()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.stopStream = cancel
	s.mu.Unlock()
	go s.trafficLoop(ctx, settings)
}

func (s *Supervisor) trafficLoop(ctx context.Context, settings model.Settings) {
	client := NewClient(settings.ExternalController, s.secret)
	for ctx.Err() == nil {
		headers := http.Header{}
		if s.secret != "" {
			headers.Set("Authorization", "Bearer "+s.secret)
		}
		conn, _, err := websocket.Dial(ctx, client.WebsocketURL("/traffic"), &websocket.DialOptions{
			HTTPHeader: headers,
		})
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
		conn.SetReadLimit(1 << 20)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				_ = conn.Close(websocket.StatusNormalClosure, "")
				break
			}
			var next model.TrafficSnapshot
			if jsonErr := jsonUnmarshal(data, &next); jsonErr == nil {
				s.mu.Lock()
				s.traffic = next
				s.mu.Unlock()
			}
		}
	}
}

func (s *Supervisor) applySelected(profile model.Profile) {
	if len(profile.SelectedMap) == 0 {
		return
	}
	settings := s.settings.Get()
	client := NewClient(settings.ExternalController, s.secret)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for group, name := range profile.SelectedMap {
			_ = client.SelectProxy(ctx, group, name)
		}
	}()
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

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
