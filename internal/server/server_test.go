package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestMobilePage(t *testing.T) {
	h := New(Config{Mobile: fstest.MapFS{
		"index.html":       {Data: []byte("<!doctype html><title>DropAnything</title>")},
		"assets/app-1a.js": {Data: []byte("console.log(1)")},
	}})

	t.Run("root redirects to /m/", func(t *testing.T) {
		rec := get(t, h, "/")
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/m/" {
			t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("index is served, not cached, with security headers", func(t *testing.T) {
		rec := get(t, h, "/m/?t=abc")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "DropAnything") {
			t.Fatalf("got %d %q", rec.Code, rec.Body.String())
		}
		for k, want := range map[string]string{
			"Cache-Control":          "no-cache",
			"Referrer-Policy":        "no-referrer",
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
		} {
			if got := rec.Header().Get(k); got != want {
				t.Errorf("%s = %q, want %q", k, got, want)
			}
		}
		if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Error("missing CSP")
		}
	})

	t.Run("hashed assets are immutable", func(t *testing.T) {
		rec := get(t, h, "/m/assets/app-1a.js")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("got %d, Cache-Control %q", rec.Code, rec.Header().Get("Cache-Control"))
		}
	})

	t.Run("unknown path is 404", func(t *testing.T) {
		if rec := get(t, h, "/nope"); rec.Code != http.StatusNotFound {
			t.Fatalf("got %d", rec.Code)
		}
	})
}

func TestMobileNotBuilt(t *testing.T) {
	h := New(Config{Mobile: fstest.MapFS{".gitkeep": {}}})
	rec := get(t, h, "/m/")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "npm run build") {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}
