package gui

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/ct-jyjntc/clashnode/internal/mihomo"
	"github.com/ct-jyjntc/clashnode/internal/model"
	"github.com/ct-jyjntc/clashnode/internal/store"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

type RunOptions struct {
	Version  string
	Mihomo   []byte
	TrayIcon []byte
	AppIcon  []byte
}

type desktop struct {
	app       *application.App
	window    *application.WebviewWindow
	tray      *application.SystemTray
	core      *mihomo.Supervisor
	settings  *store.SettingsStore
	profiles  *store.ProfilesStore
	server    *Server
	quitting  atomic.Bool
	cancel    context.CancelFunc
	openItem  *application.MenuItem
	coreItem  *application.MenuItem
	proxyItem *application.MenuItem
}

func Run(opts RunOptions) error {
	paths, err := store.ResolvePaths()
	if err != nil {
		return err
	}
	settings, err := store.NewSettingsStore(paths)
	if err != nil {
		return err
	}
	profiles, err := store.NewProfilesStore(paths)
	if err != nil {
		return err
	}
	core := mihomo.NewSupervisor(paths, settings, profiles, opts.Mihomo)
	initCtx, initCancel := context.WithTimeout(context.Background(), 12*time.Second)
	_ = core.Init(initCtx)
	initCancel()

	server := NewServer(opts.Version, paths, settings, profiles, core)
	ctx, cancel := context.WithCancel(context.Background())
	d := &desktop{
		core:     core,
		settings: settings,
		profiles: profiles,
		server:   server,
		cancel:   cancel,
	}

	d.app = application.New(application.Options{
		Name:        "ClashNode",
		Description: "安静、清晰的 mihomo 桌面客户端",
		Icon:        opts.AppIcon,
		Assets: application.AssetOptions{
			Handler:        server.Handler(),
			DisableLogging: true,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.clashnode.desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				application.InvokeSync(d.showMain)
			},
		},
		ShouldQuit: func() bool {
			d.quitting.Store(true)
			return true
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: true,
			ProgramName:                   "clashnode",
			ApplicationID:                 "com.clashnode.desktop",
		},
		OnShutdown: func() {
			d.quitting.Store(true)
			cancel()
			d.shutdownPlatformTray()
			core.Close()
		},
		ErrorHandler: func(err error) {
			log.Printf("clashnode: %v", err)
		},
	})

	d.window = d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "main",
		Title:                      "ClashNode",
		Width:                      1120,
		Height:                     760,
		MinWidth:                   840,
		MinHeight:                  580,
		URL:                        "/",
		InitialPosition:            application.WindowCentered,
		BackgroundColour:           application.NewRGB(244, 244, 246),
		DisableResize:              false,
		DefaultContextMenuDisabled: true,
		OpenInspectorOnStartup:     false,
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 50,
		},
	})
	server.SetHost(d.app, d.window)
	d.window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		alignNativeWindowButtons(d.window)
	})
	d.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if d.quitting.Load() {
			return
		}
		event.Cancel()
		go d.window.Hide()
	})
	d.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(event *application.ApplicationEvent) {
		event.Cancel()
		application.InvokeSync(d.showMain)
	})

	d.setupPlatformTray(opts.TrayIcon)
	go d.watchRuntime(ctx)
	go d.autoRefreshProfiles(ctx)
	if settings.Get().AutoStartCore {
		go func() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(900 * time.Millisecond):
			}
			startCtx, startCancel := context.WithTimeout(ctx, 120*time.Second)
			defer startCancel()
			_, _ = core.Start(startCtx)
		}()
	}

	if osEnvDev() {
		d.window.OpenDevTools()
	}
	return d.app.Run()
}

func (d *desktop) showMain() {
	if d.window == nil {
		return
	}
	d.window.Show()
	d.window.Focus()
}

func (d *desktop) trayToggleCore() {
	go func() {
		state := d.core.State()
		if state.Status == model.CoreRunning {
			_, _ = d.core.Stop()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		_, _ = d.core.Start(ctx)
	}()
}

func (d *desktop) trayToggleSystemProxy() bool {
	if state := d.core.State(); state.Status == model.CoreStarting || state.Status == model.CoreStopping {
		return false
	}
	old := d.settings.Get()
	next := !old.SystemProxy
	data := fmt.Sprintf(`{"systemProxy":%t}`, next)
	if _, err := d.settings.Patch([]byte(data)); err != nil {
		d.core.AppendLog("warning", "[proxy] "+err.Error())
		return false
	}
	if err := d.core.SyncSystemProxy(); err != nil {
		_, _ = d.settings.Replace(old)
		_ = d.core.SyncSystemProxy()
		d.core.AppendLog("warning", "[proxy] "+err.Error())
		return false
	}
	return true
}

func (d *desktop) trayToggleSpeedTitle() {
	next := !d.settings.Get().ShowTrayTitle
	if _, err := d.settings.Patch([]byte(fmt.Sprintf(`{"showTrayTitle":%t}`, next))); err != nil {
		d.core.AppendLog("warning", "[tray] "+err.Error())
	}
}

func (d *desktop) traySetMode(mode model.ProxyMode) bool {
	if state := d.core.State(); state.Status == model.CoreStarting || state.Status == model.CoreStopping {
		return false
	}
	old := d.settings.Get()
	if old.Mode == mode {
		return true
	}
	next, err := d.settings.Patch([]byte(fmt.Sprintf(`{"mode":%q}`, mode)))
	if err != nil {
		d.core.AppendLog("warning", "[tray] "+err.Error())
		return false
	}
	if _, err := d.core.ApplySettings(old, next); err != nil {
		_, _ = d.settings.Replace(old)
		_, _ = d.core.ApplySettings(next, old)
		d.core.AppendLog("warning", "[tray] 切换模式失败: "+err.Error())
		return false
	}
	return true
}

func (d *desktop) trayToggleTun() bool {
	if state := d.core.State(); state.Status == model.CoreStarting || state.Status == model.CoreStopping {
		return false
	}
	old := d.settings.Get()
	if !old.Tun {
		if err := d.core.AuthorizeTun(); err != nil {
			d.core.AppendLog("warning", "[tray] "+err.Error())
			return false
		}
	}
	next, err := d.settings.Patch([]byte(fmt.Sprintf(`{"tun":%t}`, !old.Tun)))
	if err != nil {
		d.core.AppendLog("warning", "[tray] "+err.Error())
		return false
	}
	if _, err := d.core.ApplySettings(old, next); err != nil {
		_, _ = d.settings.Replace(old)
		_, _ = d.core.ApplySettings(next, old)
		d.core.AppendLog("warning", "[tray] 切换 TUN 失败: "+err.Error())
		return false
	}
	return true
}

func (d *desktop) trayToggleAutostart() bool {
	if d.app.Autostart == nil {
		return false
	}
	old := d.settings.Get()
	next := !old.StartOnLaunch
	var err error
	if next {
		err = d.app.Autostart.Enable()
	} else {
		err = d.app.Autostart.Disable()
	}
	if err != nil {
		d.core.AppendLog("warning", "[tray] 更新开机启动失败: "+err.Error())
		return false
	}
	if _, err := d.settings.Patch([]byte(fmt.Sprintf(`{"startOnLaunch":%t}`, next))); err != nil {
		if next {
			_ = d.app.Autostart.Disable()
		} else {
			_ = d.app.Autostart.Enable()
		}
		d.core.AppendLog("warning", "[tray] "+err.Error())
		return false
	}
	return true
}

func (d *desktop) copyProxyEnvironment() {
	port := d.settings.Get().MixedPort
	var text string
	if runtime.GOOS == "windows" {
		text = fmt.Sprintf(
			"set http_proxy=http://127.0.0.1:%d\r\nset https_proxy=http://127.0.0.1:%d\r\nset all_proxy=socks5://127.0.0.1:%d",
			port,
			port,
			port,
		)
	} else {
		text = fmt.Sprintf(
			"export https_proxy=http://127.0.0.1:%d http_proxy=http://127.0.0.1:%d all_proxy=socks5://127.0.0.1:%d\nexport HTTPS_PROXY=http://127.0.0.1:%d HTTP_PROXY=http://127.0.0.1:%d ALL_PROXY=socks5://127.0.0.1:%d",
			port,
			port,
			port,
			port,
			port,
			port,
		)
	}
	if !d.app.Clipboard.SetText(text) {
		d.core.AppendLog("warning", "[tray] 复制环境变量失败")
	}
}

func (d *desktop) trayQuit() {
	d.quitting.Store(true)
	d.app.Quit()
}

func (d *desktop) watchRuntime(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		state := d.core.State()
		settings := d.settings.Get()
		d.updatePlatformTray(state, settings)
	}
}

func (d *desktop) autoRefreshProfiles(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(20 * time.Second):
	}
	settings := d.settings.Get()
	if d.profiles.RefreshDue(ctx, settings.AutoUpdateHours, settings.GlobalUA) {
		d.reloadAfterProfileRefresh(ctx)
	}
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			settings = d.settings.Get()
			if d.profiles.RefreshDue(ctx, settings.AutoUpdateHours, settings.GlobalUA) {
				d.reloadAfterProfileRefresh(ctx)
			}
		}
	}
}

func (d *desktop) reloadAfterProfileRefresh(ctx context.Context) {
	if d.core.State().Status != model.CoreRunning {
		return
	}
	reloadCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	_, _ = d.core.ReloadConfig(reloadCtx)
}

func osEnvDev() bool {
	return os.Getenv("CLASHNODE_DEV") == "1"
}
