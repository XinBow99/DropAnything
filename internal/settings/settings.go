// Package settings loads and saves the desktop app's user settings as JSON
// in the OS config folder (e.g. %AppData%\DropAnything\settings.json).
// Missing fields fall back to defaults, so older files keep working.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Organize modes for the output folder (see internal/organizer).
const (
	OrganizeByDate = "date"
	OrganizeFlat   = "flat"
	// OrganizeSmart is reserved for content-based sorting, not built yet; the
	// UI does not offer it and the organizer treats it as OrganizeByDate.
	OrganizeSmart = "smart"
)

// Window themes. ThemeSystem follows the OS light/dark setting.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Settings is everything the user can change.
type Settings struct {
	// OutputDir is where received files go.
	OutputDir string `json:"outputDir"`
	// Port the phone connects to.
	Port int `json:"port"`
	// Interface is the network interface name used for the QR code; "" = automatic.
	Interface string `json:"interface"`
	// Organize is OrganizeByDate, OrganizeFlat or (reserved) OrganizeSmart.
	Organize string `json:"organize"`
	// CloseToTray keeps the server running in the tray when the window
	// closes; off (the default), closing the window quits the app.
	CloseToTray bool `json:"closeToTray"`
	// Theme is ThemeSystem, ThemeLight or ThemeDark.
	Theme string `json:"theme"`
	// FirewallGuideSeen is set once the first-run firewall guide was dismissed.
	FirewallGuideSeen bool `json:"firewallGuideSeen"`
}

// Defaults returns the settings for a first start.
func Defaults() Settings {
	return Settings{
		OutputDir:   DefaultOutputDir(),
		Port:        8765,
		Organize:    OrganizeByDate,
		CloseToTray: false,
		Theme:       ThemeSystem,
	}
}

// DefaultOutputDir is <home>/Documents/DropAnything.
func DefaultOutputDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "DropAnything"
	}
	return filepath.Join(home, "Documents", "DropAnything")
}

// DefaultPath is <user config dir>/DropAnything/settings.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("settings: find config folder: %w", err)
	}
	return filepath.Join(dir, "DropAnything", "settings.json"), nil
}

// Validate reports the first problem with s, or nil.
func (s Settings) Validate() error {
	switch {
	case s.OutputDir == "":
		return errors.New("輸出資料夾不能是空的")
	case !filepath.IsAbs(s.OutputDir):
		return errors.New("輸出資料夾必須是完整路徑")
	case s.Port < 1024 || s.Port > 65535:
		return errors.New("連接埠必須在 1024 到 65535 之間")
	case s.Organize != OrganizeByDate && s.Organize != OrganizeFlat && s.Organize != OrganizeSmart:
		return fmt.Errorf("不支援的整理方式 %q", s.Organize)
	case s.Theme != ThemeSystem && s.Theme != ThemeLight && s.Theme != ThemeDark:
		return fmt.Errorf("不支援的外觀 %q", s.Theme)
	}
	return nil
}

// Store reads and writes one settings file.
type Store struct {
	path string
}

// NewStore returns a Store for path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Path is the file the store uses.
func (s *Store) Path() string { return s.path }

// Load returns the saved settings, or Defaults() when there is no file yet.
// Fields missing from the file keep their default values.
func (s *Store) Load() (Settings, error) {
	cfg := Defaults()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("settings: read %s: %w", s.path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Defaults(), fmt.Errorf("settings: %s is damaged: %w", s.path, err)
	}
	return cfg, nil
}

// Save validates cfg and writes it atomically (temp file + rename), so a
// crash never leaves a half-written settings file.
func (s *Store) Save(cfg Settings) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("settings: create folder: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), "settings-*.json")
	if err != nil {
		return fmt.Errorf("settings: write: %w", err)
	}
	_, werr := tmp.Write(append(data, '\n'))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("settings: write: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("settings: save: %w", err)
	}
	return nil
}
