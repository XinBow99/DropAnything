package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func TestSafeName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"IMG_0001.HEIC", "IMG_0001.HEIC"},
		{"假期照片 2026.jpg", "假期照片 2026.jpg"},
		{"../../etc/passwd", "passwd"},
		{`..\..\Windows\win.ini`, "win.ini"},
		{"/abs/path/a.txt", "a.txt"},
		{`a<b>c:d"e|f?g*h.txt`, "a_b_c_d_e_f_g_h.txt"},
		{"tab\tnew\nline.txt", "tab_new_line.txt"},
		{"trailing dots... ", "trailing dots"},
		{"  leading.txt", "leading.txt"},
		{"..", "file"},
		{".", "file"},
		{"", "file"},
		{"dir/", "file"},
		{"CON", "_CON"},
		{"con.txt", "_con.txt"},
		{"NUL.tar.gz", "_NUL.tar.gz"},
		{"COM1.log", "_COM1.log"},
		{"lpt9", "_lpt9"},
		{"COM10.txt", "COM10.txt"},
		{"CONSOLE.txt", "CONSOLE.txt"},
		{".profile", ".profile"},
		{"bad\xffutf8.txt", "bad_utf8.txt"},
	}
	for _, tt := range tests {
		if got := SafeName(tt.in); got != tt.want {
			t.Errorf("SafeName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSafeNameTruncates(t *testing.T) {
	long := strings.Repeat("照", 100) + ".HEIC" // 300 bytes of base
	got := SafeName(long)
	if len(got) > maxNameBytes {
		t.Fatalf("len = %d, want <= %d", len(got), maxNameBytes)
	}
	if !strings.HasSuffix(got, ".HEIC") {
		t.Fatalf("extension lost: %q", got)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("split a UTF-8 character: %q", got)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMoveUnique(t *testing.T) {
	root := t.TempDir()
	tmp := filepath.Join(root, "tmp")
	out := filepath.Join(root, "out")
	for _, d := range []string{tmp, out} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for i, want := range []string{"IMG.HEIC", "IMG_1.HEIC", "IMG_2.HEIC"} {
		src := filepath.Join(tmp, "upload")
		content := strings.Repeat("x", i+1)
		writeFile(t, src, content)

		dst, err := MoveUnique(src, out, "IMG.HEIC")
		if err != nil {
			t.Fatalf("move %d: %v", i, err)
		}
		if filepath.Base(dst) != want {
			t.Fatalf("move %d landed at %q, want %q", i, filepath.Base(dst), want)
		}
		if readFile(t, dst) != content {
			t.Fatalf("move %d: content mismatch", i)
		}
		if _, err := os.Stat(src); !os.IsNotExist(err) {
			t.Fatalf("move %d: source still exists", i)
		}
	}
	if readFile(t, filepath.Join(out, "IMG.HEIC")) != "x" {
		t.Fatal("first file was overwritten")
	}
}

func TestMoveUniqueNoExtensionAndDotfile(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ name, second string }{
		{"README", "README_1"},
		{".profile", ".profile_1"},
	} {
		for range 2 {
			src := filepath.Join(root, "src")
			writeFile(t, src, "x")
			if _, err := MoveUnique(src, root, tc.name); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.Stat(filepath.Join(root, tc.second)); err != nil {
			t.Fatalf("want %s: %v", tc.second, err)
		}
	}
}

func TestMoveUniqueConcurrent(t *testing.T) {
	root := t.TempDir()
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		src := filepath.Join(root, "src", strings.Repeat("s", i+1))
		if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, src, src)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := MoveUnique(src, root, "same.jpg")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	matches, _ := filepath.Glob(filepath.Join(root, "same*.jpg"))
	if len(matches) != n {
		t.Fatalf("got %d files, want %d (something was overwritten)", len(matches), n)
	}
}

func TestMoveUniqueMissingSource(t *testing.T) {
	root := t.TempDir()
	if _, err := MoveUnique(filepath.Join(root, "nope"), root, "a.txt"); err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("reservation left behind after failed move")
	}
}
