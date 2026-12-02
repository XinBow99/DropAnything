// Package server builds the HTTP handler the phone talks to: the embedded
// mobile web page under /m/, the session endpoint, /api/check, /api/status
// and the tus upload endpoint. It only routes, authenticates and sets
// headers; the work lives in the other packages.
package server

import (
	"errors"
	"io/fs"
	"net/http"
	"strings"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/progress"
)

// Config holds what the handler needs.
type Config struct {
	// Mobile is the built mobile web app (index.html at its root).
	Mobile fs.FS
	// Auth issues tokens and tracks sessions. Required.
	Auth *auth.Manager
	// OnConnect, if set, is called after a phone redeems a token.
	OnConnect func(auth.Session)
	// Files is the tus upload handler, served under /files/ to signed-in
	// phones only. It must strip the /files/ prefix itself.
	Files http.Handler
	// Index answers /api/check. If nil, the endpoint is not served.
	Index HashIndex
	// OnCheck, if set, is told which files a phone is about to send (Needed)
	// or skip, after each /api/check.
	OnCheck func(auth.Session, []CheckedFile)
	// Progress holds per-session counters for /api/status. /api/check adds
	// the files it reports as already present. Defaults to a fresh Tracker.
	Progress *progress.Tracker
}

type server struct {
	mobile    fs.FS
	auth      *auth.Manager
	onConnect func(auth.Session)
	files     http.Handler
	index     HashIndex
	progress  *progress.Tracker
	onCheck   func(auth.Session, []CheckedFile)
}

// New returns the root handler.
func New(cfg Config) http.Handler {
	return newServer(cfg).routes()
}

func newServer(cfg Config) *server {
	s := &server{
		mobile:    cfg.Mobile,
		auth:      cfg.Auth,
		onConnect: cfg.OnConnect,
		files:     cfg.Files,
		index:     cfg.Index,
		progress:  cfg.Progress,
		onCheck:   cfg.OnCheck,
	}
	if s.progress == nil {
		s.progress = &progress.Tracker{}
	}
	return s
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/m/", http.StatusFound)
	})
	mux.Handle("GET /m/", mobileHandler(s.mobile))
	mux.HandleFunc("POST /api/session", s.handleSession)
	mux.Handle("GET /api/status", s.requireSession(http.HandlerFunc(s.handleStatus)))
	if s.index != nil {
		mux.Handle("POST /api/check", s.requireSession(http.HandlerFunc(s.handleCheck)))
	}
	if s.files != nil {
		// tus uses POST, HEAD, PATCH, DELETE and OPTIONS on these paths.
		mux.Handle("/files/", s.requireSession(s.files))
	}
	return securityHeaders(mux)
}

// mobileHandler serves the built page. If the bundle is missing (mobile/ was
// never built) it says so plainly instead of returning a confusing 404.
func mobileHandler(dist fs.FS) http.Handler {
	files := http.StripPrefix("/m/", http.FileServerFS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(dist, "index.html"); errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "mobile web page is not built: run `npm run build` in mobile/ and rebuild", http.StatusServiceUnavailable)
			return
		}
		// Vite puts content-hashed files under assets/, so they never change;
		// everything else (index.html) must be revalidated after an upgrade.
		if strings.HasPrefix(r.URL.Path, "/m/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// csp allows only same-origin resources. The page has no inline scripts or
// styles; 'wasm-unsafe-eval' lets hash-wasm compile its WebAssembly.
const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; " +
	"img-src 'self' data:; connect-src 'self'; worker-src 'self'; object-src 'none'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// The page URL carries a one-time token, so never leak it via Referer.
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
		next.ServeHTTP(w, r)
	})
}
