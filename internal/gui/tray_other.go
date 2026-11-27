//go:build !darwin

package gui

import (
	"github.com/ct-jyjntc/clashnode/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func (d *desktop) setupPlatformTray(icon []byte) {
	d.tray = d.app.SystemTray.New()
	if len(icon) > 0 {
		d.tray.SetIcon(icon)
	}
	d.tray.SetTooltip("ClashNode")
	menu := d.app.NewMenu()
	d.openItem = menu.Add("打开 ClashNode")
	d.openItem.OnClick(func(*application.Context) { d.showMain() })
	menu.AddSeparator()
	d.coreItem = menu.Add("启动内核")
	d.coreItem.OnClick(func(*application.Context) { d.trayToggleCore() })
	settings := d.settings.Get()
	d.proxyItem = menu.AddCheckbox("系统代理", settings.SystemProxy)
	d.proxyItem.OnClick(func(*application.Context) {
		d.trayToggleSystemProxy()
		d.proxyItem.SetChecked(d.settings.Get().SystemProxy)
	})
	menu.AddSeparator()
	quitItem := menu.Add("退出 ClashNode")
	quitItem.OnClick(func(*application.Context) { d.trayQuit() })
	d.tray.SetMenu(menu)
}

func (d *desktop) updatePlatformTray(state model.CoreState, settings model.Settings) {
	if d.tray == nil || d.coreItem == nil || d.proxyItem == nil {
		return
	}
	label := "启动内核"
	switch state.Status {
	case model.CoreRunning:
		label = "停止内核"
	case model.CoreStarting:
		label = "正在启动…"
	case model.CoreStopping:
		label = "正在停止…"
	}
	busy := state.Status == model.CoreStarting || state.Status == model.CoreStopping
	d.coreItem.SetLabel(label)
	d.coreItem.SetEnabled(!busy)
	d.proxyItem.SetEnabled(!busy)
	d.proxyItem.SetChecked(settings.SystemProxy)
}

func (d *desktop) shutdownPlatformTray() {}
