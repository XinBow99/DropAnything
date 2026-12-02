package upload

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XinBow99/DropAnything/internal/auth"
)

type harness struct {
	t      *testing.T
	out    string
	srv    *httptest.Server
	mu     sync.Mutex
	stored []Stored
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, out: t.TempDir()}
	svc, err := New(Config{OutDir: h.out, OnStored: func(s Stored) {
		h.mu.Lock()
		h.stored = append(h.stored, s)
		h.mu.Unlock()
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Stand-in for the server's requireSession middleware.
	withSession := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.WithSession(r.Context(), auth.Session{ID: "s1", Device: "iPhone"})
		svc.Handler().ServeHTTP(w, r.WithContext(ctx))
	})
	mux := http.NewServeMux()
	mux.Handle(BasePath, withSession)
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) do(method, url string, body io.Reader, headers map[string]string) *http.Response {
	h.t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Tus-Resumable", "1.0.0")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func encodeMeta(meta map[string]string) string {
	var parts []string
	for k, v := range meta {
		parts = append(parts, k+" "+base64.StdEncoding.EncodeToString([]byte(v)))
	}
	return strings.Join(parts, ",")
}

// create starts an upload and returns its URL.
func (h *harness) create(size int, meta map[string]string) (*http.Response, string) {
	h.t.Helper()
	resp := h.do(http.MethodPost, h.srv.URL+BasePath, nil, map[string]string{
		"Upload-Length":   strconv.Itoa(size),
		"Upload-Metadata": encodeMeta(meta),
	})
	return resp, resp.Header.Get("Location")
}

func (h *harness) patch(url string, offset int, chunk string) *http.Response {
	h.t.Helper()
	return h.do(http.MethodPatch, url, strings.NewReader(chunk), map[string]string{
		"Content-Type":  "application/offset+octet-stream",
		"Upload-Offset": strconv.Itoa(offset),
	})
}

func (h *harness) upload(name, content string) *http.Response {
	h.t.Helper()
	resp, url := h.create(len(content), map[string]string{MetaName: name})
	if resp.StatusCode != http.StatusCreated {
		h.t.Fatalf("create %q: %d", name, resp.StatusCode)
	}
	return h.patch(url, 0, content)
}

func (h *harness) tmpEntries() []string {
	h.t.Helper()
	entries, err := os.ReadDir(filepath.Join(h.out, ".dropanything", "tmp"))
	if err != nil {
		h.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestResumableUploadIsStored(t *testing.T) {
	h := newHarness(t)
	content := strings.Repeat("0123456789", 1000)
	lastModified := time.Date(2026, 11, 30, 8, 15, 0, 0, time.UTC)

	resp, url := h.create(len(content), map[string]string{
		MetaName:         "IMG_0001.HEIC",
		MetaMIME:         "image/heic",
		MetaLastModified: strconv.FormatInt(lastModified.UnixMilli(), 10),
		"unexpected":     "dropped",
	})
	if resp.StatusCode != http.StatusCreated || url == "" {
		t.Fatalf("create: %d %q", resp.StatusCode, url)
	}

	// First half, then "reconnect": ask the server where to continue.
	half := len(content) / 2
	if r := h.patch(url, 0, content[:half]); r.StatusCode != http.StatusNoContent {
		t.Fatalf("patch 1: %d", r.StatusCode)
	}
	head := h.do(http.MethodHead, url, nil, nil)
	if got := head.Header.Get("Upload-Offset"); got != strconv.Itoa(half) {
		t.Fatalf("resume offset = %q, want %d", got, half)
	}
	if strings.Contains(head.Header.Get("Upload-Metadata"), "unexpected") {
		t.Error("unknown metadata key was kept")
	}
	if r := h.patch(url, half, content[half:]); r.StatusCode != http.StatusNoContent {
		t.Fatalf("patch 2: %d", r.StatusCode)
	}

	dst := filepath.Join(h.out, "IMG_0001.HEIC")
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != content {
		t.Fatalf("stored file wrong: err=%v len=%d", err, len(got))
	}
	if st, _ := os.Stat(dst); !st.ModTime().Equal(lastModified) {
		t.Errorf("mtime = %v, want %v", st.ModTime(), lastModified)
	}
	if left := h.tmpEntries(); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
	if len(h.stored) != 1 {
		t.Fatalf("OnStored calls = %d, want 1", len(h.stored))
	}
	if s := h.stored[0]; s.Path != dst || s.Size != int64(len(content)) || s.Device != "iPhone" || s.MIME != "image/heic" {
		t.Errorf("OnStored got %+v", s)
	}
	// The finished upload is gone from tusd's view.
	if r := h.do(http.MethodHead, url, nil, nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("HEAD after finish = %d, want 404", r.StatusCode)
	}
}

func TestNameCollisionAndUnsafeNames(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct{ name, want string }{
		{"IMG.jpg", "IMG.jpg"},
		{"IMG.jpg", "IMG_1.jpg"},
		{"../../evil.txt", "evil.txt"},
		{"CON.txt", "_CON.txt"},
	} {
		if r := h.upload(tc.name, "data"); r.StatusCode != http.StatusNoContent {
			t.Fatalf("upload %q: %d", tc.name, r.StatusCode)
		}
		if _, err := os.Stat(filepath.Join(h.out, tc.want)); err != nil {
			t.Errorf("upload %q: want %q in output folder: %v", tc.name, tc.want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(h.out), "evil.txt")); err == nil {
		t.Fatal("path traversal escaped the output folder")
	}
}

func TestEmptyFile(t *testing.T) {
	h := newHarness(t)
	resp, _ := h.create(0, map[string]string{MetaName: "empty.txt"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(h.out, "empty.txt")); err != nil {
		t.Fatalf("empty file not stored on creation: %v", err)
	}
}

func TestRejectedUploads(t *testing.T) {
	h := newHarness(t)

	t.Run("missing name", func(t *testing.T) {
		if r, _ := h.create(10, map[string]string{MetaMIME: "image/jpeg"}); r.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d", r.StatusCode)
		}
	})
	t.Run("deferred length", func(t *testing.T) {
		r := h.do(http.MethodPost, h.srv.URL+BasePath, nil, map[string]string{
			"Upload-Defer-Length": "1",
			"Upload-Metadata":     encodeMeta(map[string]string{MetaName: "a"}),
		})
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d", r.StatusCode)
		}
	})
	t.Run("download is disabled", func(t *testing.T) {
		_, url := h.create(4, map[string]string{MetaName: "a.txt"})
		if r := h.do(http.MethodGet, url, nil, nil); r.StatusCode < 400 {
			t.Fatalf("GET upload = %d, want an error", r.StatusCode)
		}
	})
	t.Run("output folder gone", func(t *testing.T) {
		h2 := newHarness(t)
		if err := os.RemoveAll(h2.out); err != nil {
			t.Fatal(err)
		}
		if r, _ := h2.create(4, map[string]string{MetaName: "a.txt"}); r.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("got %d, want 503", r.StatusCode)
		}
	})
}
