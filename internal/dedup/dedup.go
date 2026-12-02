// Package dedup remembers which files (by content hash) are already on the
// computer, so a phone never uploads the same photo twice.
//
// Store is the interface the rest of the app uses. Phase 1 implements it with
// an append-only JSON Lines file; phase 2 replaces that with SQLite.
package dedup

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Record is one stored file.
type Record struct {
	Hash     string    `json:"hash"`
	Size     int64     `json:"size"`
	Name     string    `json:"name"` // name sent by the phone
	MIME     string    `json:"mime,omitempty"`
	Path     string    `json:"path"` // absolute path on disk
	StoredAt time.Time `json:"storedAt"`
	// Category is the smart-sorting folder the file went to, if any.
	Category string `json:"category,omitempty"`
	// Smart says where a photo stands with the model; empty once it is sorted
	// and for files the model never looks at.
	Smart string `json:"smart,omitempty"`
}

// Values of Record.Smart.
const (
	SmartPending = "pending" // waiting for the model
	SmartFailed  = "failed"  // the model could not read it
	SmartUnsure  = "unsure"  // looked at, but fits no category
)

// Store answers "do we already have this file?" and records new ones.
type Store interface {
	// Has reports whether a file with this hash is stored and still on disk.
	Has(hash string) (bool, error)
	// Add records a stored file. Adding a hash again replaces the old record.
	Add(Record) error
}

// JSONL is a Store backed by a JSON Lines file. All records are held in
// memory; the file is only appended to, so a crash loses at most the line
// being written. It is safe for concurrent use.
type JSONL struct {
	mu      sync.Mutex
	f       *os.File
	records map[string]Record
}

// OpenJSONL loads path (creating it and its folder if needed). Lines that
// cannot be parsed, such as one cut short by a crash, are skipped.
func OpenJSONL(path string) (*JSONL, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("dedup: create folder: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("dedup: open index: %w", err)
	}
	s := &JSONL{f: f, records: map[string]Record{}}

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	endsWithNewline := true
	for sc.Scan() {
		line := sc.Bytes()
		var r Record
		if json.Unmarshal(line, &r) == nil && r.Hash != "" {
			s.records[r.Hash] = r
		}
	}
	if err := sc.Err(); err != nil {
		f.Close()
		return nil, fmt.Errorf("dedup: read index: %w", err)
	}

	// If the last write was cut short, start the next record on a new line.
	if st, err := f.Stat(); err == nil && st.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, st.Size()-1); err == nil {
			endsWithNewline = last[0] == '\n'
		}
	}
	if !endsWithNewline {
		if _, err := f.Write([]byte("\n")); err != nil {
			f.Close()
			return nil, fmt.Errorf("dedup: repair index: %w", err)
		}
	}
	return s, nil
}

// Has implements Store. A record whose file was since deleted or moved away
// does not count, so the user can upload it again.
func (s *JSONL) Has(hash string) (bool, error) {
	s.mu.Lock()
	r, ok := s.records[hash]
	s.mu.Unlock()
	if !ok {
		return false, nil
	}
	_, err := os.Stat(r.Path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("dedup: check %q: %w", r.Path, err)
	}
}

// Add implements Store. The line is flushed to disk before Add returns.
func (s *JSONL) Add(r Record) error {
	line, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("dedup: encode record: %w", err)
	}
	line = append(line, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.f.Write(line); err != nil {
		return fmt.Errorf("dedup: write index: %w", err)
	}
	if err := s.f.Sync(); err != nil {
		return fmt.Errorf("dedup: sync index: %w", err)
	}
	s.records[r.Hash] = r
	return nil
}

// List returns every stored file, newest first. A file re-uploaded after it
// was deleted appears once, with its latest record.
func (s *JSONL) List() []Record {
	s.mu.Lock()
	list := make([]Record, 0, len(s.records))
	for _, r := range s.records {
		list = append(list, r)
	}
	s.mu.Unlock()
	sort.Slice(list, func(i, j int) bool {
		if !list[i].StoredAt.Equal(list[j].StoredAt) {
			return list[i].StoredAt.After(list[j].StoredAt)
		}
		return list[i].Path < list[j].Path
	})
	return list
}

// Get returns the record of a stored file.
func (s *JSONL) Get(hash string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[hash]
	return r, ok
}

// Update changes one record and saves it.
func (s *JSONL) Update(hash string, change func(*Record)) error {
	r, ok := s.Get(hash)
	if !ok {
		return fmt.Errorf("dedup: no stored file with hash %q", hash)
	}
	change(&r)
	return s.Add(r)
}

// WithSmart returns the records in the given Smart state, oldest first.
func (s *JSONL) WithSmart(state string) []Record {
	s.mu.Lock()
	var list []Record
	for _, r := range s.records {
		if r.Smart == state {
			list = append(list, r)
		}
	}
	s.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].StoredAt.Before(list[j].StoredAt) })
	return list
}

// Relocate records that the stored file at oldPath was moved to newPath.
func (s *JSONL) Relocate(oldPath, newPath string) error {
	s.mu.Lock()
	var rec Record
	found := false
	for _, r := range s.records {
		if r.Path == oldPath {
			rec, found = r, true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return fmt.Errorf("dedup: no stored file at %q", oldPath)
	}
	rec.Path = newPath
	return s.Add(rec)
}

// Len returns the number of known hashes.
func (s *JSONL) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

// Close closes the index file.
func (s *JSONL) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Close()
}
