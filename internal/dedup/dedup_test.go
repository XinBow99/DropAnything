package dedup

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func hashOf(c byte) string { return strings.Repeat(string(c), 64) }

func storedFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func open(t *testing.T, path string) *JSONL {
	t.Helper()
	s, err := OpenJSONL(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestHasAndAdd(t *testing.T) {
	dir := t.TempDir()
	s := open(t, filepath.Join(dir, ".dropanything", "index.jsonl"))

	if ok, err := s.Has(hashOf('a')); ok || err != nil {
		t.Fatalf("empty store Has = %v, %v", ok, err)
	}
	p := storedFile(t, dir, "a.jpg")
	if err := s.Add(Record{Hash: hashOf('a'), Size: 5, Name: "a.jpg", Path: p, StoredAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Has(hashOf('a')); !ok || err != nil {
		t.Fatalf("Has after Add = %v, %v", ok, err)
	}
	if ok, _ := s.Has(hashOf('b')); ok {
		t.Fatal("unknown hash reported as present")
	}
}

func TestSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, "index.jsonl")
	s := open(t, index)
	p := storedFile(t, dir, "a.jpg")
	if err := s.Add(Record{Hash: hashOf('a'), Path: p}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s2 := open(t, index)
	if ok, err := s2.Has(hashOf('a')); !ok || err != nil {
		t.Fatalf("after reopen Has = %v, %v", ok, err)
	}
}

func TestDeletedFileIsNotADuplicate(t *testing.T) {
	dir := t.TempDir()
	s := open(t, filepath.Join(dir, "index.jsonl"))
	p := storedFile(t, dir, "a.jpg")
	if err := s.Add(Record{Hash: hashOf('a'), Path: p}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Has(hashOf('a')); ok || err != nil {
		t.Fatalf("deleted file still counted: %v, %v", ok, err)
	}

	// Uploading it again replaces the record.
	p2 := storedFile(t, dir, "a_again.jpg")
	if err := s.Add(Record{Hash: hashOf('a'), Path: p2}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Has(hashOf('a')); !ok {
		t.Fatal("re-added file not found")
	}
}

func TestTornLastLineIsSkippedAndRepaired(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, "index.jsonl")
	p := storedFile(t, dir, "a.jpg")
	good := `{"hash":"` + hashOf('a') + `","path":` + jsonString(p) + "}\n"
	torn := `{"hash":"` + hashOf('b') + `","pa` // crash mid-write, no newline
	if err := os.WriteFile(index, []byte(good+"not json\n"+torn), 0o644); err != nil {
		t.Fatal(err)
	}

	s := open(t, index)
	if s.Len() != 1 {
		t.Fatalf("Len = %d, want 1", s.Len())
	}
	p2 := storedFile(t, dir, "c.jpg")
	if err := s.Add(Record{Hash: hashOf('c'), Path: p2}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s2 := open(t, index)
	for _, h := range []string{hashOf('a'), hashOf('c')} {
		if ok, _ := s2.Has(h); !ok {
			t.Errorf("record %s lost after repair", h[:4])
		}
	}
}

func TestConcurrentAdd(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, "index.jsonl")
	s := open(t, index)
	p := storedFile(t, dir, "x")
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Add(Record{Hash: strings.Repeat("0", 62) + string(rune('a'+i%26)) + string(rune('a'+i/26)), Path: p}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	s.Close()
	if got := open(t, index).Len(); got != 50 {
		t.Fatalf("Len after reopen = %d, want 50 (interleaved writes?)", got)
	}
}

func jsonString(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}

func TestListNewestFirst(t *testing.T) {
	dir := t.TempDir()
	s := open(t, filepath.Join(dir, "index.jsonl"))
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i, name := range []string{"old.jpg", "new.jpg", "mid.jpg"} {
		at := base.Add(map[string]time.Duration{"old.jpg": 0, "mid.jpg": time.Hour, "new.jpg": 2 * time.Hour}[name])
		if err := s.Add(Record{Hash: hashOf(byte('a' + i)), Name: name, Path: filepath.Join(dir, name), StoredAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	// The same content stored again replaces its entry instead of adding one.
	if err := s.Add(Record{Hash: hashOf('a'), Name: "old.jpg", Path: filepath.Join(dir, "old again.jpg"), StoredAt: base.Add(3 * time.Hour)}); err != nil {
		t.Fatal(err)
	}

	got := s.List()
	var names []string
	for _, r := range got {
		names = append(names, filepath.Base(r.Path))
	}
	want := []string{"old again.jpg", "new.jpg", "mid.jpg"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("List = %v, want %v", names, want)
	}
}

func TestRelocate(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, "index.jsonl")
	s := open(t, index)
	oldPath := storedFile(t, dir, "IMG_1.MOV")
	if err := s.Add(Record{Hash: hashOf('a'), Name: "IMG_1.MOV", Path: oldPath}); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(dir, "moved.MOV")
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	if err := s.Relocate(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Has(hashOf('a')); !ok {
		t.Fatal("moved file no longer counts as stored")
	}
	s.Close()
	if got := open(t, index).List(); len(got) != 1 || got[0].Path != newPath {
		t.Fatalf("after reopen: %+v", got)
	}
	if err := open(t, filepath.Join(dir, "other.jsonl")).Relocate("nope", "x"); err == nil {
		t.Fatal("relocating an unknown path should fail")
	}
}
