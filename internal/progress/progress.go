// Package progress keeps per-session counters of what the server did with a
// phone's files: stored, skipped (already on the computer) and failed. It
// feeds GET /api/status now and the desktop UI's progress view in phase 3.
//
// Counts are as seen by the server. A file the phone skips on its own (the
// same content picked twice) never reaches the server and is not counted.
package progress

import "sync"

// Counts is a snapshot for one session.
type Counts struct {
	Stored      int   `json:"stored"`
	Skipped     int   `json:"skipped"`
	Failed      int   `json:"failed"`
	StoredBytes int64 `json:"storedBytes"`
}

// Tracker is safe for concurrent use. The zero value is ready to use.
type Tracker struct {
	mu       sync.Mutex
	sessions map[string]*Counts
}

// Stored records a file that was received and saved.
func (t *Tracker) Stored(session string, size int64) {
	t.update(session, func(c *Counts) {
		c.Stored++
		c.StoredBytes += size
	})
}

// Skipped records n files the computer already had.
func (t *Tracker) Skipped(session string, n int) {
	if n <= 0 {
		return
	}
	t.update(session, func(c *Counts) { c.Skipped += n })
}

// Failed records a file that could not be saved.
func (t *Tracker) Failed(session string) {
	t.update(session, func(c *Counts) { c.Failed++ })
}

// Get returns the counts for a session (zero if nothing happened yet).
func (t *Tracker) Get(session string) Counts {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c, ok := t.sessions[session]; ok {
		return *c
	}
	return Counts{}
}

func (t *Tracker) update(session string, fn func(*Counts)) {
	if session == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sessions == nil {
		t.sessions = map[string]*Counts{}
	}
	c, ok := t.sessions[session]
	if !ok {
		c = &Counts{}
		t.sessions[session] = c
	}
	fn(c)
}
