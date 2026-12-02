package main

import _ "embed"

// appIcon is the app icon (assets/logo/dropanything.svg) rendered at 64 px,
// used for the tray. Regenerate it when the logo changes.
//
//go:embed appicon.png
var appIcon []byte

func trayIcon() []byte { return appIcon }
