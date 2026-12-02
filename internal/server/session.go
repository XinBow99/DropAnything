package server

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/XinBow99/DropAnything/internal/auth"
)

// SessionCookie is the cookie that carries the session ID.
const SessionCookie = "da_session"

// sessionCookieMaxAge bounds how long a phone stays signed in without
// rescanning. Server-side sessions still end when the app exits.
const sessionCookieMaxAge = 24 * 60 * 60

type sessionKey struct{}

// SessionFrom returns the session that requireSession attached to ctx.
func SessionFrom(ctx context.Context) (auth.Session, bool) {
	s, ok := ctx.Value(sessionKey{}).(auth.Session)
	return s, ok
}

type sessionRequest struct {
	Token string `json:"token"`
}

type sessionResponse struct {
	Device string `json:"device"`
}

// handleSession signs a phone in. A phone that already holds a valid session
// cookie gets 200 without a token, so reloading the page does not need a new
// QR code. Otherwise the one-time token from the QR code is redeemed.
func (s *server) handleSession(w http.ResponseWriter, r *http.Request) {
	// Requiring JSON means a cross-site HTML form cannot post here.
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}
	if sess, ok := s.sessionFromCookie(r); ok {
		writeJSON(w, http.StatusOK, sessionResponse{Device: sess.Device})
		return
	}

	var req sessionRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	sess, err := s.auth.Redeem(req.Token, deviceLabel(r.UserAgent()))
	if errors.Is(err, auth.ErrInvalidToken) {
		writeError(w, http.StatusUnauthorized, "invalid_token")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    sess.ID,
		Path:     "/",
		MaxAge:   sessionCookieMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		// No Secure flag: the app is served over plain HTTP on the LAN.
	})
	if s.onConnect != nil {
		s.onConnect(sess)
	}
	writeJSON(w, http.StatusOK, sessionResponse{Device: sess.Device})
}

// requireSession rejects requests without a valid session cookie and puts the
// session into the request context for the wrapped handler.
func (s *server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := s.sessionFromCookie(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "no_session")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, sess)))
	})
}

func (s *server) sessionFromCookie(r *http.Request) (auth.Session, bool) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return auth.Session{}, false
	}
	return s.auth.Session(c.Value)
}

func isJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// Encoding our own small structs cannot fail; a write error means the
	// client went away, and there is nobody left to tell.
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// deviceLabel turns a User-Agent into a short name for logs and the desktop UI.
// Recent iPads present themselves as Macs; that is fine for a label.
func deviceLabel(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "Macintosh"):
		return "Mac"
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	default:
		return "unknown device"
	}
}
