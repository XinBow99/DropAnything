package auth

import (
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type rotations struct {
	mu     sync.Mutex
	tokens []string
}

func (r *rotations) record(tok string, _ time.Time) {
	r.mu.Lock()
	r.tokens = append(r.tokens, tok)
	r.mu.Unlock()
}

func (r *rotations) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.tokens)
}

func newTestManager() (*Manager, *fakeClock, *rotations) {
	clock := &fakeClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	rot := &rotations{}
	m := New(Options{TokenTTL: 10 * time.Minute, Now: clock.Now, OnRotate: rot.record})
	return m, clock, rot
}

func TestRedeemIsOneTime(t *testing.T) {
	m, _, rot := newTestManager()
	tok, _ := m.Token()

	s, err := m.Redeem(tok, "iPhone", "192.168.1.42")
	if err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	if s.ID == "" || s.Device != "iPhone" || s.Addr != "192.168.1.42" {
		t.Fatalf("bad session %+v", s)
	}
	if got, ok := m.Session(s.ID); !ok || got != s {
		t.Fatalf("session not stored: %+v %v", got, ok)
	}

	if _, err := m.Redeem(tok, "Android", "192.168.1.42"); err != ErrInvalidToken {
		t.Fatalf("second redeem err = %v, want ErrInvalidToken", err)
	}
	newTok, _ := m.Token()
	if newTok == tok {
		t.Fatal("token was not rotated after redeem")
	}
	if rot.count() != 1 || rot.tokens[0] != newTok {
		t.Fatalf("OnRotate calls = %v, want [%s]", rot.tokens, newTok)
	}
}

func TestTokenExpires(t *testing.T) {
	m, clock, rot := newTestManager()
	tok, exp := m.Token()
	if want := clock.Now().Add(10 * time.Minute); !exp.Equal(want) {
		t.Fatalf("expires = %v, want %v", exp, want)
	}

	clock.Advance(9*time.Minute + 59*time.Second)
	if same, _ := m.Token(); same != tok {
		t.Fatal("token rotated before expiry")
	}

	clock.Advance(time.Second)
	if _, err := m.Redeem(tok, "iPhone", "192.168.1.42"); err != ErrInvalidToken {
		t.Fatalf("expired token redeemed: err = %v", err)
	}
	if rot.count() != 1 {
		t.Fatalf("OnRotate calls = %d, want 1 (expiry)", rot.count())
	}
	fresh, _ := m.Token()
	if fresh == tok {
		t.Fatal("token not replaced after expiry")
	}
	if _, err := m.Redeem(fresh, "iPhone", "192.168.1.42"); err != nil {
		t.Fatalf("fresh token rejected: %v", err)
	}
}

func TestRedeemRejectsWrongAndEmpty(t *testing.T) {
	m, _, rot := newTestManager()
	for _, bad := range []string{"", "nope", "AAAAAAAAAAAAAAAAAAAAAA"} {
		if _, err := m.Redeem(bad, "x", "192.168.1.42"); err != ErrInvalidToken {
			t.Errorf("Redeem(%q) err = %v, want ErrInvalidToken", bad, err)
		}
	}
	if rot.count() != 0 {
		t.Fatal("failed redeem must not rotate the token")
	}
}

func TestSessionLookup(t *testing.T) {
	m, _, _ := newTestManager()
	if _, ok := m.Session(""); ok {
		t.Fatal("empty id must not match")
	}
	if _, ok := m.Session("unknown"); ok {
		t.Fatal("unknown id must not match")
	}
}

func TestOnRotateMayCallBack(t *testing.T) {
	var m *Manager
	done := make(chan string, 1)
	m = New(Options{OnRotate: func(string, time.Time) {
		tok, _ := m.Token() // must not deadlock
		done <- tok
	}})
	tok, _ := m.Token()
	if _, err := m.Redeem(tok, "x", "192.168.1.42"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("OnRotate deadlocked")
	}
}

func TestRotate(t *testing.T) {
	m, clock, rot := newTestManager()
	old, _ := m.Token()
	clock.Advance(3 * time.Minute)

	tok, exp := m.Rotate()
	if tok == old {
		t.Fatal("Rotate kept the old token")
	}
	if want := clock.Now().Add(10 * time.Minute); !exp.Equal(want) {
		t.Errorf("expires = %v, want a fresh 10 minutes (%v)", exp, want)
	}
	if rot.count() != 1 || rot.tokens[0] != tok {
		t.Errorf("OnRotate calls = %v", rot.tokens)
	}
	if _, err := m.Redeem(old, "x", ""); err != ErrInvalidToken {
		t.Errorf("old token still works after Rotate: %v", err)
	}
	if _, err := m.Redeem(tok, "x", ""); err != nil {
		t.Errorf("new token rejected: %v", err)
	}
}
