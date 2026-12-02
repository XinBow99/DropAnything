package organizer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func smartMode() func() string { return func() string { return ModeSmart } }

// movingIndex records relocations like the real index does.
type movingIndex struct{ paths map[string]string }

func (m *movingIndex) Relocate(oldPath, newPath string) error {
	m.paths[oldPath] = newPath
	return nil
}

func TestRuleCategory(t *testing.T) {
	for _, c := range []struct{ name, mime, want string }{
		{"IMG_1.HEIC", "", ""},
		{"IMG_1.MOV", "", ""},
		{"Screenshot_20261202-101500.png", "image/png", "螢幕截圖"},
		{"螢幕擷取畫面 2026-12-02.png", "image/png", "螢幕截圖"},
		{"screenshot notes.txt", "text/plain", "文件"},
		{"租屋合約.PDF", "application/pdf", "文件"},
		{"memo.m4a", "audio/x-m4a", "音訊"},
		{"voice", "audio/ogg", "音訊"},
		{"backup.zip", "application/zip", "壓縮檔"},
		{"setup.xyz", "", "其他"},
	} {
		if got := RuleCategory(c.name, c.mime); got != c.want {
			t.Errorf("RuleCategory(%q, %q) = %q, want %q", c.name, c.mime, got, c.want)
		}
	}
	if !NeedsModel("IMG_1.HEIC", "") || NeedsModel("IMG_1.MOV", "") || NeedsModel("Screenshot_1.png", "image/png") {
		t.Error("only photos the rules cannot sort need the model")
	}
}

func TestSmartModePlacement(t *testing.T) {
	out := t.TempDir()
	o := New(smartMode(), nil)
	for _, c := range []struct{ name, want string }{
		{"IMG_7.JPG", "Photos/2024/03/IMG_7.JPG"},
		{"Screenshot_1.jpg", "Photos/螢幕截圖/2024/03/Screenshot_1.jpg"},
		{"a.pdf", "Files/文件/" + time.Now().Format("2006-01-02") + "/a.pdf"},
	} {
		f := incoming(t, out, c.name, jpegWithDate("2024:03:15 10:30:00"), time.Time{})
		f.ReceivedAt = time.Now()
		dest, err := o.Organize(context.Background(), f)
		if err != nil || rel(t, out, dest) != c.want {
			t.Errorf("%s placed at %v, %v; want %s", c.name, dest, err, c.want)
		}
	}
}

func put(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(path), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRecategorizeKeepsLivePhotoTogether(t *testing.T) {
	out := t.TempDir()
	photo := put(t, filepath.Join(out, "Photos", "2026", "12", "IMG_1.HEIC"))
	video := put(t, filepath.Join(out, "Photos", "2026", "12", "IMG_1.MOV"))
	// The name is taken in the category folder, so the pair gets a new one.
	taken := put(t, filepath.Join(out, "Photos", "食物", "2026", "12", "IMG_1.HEIC"))
	idx := &movingIndex{paths: map[string]string{}}

	dest, err := Recategorize(idx, out, photo, "食物")
	if err != nil {
		t.Fatal(err)
	}
	if got := rel(t, out, dest); got != "Photos/食物/2026/12/IMG_1_1.HEIC" {
		t.Errorf("photo at %s", got)
	}
	if got := rel(t, out, idx.paths[video]); got != "Photos/食物/2026/12/IMG_1_1.MOV" {
		t.Errorf("video at %s", got)
	}
	if idx.paths[photo] != dest {
		t.Error("the index does not know the photo moved")
	}
	if data, _ := os.ReadFile(taken); string(data) != taken {
		t.Error("an existing photo was overwritten")
	}
}

func TestRecategorizeLeavesOtherFoldersAlone(t *testing.T) {
	out := t.TempDir()
	idx := &movingIndex{paths: map[string]string{}}
	for _, p := range []string{"IMG_1.JPG", "Photos/動物/2026/12/IMG_2.JPG", "Mine/2026/12/IMG_3.JPG"} {
		path := put(t, filepath.Join(out, filepath.FromSlash(p)))
		if dest, err := Recategorize(idx, out, path, "食物"); err != nil || dest != path {
			t.Errorf("%s moved to %s, %v", p, dest, err)
		}
	}
}

func TestLateLivePhotoVideoFindsSortedPhoto(t *testing.T) {
	out := t.TempDir()
	taken := time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	put(t, filepath.Join(out, "Photos", "動物", "2026", "12", "IMG_5.HEIC"))
	o := New(smartMode(), nil)
	dest, err := o.Organize(context.Background(), incoming(t, out, "IMG_5.MOV", movWithDate(taken), taken))
	if err != nil || rel(t, out, dest) != "Photos/動物/2026/12/IMG_5.MOV" {
		t.Fatalf("video placed at %v, %v", dest, err)
	}
}
