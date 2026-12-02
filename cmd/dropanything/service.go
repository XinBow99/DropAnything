package main

import (
	"errors"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/XinBow99/DropAnything/internal/core"
	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/settings"
	"github.com/XinBow99/DropAnything/internal/smart"
)

// DesktopService is bound to the frontend: each exported method can be called
// from JavaScript as "main.DesktopService.<Method>". Errors reach the UI as
// rejected promises with the error text, so messages are written for people.
type DesktopService struct {
	engine       *core.Engine
	app          *application.App
	window       *application.WebviewWindow
	settingsPath string
}

// AppInfo is shown at the bottom of the settings screen.
type AppInfo struct {
	Version      string `json:"version"`
	SettingsPath string `json:"settingsPath"`
}

// GetAppInfo returns the version and where the settings are saved.
func (s *DesktopService) GetAppInfo() AppInfo {
	return AppInfo{Version: version, SettingsPath: s.settingsPath}
}

// GetStatus returns the server, network and output-folder snapshot.
func (s *DesktopService) GetStatus() core.Status { return s.engine.Status() }

// GetQRCode returns the code the phone scans.
func (s *DesktopService) GetQRCode() (core.QRCode, error) { return s.engine.QRCode() }

// RefreshQRCode replaces the one-time token now.
func (s *DesktopService) RefreshQRCode() { s.engine.RefreshQR() }

// GetTransfers returns every phone and file of this run, for the 傳送 screen.
func (s *DesktopService) GetTransfers() core.Transfers { return s.engine.Transfers() }

// GetHistory lists the files stored in the current output folder, newest first.
func (s *DesktopService) GetHistory() ([]dedup.Record, error) { return s.engine.History() }

// ListInterfaces lists the network interfaces the QR code can use.
func (s *DesktopService) ListInterfaces() []core.Interface { return s.engine.Interfaces() }

// SetInterface picks the interface for the QR code ("" = automatic).
func (s *DesktopService) SetInterface(name string) error { return s.engine.SetInterface(name) }

// GetSettings returns the saved settings.
func (s *DesktopService) GetSettings() settings.Settings { return s.engine.Settings() }

// SaveSettings validates, applies and saves settings.
func (s *DesktopService) SaveSettings(cfg settings.Settings) error {
	if err := s.engine.SaveSettings(cfg); err != nil {
		return err
	}
	applyTitleBarTheme(s.window, cfg.Theme)
	return nil
}

// PickOutputDir asks for a folder and switches to it. It returns the chosen
// path, or "" when the user cancelled.
func (s *DesktopService) PickOutputDir() (string, error) {
	dir, err := s.app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle("選擇檔案要存到哪個資料夾").
		SetDirectory(s.engine.Settings().OutputDir).
		AttachToWindow(s.window).
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", nil
	}
	if err := s.engine.SetOutputDir(dir); err != nil {
		return "", err
	}
	return dir, nil
}

// OpenOutputDir shows the output folder in the system file manager.
func (s *DesktopService) OpenOutputDir() error {
	dir := s.engine.Settings().OutputDir
	if dir == "" {
		return errors.New("還沒有設定輸出資料夾")
	}
	return s.app.Env.OpenFileManager(dir, false)
}

// RevealFile shows one received file in the system file manager.
func (s *DesktopService) RevealFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return errors.New("找不到這個檔案，可能已經被移動或刪除")
	}
	return s.app.Env.OpenFileManager(path, true)
}

// GetSmartStatus returns the state of the model and the photos waiting for it.
func (s *DesktopService) GetSmartStatus() core.SmartStatus { return s.engine.SmartStatus() }

// StartModelDownload downloads the smart-sorting model in the background. The
// UI asks the user first.
func (s *DesktopService) StartModelDownload() { s.engine.Model().Start() }

// CancelModelDownload stops the download and keeps what arrived.
func (s *DesktopService) CancelModelDownload() { s.engine.Model().Cancel() }

// RemoveModel deletes the model and goes back to sorting by date.
func (s *DesktopService) RemoveModel() error { return s.engine.RemoveModel() }

// NextSmartJob returns the next photo for the model, or nil.
func (s *DesktopService) NextSmartJob() (*core.SmartJob, error) { return s.engine.NextSmart() }

// FinishSmartJob moves a photo to the category the model chose ("" = not sure).
func (s *DesktopService) FinishSmartJob(hash, category string, failed bool) error {
	return s.engine.FinishSmart(hash, category, failed)
}

// RetrySmart classifies the photos that failed again.
func (s *DesktopService) RetrySmart() error { return s.engine.RetrySmart() }

// ListLabels returns the user's own labels.
func (s *DesktopService) ListLabels() []smart.Label { return s.engine.Labels().List() }

// SaveLabel adds or changes a label.
func (s *DesktopService) SaveLabel(in smart.LabelInput) (smart.Label, error) {
	return s.engine.Labels().Save(in)
}

// DeleteLabel removes a label; photos already sorted stay where they are.
func (s *DesktopService) DeleteLabel(id string) error { return s.engine.Labels().Delete(id) }

// ServiceShutdown stops the server when the app quits.
func (s *DesktopService) ServiceShutdown() error {
	s.engine.Stop()
	return nil
}
