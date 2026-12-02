package fsutil

import (
	"path/filepath"
	"testing"
)

func TestFreeSpace(t *testing.T) {
	n, err := FreeSpace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("a temp folder's volume should have some free space")
	}
	if _, err := FreeSpace(filepath.Join(t.TempDir(), "missing", "deeper")); err == nil {
		t.Fatal("want error for a missing folder")
	}
}
