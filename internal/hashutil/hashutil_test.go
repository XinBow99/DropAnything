package hashutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Official BLAKE3 test vectors; hash-wasm's blake3() returns the same strings,
// which is what keeps phone and server hashes comparable.
var vectors = map[string]string{
	"":    "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262",
	"abc": "6437b3ac38465133ffb63b75273a8db548c558465d79db03fd359c6cd5bd9d85",
}

func TestReaderMatchesBLAKE3Vectors(t *testing.T) {
	for in, want := range vectors {
		got, err := Reader(strings.NewReader(in))
		if err != nil || got != want {
			t.Errorf("Reader(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "abc.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := File(path)
	if err != nil || got != vectors["abc"] {
		t.Fatalf("File = %q, %v", got, err)
	}
	if _, err := File(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("want error for missing file")
	}
}

func TestValid(t *testing.T) {
	for s, want := range map[string]bool{
		vectors["abc"]:                  true,
		strings.ToUpper(vectors["abc"]): false,
		vectors["abc"][:63]:             false,
		vectors["abc"] + "0":            false,
		strings.Repeat("g", 64):         false,
		"":                              false,
	} {
		if got := Valid(s); got != want {
			t.Errorf("Valid(%q) = %v, want %v", s, got, want)
		}
	}
}
