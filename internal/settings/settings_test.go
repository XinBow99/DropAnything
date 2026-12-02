package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "nope", "settings.json"))
	cfg, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg != Defaults() {
		t.Fatalf("got %+v, want defaults", cfg)
	}
	if cfg.Port != 8765 || cfg.CloseToTray || cfg.Theme != ThemeSystem || cfg.Organize != OrganizeByDate || !strings.HasSuffix(cfg.OutputDir, filepath.Join("Documents", "DropAnything")) {
		t.Errorf("unexpected defaults %+v", cfg)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg", "settings.json")
	s := NewStore(path)
	want := Settings{OutputDir: filepath.Join(t.TempDir(), "out"), Port: 9000, Interface: "Wi-Fi", Organize: OrganizeFlat, CloseToTray: true, Theme: ThemeDark, FirewallGuideSeen: true}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got != want {
		t.Fatalf("Load = %+v, %v; want %+v", got, err, want)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
}

func TestMissingFieldsKeepDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"port": 9001}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.Port = 9001
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDamagedFileReportsErrorAndDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(path).Load()
	if err == nil {
		t.Fatal("want error for damaged file")
	}
	if got != Defaults() {
		t.Fatalf("got %+v, want defaults", got)
	}
}

func TestValidate(t *testing.T) {
	ok := Defaults()
	ok.OutputDir = filepath.Join(t.TempDir(), "out")
	if err := ok.Validate(); err != nil {
		t.Fatalf("defaults invalid: %v", err)
	}
	for name, mutate := range map[string]func(*Settings){
		"empty dir":    func(s *Settings) { s.OutputDir = "" },
		"relative dir": func(s *Settings) { s.OutputDir = "photos" },
		"low port":     func(s *Settings) { s.Port = 80 },
		"high port":    func(s *Settings) { s.Port = 70000 },
		"bad organize": func(s *Settings) { s.Organize = "random" },
		"bad theme":    func(s *Settings) { s.Theme = "blue" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := ok
			mutate(&bad)
			if err := bad.Validate(); err == nil {
				t.Fatal("want error")
			}
			if err := NewStore(filepath.Join(t.TempDir(), "s.json")).Save(bad); err == nil {
				t.Fatal("Save must refuse invalid settings")
			}
		})
	}
}

func TestSmartModeIsAcceptedButNotDefault(t *testing.T) {
	s := Defaults()
	s.OutputDir = filepath.Join(t.TempDir(), "out")
	s.Organize = OrganizeSmart
	if err := s.Validate(); err != nil {
		t.Fatalf("reserved smart mode rejected: %v", err)
	}
	if Defaults().Organize == OrganizeSmart {
		t.Fatal("smart mode must not be the default before it exists")
	}
}

func TestThemes(t *testing.T) {
	for _, theme := range []string{ThemeSystem, ThemeLight, ThemeDark} {
		s := Defaults()
		s.OutputDir = filepath.Join(t.TempDir(), "out")
		s.Theme = theme
		if err := s.Validate(); err != nil {
			t.Errorf("theme %q rejected: %v", theme, err)
		}
	}
	// A settings file from before themes existed follows the system.
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"port": 9001, "closeToTray": true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := NewStore(path).Load()
	if err != nil || got.Theme != ThemeSystem || !got.CloseToTray {
		t.Fatalf("old file = %+v, %v; want theme system and its own closeToTray kept", got, err)
	}
}
