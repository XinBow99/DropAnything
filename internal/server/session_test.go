package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/XinBow99/DropAnything/internal/auth"
)

const iPhoneUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"

func newTestServer(t *testing.T) (*server, http.Handler, *[]auth.Session) {
	t.Helper()
	var connected []auth.Session
	s := newServer(Config{
		Mobile:    fstest.MapFS{"index.html": {Data: []byte("ok")}},
		Auth:      auth.New(auth.Options{}),
		OnConnect: func(sess auth.Session) { connected = append(connected, sess) },
	})
	return s, s.routes(), &connected
}

func postSession(h http.Handler, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", iPhoneUA)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			return c
		}
	}
	t.Fatal("no session cookie set")
	return nil
}

func TestSessionRedeem(t *testing.T) {
	s, h, connected := newTestServer(t)
	tok, _ := s.auth.Token()

	rec := postSession(h, `{"token":"`+tok+`"}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"device":"iPhone"`) {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body.String())
	}
	c := sessionCookie(t, rec)
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.MaxAge <= 0 {
		t.Errorf("weak cookie: %+v", c)
	}
	if len(*connected) != 1 || (*connected)[0].Device != "iPhone" {
		t.Errorf("OnConnect calls = %+v", *connected)
	}

	t.Run("same token cannot be used again", func(t *testing.T) {
		rec := postSession(h, `{"token":"`+tok+`"}`, nil)
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "invalid_token") {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("valid cookie needs no token (page reload)", func(t *testing.T) {
		rec := postSession(h, `{"token":""}`, c)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
		if len(*connected) != 1 {
			t.Error("reload must not count as a new connection")
		}
	})

	t.Run("unknown cookie and no token is rejected", func(t *testing.T) {
		rec := postSession(h, `{"token":""}`, &http.Cookie{Name: SessionCookie, Value: "forged"})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", rec.Code)
		}
	})
}

func TestSessionRejectsBadRequests(t *testing.T) {
	_, h, _ := newTestServer(t)

	t.Run("non-JSON content type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader("token=x"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("got %d", rec.Code)
		}
	})
	t.Run("malformed JSON", func(t *testing.T) {
		if rec := postSession(h, `{`, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d", rec.Code)
		}
	})
	t.Run("oversized body", func(t *testing.T) {
		big := `{"token":"` + strings.Repeat("a", 4096) + `"}`
		if rec := postSession(h, big, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d", rec.Code)
		}
	})
	t.Run("GET is not allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/session", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got %d", rec.Code)
		}
	})
}

func TestRequireSession(t *testing.T) {
	s, h, _ := newTestServer(t)
	tok, _ := s.auth.Token()
	cookie := sessionCookie(t, postSession(h, `{"token":"`+tok+`"}`, nil))

	protected := s.requireSession(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := auth.FromContext(r.Context())
		if !ok {
			t.Error("session missing from context")
		}
		w.Write([]byte(sess.Device))
	}))

	for name, c := range map[string]*http.Cookie{
		"no cookie":     nil,
		"forged cookie": {Name: SessionCookie, Value: "forged"},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/anything", nil)
			if c != nil {
				req.AddCookie(c)
			}
			rec := httptest.NewRecorder()
			protected.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("got %d", rec.Code)
			}
		})
	}

	t.Run("valid cookie passes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/anything", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != "iPhone" {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
	})
}

func TestDeviceLabel(t *testing.T) {
	for ua, want := range map[string]string{
		iPhoneUA: "iPhone",
		"Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 Chrome/131 Mobile": "Android",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15":          "Mac",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64)":                                     "Windows",
		"": "unknown device",
	} {
		if got := deviceLabel(ua); got != want {
			t.Errorf("deviceLabel(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestFilesRequireSession(t *testing.T) {
	a := auth.New(auth.Options{})
	h := New(Config{
		Mobile: fstest.MapFS{},
		Auth:   a,
		Files: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
		}),
	})
	tok, _ := a.Token()
	cookie := sessionCookie(t, postSession(h, `{"token":"`+tok+`"}`, nil))

	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		want   int
	}{
		{"without session", nil, http.StatusUnauthorized},
		{"with session", cookie, http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/files/", nil)
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestSessionRecordsClientIP(t *testing.T) {
	s, h, connected := newTestServer(t)
	tok, _ := s.auth.Token()
	postSession(h, `{"token":"`+tok+`"}`, nil) // httptest uses RemoteAddr 192.0.2.1:1234
	if len(*connected) != 1 || (*connected)[0].Addr != "192.0.2.1" {
		t.Fatalf("connected = %+v, want Addr 192.0.2.1", *connected)
	}
}
