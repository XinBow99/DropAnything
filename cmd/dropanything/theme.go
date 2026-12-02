package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/XinBow99/DropAnything/internal/settings"
)

// windowsTheme maps the saved theme to the Windows title bar theme the window
// is created with. The web UI themes itself (desktop/src/lib/theme.ts).
func windowsTheme(theme string) application.Theme {
	switch theme {
	case settings.ThemeLight:
		return application.Light
	case settings.ThemeDark:
		return application.Dark
	default:
		return application.SystemDefault
	}
}
