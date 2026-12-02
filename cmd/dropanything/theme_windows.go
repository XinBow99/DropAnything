package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"

	"github.com/XinBow99/DropAnything/internal/settings"
)

// applyTitleBarTheme switches the native title bar to match theme while the
// app runs. Wails only sets it when the window is created (and follows the
// system afterwards for SystemDefault), so changing the setting needs this.
func applyTitleBarTheme(window *application.WebviewWindow, theme string) {
	application.InvokeAsync(func() {
		hwnd := uintptr(window.NativeWindow())
		if hwnd == 0 {
			return
		}
		dark := theme == settings.ThemeDark || (theme == settings.ThemeSystem && w32.IsCurrentlyDarkMode())
		w32.SetTheme(hwnd, dark)
	})
}
