package gui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ct-jyjntc/clashnode/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type hotkeyBinding struct {
	action   string
	callback func()
}

func (s *Server) syncHotkeys(settings model.Settings) error {
	s.hotkeyMu.Lock()
	defer s.hotkeyMu.Unlock()

	desiredByAction := map[string]string{
		"show":  strings.TrimSpace(settings.Hotkeys.ShowWindow),
		"core":  strings.TrimSpace(settings.Hotkeys.ToggleCore),
		"proxy": strings.TrimSpace(settings.Hotkeys.ToggleSystemProxy),
		"tun":   strings.TrimSpace(settings.Hotkeys.ToggleTun),
	}
	desired := make(map[string]hotkeyBinding, len(desiredByAction))
	for action, accelerator := range desiredByAction {
		if accelerator == "" {
			continue
		}
		if existing, ok := desired[accelerator]; ok && existing.action != action {
			return fmt.Errorf("快捷键 %s 不能同时绑定多个操作", accelerator)
		}
		desired[accelerator] = hotkeyBinding{action: action, callback: s.hotkeyCallback(action)}
	}
	if s.app == nil || s.app.GlobalShortcut == nil {
		if len(desired) == 0 {
			s.registeredHotkeys = map[string]hotkeyBinding{}
			return nil
		}
		return errors.New("当前平台不支持全局快捷键")
	}
	if len(desired) == 0 {
		for accelerator := range s.registeredHotkeys {
			_ = s.app.GlobalShortcut.Unregister(accelerator)
			delete(s.registeredHotkeys, accelerator)
		}
		return nil
	}

	for accelerator, current := range s.registeredHotkeys {
		next, keep := desired[accelerator]
		if keep && next.action == current.action {
			continue
		}
		_ = s.app.GlobalShortcut.Unregister(accelerator)
		delete(s.registeredHotkeys, accelerator)
	}
	for accelerator, binding := range desired {
		if current, ok := s.registeredHotkeys[accelerator]; ok && current.action == binding.action {
			continue
		}
		if err := s.app.GlobalShortcut.Register(accelerator, binding.callback); err != nil {
			s.core.AppendLog("warning", "[hotkey] "+err.Error())
			return fmt.Errorf("快捷键 %s 无效或已被其他应用占用", accelerator)
		}
		s.registeredHotkeys[accelerator] = binding
	}
	return nil
}

func (s *Server) hotkeyCallback(action string) func() {
	switch action {
	case "show":
		return func() {
			application.InvokeSync(func() {
				if s.window == nil {
					return
				}
				s.window.Show()
				s.window.Focus()
			})
		}
	case "core":
		return s.toggleCoreFromHotkey
	case "proxy":
		return s.toggleProxyFromHotkey
	case "tun":
		return s.toggleTunFromHotkey
	default:
		return func() {}
	}
}

func (s *Server) toggleCoreFromHotkey() {
	state := s.core.State()
	if state.Status == model.CoreRunning {
		if _, err := s.core.Stop(); err != nil {
			s.core.AppendLog("warning", "[hotkey] "+err.Error())
		}
		return
	}
	if state.Status == model.CoreStarting || state.Status == model.CoreStopping {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	if _, err := s.core.Start(ctx); err != nil {
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
	}
}

func (s *Server) toggleProxyFromHotkey() {
	if state := s.core.State(); state.Status == model.CoreStarting || state.Status == model.CoreStopping {
		return
	}
	old := s.settings.Get()
	next := !old.SystemProxy
	if _, err := s.settings.Patch([]byte(fmt.Sprintf(`{"systemProxy":%t}`, next))); err != nil {
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
		return
	}
	if err := s.core.SyncSystemProxy(); err != nil {
		_, _ = s.settings.Replace(old)
		_ = s.core.SyncSystemProxy()
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
	}
}

func (s *Server) toggleTunFromHotkey() {
	if state := s.core.State(); state.Status == model.CoreStarting || state.Status == model.CoreStopping {
		return
	}
	old := s.settings.Get()
	if !old.Tun {
		if err := s.core.AuthorizeTun(); err != nil {
			s.core.AppendLog("warning", "[hotkey] "+err.Error())
			return
		}
	}
	next, err := s.settings.Patch([]byte(fmt.Sprintf(`{"tun":%t}`, !old.Tun)))
	if err != nil {
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
		return
	}
	if _, err := s.core.ApplySettings(old, next); err != nil {
		_, _ = s.settings.Replace(old)
		_, _ = s.core.ApplySettings(next, old)
		s.core.AppendLog("warning", "[hotkey] "+err.Error())
	}
}
