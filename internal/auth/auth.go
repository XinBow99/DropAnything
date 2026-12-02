// Package auth controls who may upload. The desktop shows a QR code holding a
// one-time token; a phone redeems it for a session. Exactly one token is valid
// at a time: it is replaced as soon as it is redeemed or expires, and the
// OnRotate callback lets the UI show the new QR code.
//
// Sessions are kept in memory for phase 1 and last until the process exits.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

// DefaultTokenTTL is how long a QR code stays valid.
const DefaultTokenTTL = 10 * time.Minute

// ErrInvalidToken covers wrong, already-used and expired tokens alike, so a
// caller learns nothing about which one it was.
var ErrInvalidToken = errors.New("auth: invalid or expired token")

// Session is one authorised phone.
type Session struct {
	ID        string
	Device    string // short label from the User-Agent, e.g. "iPhone"
	Addr      string // the phone's IP address, to tell two iPhones apart
	CreatedAt time.Time
}

// Options configures a Manager. Zero values pick sensible defaults.
type Options struct {
	TokenTTL time.Duration
	Now      func() time.Time
	// OnRotate is called with the new token whenever it changes. It runs
	// outside the Manager's lock, so it may call back into the Manager.
	OnRotate func(token string, expires time.Time)
}

// Manager issues tokens and tracks sessions. It is safe for concurrent use.
type Manager struct {
	ttl      time.Duration
	now      func() time.Time
	onRotate func(string, time.Time)

	mu       sync.Mutex
	token    string
	expires  time.Time
	sessions map[string]Session
}

// New returns a Manager with a fresh token already issued. OnRotate is not
// called for this first token; read it with Token.
func New(opts Options) *Manager {
	m := &Manager{
		ttl:      opts.TokenTTL,
		now:      opts.Now,
		onRotate: opts.OnRotate,
		sessions: map[string]Session{},
	}
	if m.ttl <= 0 {
		m.ttl = DefaultTokenTTL
	}
	if m.now == nil {
		m.now = time.Now
	}
	m.mu.Lock()
	m.rotateLocked()
	m.mu.Unlock()
	return m
}

// Token returns the currently valid token, replacing it first if it expired.
func (m *Manager) Token() (string, time.Time) {
	m.mu.Lock()
	rotated := m.rotateIfExpiredLocked()
	tok, exp := m.token, m.expires
	m.mu.Unlock()
	if rotated {
		m.notify(tok, exp)
	}
	return tok, exp
}

// Rotate replaces the token right away, e.g. when the user asks for a fresh
// QR code. The old token stops working immediately.
func (m *Manager) Rotate() (string, time.Time) {
	m.mu.Lock()
	m.rotateLocked()
	tok, exp := m.token, m.expires
	m.mu.Unlock()
	m.notify(tok, exp)
	return tok, exp
}

// Redeem exchanges a valid token for a new session and immediately replaces
// the token, so the same QR code cannot be used twice. device and addr only
// describe the phone for the UI.
func (m *Manager) Redeem(token, device, addr string) (Session, error) {
	m.mu.Lock()
	expiredRotation := m.rotateIfExpiredLocked()
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(m.token)) != 1 {
		tok, exp := m.token, m.expires
		m.mu.Unlock()
		if expiredRotation {
			m.notify(tok, exp)
		}
		return Session{}, ErrInvalidToken
	}

	s := Session{ID: randomString(32), Device: device, Addr: addr, CreatedAt: m.now()}
	m.sessions[s.ID] = s
	m.rotateLocked()
	tok, exp := m.token, m.expires
	m.mu.Unlock()

	m.notify(tok, exp)
	return s, nil
}

type ctxKey struct{}

// WithSession returns a copy of ctx carrying s.
func WithSession(ctx context.Context, s Session) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// FromContext returns the session stored by WithSession.
func FromContext(ctx context.Context) (Session, bool) {
	s, ok := ctx.Value(ctxKey{}).(Session)
	return s, ok
}

// Session looks up a session by ID.
func (m *Manager) Session(id string) (Session, bool) {
	if id == "" {
		return Session{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	return s, ok
}

// Run replaces the token when it expires, even if nobody asks for it, so the
// displayed QR code never silently goes stale. It returns when ctx is done.
func (m *Manager) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.Token()
		}
	}
}

func (m *Manager) rotateIfExpiredLocked() bool {
	if m.now().Before(m.expires) {
		return false
	}
	m.rotateLocked()
	return true
}

func (m *Manager) rotateLocked() {
	m.token = randomString(16)
	m.expires = m.now().Add(m.ttl)
}

func (m *Manager) notify(token string, expires time.Time) {
	if m.onRotate != nil {
		m.onRotate(token, expires)
	}
}

// randomString returns n random bytes, URL-safe base64 encoded.
func randomString(n int) string {
	b := make([]byte, n)
	// crypto/rand.Read never returns an error (Go 1.24+); it crashes the
	// program instead if the OS entropy source is broken.
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
