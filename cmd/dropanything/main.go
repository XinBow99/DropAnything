// Command dropanything is the DropAnything desktop app: a window (Wails v3,
// Svelte UI in desktop/) plus a tray icon around internal/core, which runs the
// server the phones upload to. Closing the window quits, or (a setting) keeps
// the server running in the tray.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/XinBow99/DropAnything/desktop"
	"github.com/XinBow99/DropAnything/internal/core"
	"github.com/XinBow99/DropAnything/internal/settings"
	"github.com/XinBow99/DropAnything/mobile"
)

// version is set at build time: go build -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	settingsPath, err := settings.DefaultPath()
	if err != nil {
		return err
	}

	// The engine loads the settings when it starts; the window is created
	// before that, so read the theme here for its title bar. A broken file
	// gives the defaults, and the engine reports the problem.
	initial, _ := settings.NewStore(settingsPath).Load()

	cache, err := os.UserCacheDir()
	if err != nil {
		return fmt.Errorf("find cache folder: %w", err)
	}

	svc := &DesktopService{settingsPath: settingsPath}
	var show func()
	app := application.New(application.Options{
		Name:        "DropAnything",
		Description: "把手機的照片和檔案透過區網傳到電腦",
		Icon:        appIcon, // window title bar and taskbar
		Services:    []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(desktop.Dist()),
			Middleware: smartAssets(func() *core.Engine { return svc.engine }),
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: false},
		// A second copy would fight over the port; bring the first one forward instead.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "io.github.xinbow99.dropanything",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { show() },
		},
	})

	engine := core.New(settings.NewStore(settingsPath),
		func(name string, data any) { app.Event.Emit(name, data) },
		core.Options{
			Mobile:   mobile.Dist(),
			SmartDir: filepath.Join(filepath.Dir(settingsPath), "smart"),
			ModelDir: filepath.Join(cache, "DropAnything", "models"),
		})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "DropAnything",
		Width:     1120,
		Height:    760,
		MinWidth:  760,
		MinHeight: 560,
		URL:       "/",
		Windows:   application.WindowsWindow{Theme: windowsTheme(initial.Theme)},
	})
	show = func() {
		window.Show()
		window.UnMinimise()
		window.Focus()
	}
	svc.engine, svc.app, svc.window = engine, app, window

	// Closing the window quits, unless the user chose to keep running in the tray.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if engine.Settings().CloseToTray {
			window.Hide()
			e.Cancel()
			return
		}
		app.Quit()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon())
	tray.SetTooltip("DropAnything")
	menu := app.NewMenu()
	menu.Add("開啟 DropAnything").OnClick(func(*application.Context) { show() })
	menu.AddSeparator()
	menu.Add("結束 DropAnything").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(show)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if err := engine.Start(context.Background()); err != nil {
			app.Logger.Error("start engine", "err", err)
		}
	})
	// When the OS switches light/dark, Wails re-themes a window created with
	// the system theme. Queue ours behind it so a pinned light or dark theme
	// (or one changed since the window opened) wins.
	app.Event.OnApplicationEvent(events.Windows.SystemThemeChanged, func(*application.ApplicationEvent) {
		application.InvokeAsync(func() { applyTitleBarTheme(window, engine.Settings().Theme) })
	})

	return app.Run()
}
