//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// applyTitleBarTheme is a no-op outside Windows: the macOS and Linux title
// bars follow the system theme.
func applyTitleBarTheme(*application.WebviewWindow, string) {}
