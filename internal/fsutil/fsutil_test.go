package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckWritableDir(t *testing.T) {
	dir := t.TempDir()

	t.Run("writable dir", func(t *testing.T) {
		if err := CheckWritableDir(dir); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 0 {
			t.Fatalf("probe file left behind: %v", entries)
		}
	})

	t.Run("missing dir is not created", func(t *testing.T) {
		missing := filepath.Join(dir, "nope")
		if err := CheckWritableDir(missing); err == nil {
			t.Fatal("want error for missing dir")
		}
		if _, err := os.Stat(missing); !os.IsNotExist(err) {
			t.Fatal("CheckWritableDir must not create the folder")
		}
	})

	t.Run("file instead of dir", func(t *testing.T) {
		file := filepath.Join(dir, "a.txt")
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := CheckWritableDir(file); err == nil {
			t.Fatal("want error for regular file")
		}
	})
}
