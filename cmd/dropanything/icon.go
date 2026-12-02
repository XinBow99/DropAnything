package main

import _ "embed"

// appIcon is the app icon (assets/logo/dropanything.svg) rendered at 256 px.
// It is the window and taskbar icon (Wails falls back to Options.Icon when the
// exe carries no icon resource) and the tray icon. Re-render it when the logo
// changes.
//
//go:embed appicon.png
var appIcon []byte

func trayIcon() []byte { return appIcon }
