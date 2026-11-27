//go:build darwin

package gui

/*
void clashnode_offset_window_buttons(void *windowPtr, double verticalOffset);
*/
import "C"

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

func alignNativeWindowButtons(window *application.WebviewWindow) {
	if window == nil {
		return
	}
	native := window.NativeWindow()
	if native == nil {
		return
	}
	application.InvokeSync(func() {
		C.clashnode_offset_window_buttons(native, C.double(5))
	})
}
