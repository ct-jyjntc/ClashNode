//go:build !darwin

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

func alignNativeWindowButtons(_ *application.WebviewWindow) {}
