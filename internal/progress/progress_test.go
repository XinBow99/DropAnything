package progress

import (
	"sync"
	"testing"
)

func TestCountsPerSession(t *testing.T) {
	var tr Tracker
	tr.Stored("a", 100)
	tr.Stored("a", 50)
	tr.Skipped("a", 3)
	tr.Failed("a")
	tr.Stored("b", 7)
	tr.Skipped("b", 0) // no-op
	tr.Stored("", 1)   // no session: ignored

	if got, want := tr.Get("a"), (Counts{Stored: 2, Skipped: 3, Failed: 1, StoredBytes: 150}); got != want {
		t.Errorf("a = %+v, want %+v", got, want)
	}
	if got, want := tr.Get("b"), (Counts{Stored: 1, StoredBytes: 7}); got != want {
		t.Errorf("b = %+v, want %+v", got, want)
	}
	if got := tr.Get("unknown"); got != (Counts{}) {
		t.Errorf("unknown = %+v, want zero", got)
	}
	if got := tr.Get(""); got != (Counts{}) {
		t.Errorf("empty session = %+v, want zero", got)
	}
}

func TestConcurrentUpdates(t *testing.T) {
	var tr Tracker
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(3)
		go func() { defer wg.Done(); tr.Stored("s", 1) }()
		go func() { defer wg.Done(); tr.Skipped("s", 2) }()
		go func() { defer wg.Done(); tr.Failed("s") }()
	}
	wg.Wait()
	if got, want := tr.Get("s"), (Counts{Stored: 100, Skipped: 200, Failed: 100, StoredBytes: 100}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
