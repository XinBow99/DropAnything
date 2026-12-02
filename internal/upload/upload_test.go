package upload

import (
	"context"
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
	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/hashutil"
	"github.com/XinBow99/DropAnything/internal/organizer"
)

type harness struct {
	t   *testing.T
	out string
	srv *httptest.Server

	mu       sync.Mutex
	done     []Result
	failed   []Failure
	progress []Progress
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, out: t.TempDir()}
	// Index outside h.out: Windows cannot delete a folder holding an open file.
	store, err := dedup.OpenJSONL(filepath.Join(t.TempDir(), "index.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	svc, err := New(Config{
		OutDir: h.out,
		Store:  store,
		OnDone: func(r Result) {
			h.mu.Lock()
			h.done = append(h.done, r)
			h.mu.Unlock()
		},
		OnFailed: func(f Failure) {
			h.mu.Lock()
			h.failed = append(h.failed, f)
			h.mu.Unlock()
		},
		OnProgress: func(p Progress) {
			h.mu.Lock()
			h.progress = append(h.progress, p)
			h.mu.Unlock()
		},
	})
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

func hashOf(t *testing.T, content string) string {
	t.Helper()
	sum, err := hashutil.Reader(strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	return sum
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

// create starts an upload and returns the response and upload URL.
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

// upload sends content in one PATCH, announcing hash (the real one if empty).
func (h *harness) upload(name, content, hash string) *http.Response {
	h.t.Helper()
	if hash == "" {
		hash = hashOf(h.t, content)
	}
	resp, url := h.create(len(content), map[string]string{MetaName: name, MetaHash: hash})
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

func (h *harness) outFiles() []string {
	h.t.Helper()
	entries, err := os.ReadDir(h.out)
	if err != nil {
		h.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestResumableUploadIsVerifiedAndStored(t *testing.T) {
	h := newHarness(t)
	content := strings.Repeat("0123456789", 1000)
	lastModified := time.Date(2026, 11, 30, 8, 15, 0, 0, time.UTC)

	resp, url := h.create(len(content), map[string]string{
		MetaName:         "IMG_0001.HEIC",
		MetaMIME:         "image/heic",
		MetaHash:         hashOf(t, content),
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
	last := h.patch(url, half, content[half:])
	if last.StatusCode != http.StatusNoContent || last.Header.Get(ResultHeader) != ResultStored {
		t.Fatalf("patch 2: %d, %s=%q", last.StatusCode, ResultHeader, last.Header.Get(ResultHeader))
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
	if len(h.done) != 1 {
		t.Fatalf("OnDone calls = %d, want 1", len(h.done))
	}
	if r := h.done[0]; r.Outcome != Stored || r.Path != dst || r.Size != int64(len(content)) || r.Device != "iPhone" || r.SessionID != "s1" || r.MIME != "image/heic" {
		t.Errorf("OnDone got %+v", r)
	}
	// The finished upload is gone from tusd's view.
	if r := h.do(http.MethodHead, url, nil, nil); r.StatusCode != http.StatusNotFound {
		t.Errorf("HEAD after finish = %d, want 404", r.StatusCode)
	}
}

func TestDuplicateContentIsSkipped(t *testing.T) {
	h := newHarness(t)
	if r := h.upload("a.jpg", "same bytes", ""); r.Header.Get(ResultHeader) != ResultStored {
		t.Fatalf("first upload: %d %q", r.StatusCode, r.Header.Get(ResultHeader))
	}
	r := h.upload("renamed copy.jpg", "same bytes", "")
	if r.StatusCode != http.StatusNoContent || r.Header.Get(ResultHeader) != ResultDuplicate {
		t.Fatalf("second upload: %d %q", r.StatusCode, r.Header.Get(ResultHeader))
	}
	if files := h.outFiles(); len(files) != 1 || files[0] != "a.jpg" {
		t.Fatalf("output folder = %v, want only a.jpg", files)
	}
	if left := h.tmpEntries(); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
	if h.done[1].Outcome != Duplicate || h.done[1].Path != "" {
		t.Errorf("OnDone for duplicate = %+v", h.done[1])
	}
}

func TestConcurrentDuplicatesStoreOneCopy(t *testing.T) {
	h := newHarness(t)
	const n = 5
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.upload("photo"+strconv.Itoa(i)+".jpg", "identical content", "")
		}()
	}
	wg.Wait()
	if files := h.outFiles(); len(files) != 1 {
		t.Fatalf("stored %d copies (%v), want 1", len(files), files)
	}
}

func TestHashMismatchIsRejected(t *testing.T) {
	h := newHarness(t)
	r := h.upload("a.jpg", "what was sent", hashOf(t, "what the phone hashed"))
	if r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("got %d, want 422", r.StatusCode)
	}
	if files := h.outFiles(); len(files) != 0 {
		t.Fatalf("corrupt upload was stored: %v", files)
	}
	if left := h.tmpEntries(); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
	if len(h.failed) != 1 || h.failed[0].Reason != "hash mismatch" || h.failed[0].SessionID != "s1" || h.failed[0].Name != "a.jpg" {
		t.Errorf("OnFailed calls = %+v", h.failed)
	}
	if len(h.done) != 0 {
		t.Error("OnDone called for a rejected upload")
	}
}

func TestNameCollisionAndUnsafeNames(t *testing.T) {
	h := newHarness(t)
	for i, tc := range []struct{ name, want string }{
		{"IMG.jpg", "IMG.jpg"},
		{"IMG.jpg", "IMG_1.jpg"},
		{"../../evil.txt", "evil.txt"},
		{"CON.txt", "_CON.txt"},
	} {
		content := "data " + strconv.Itoa(i) // distinct content, so no dedup
		if r := h.upload(tc.name, content, ""); r.StatusCode != http.StatusNoContent {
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
	resp, _ := h.create(0, map[string]string{MetaName: "empty.txt", MetaHash: hashOf(t, "")})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(h.out, "empty.txt")); err != nil {
		t.Fatalf("empty file not stored on creation: %v", err)
	}
}

func TestRejectedUploads(t *testing.T) {
	h := newHarness(t)
	valid := hashOf(t, "x")

	for name, meta := range map[string]map[string]string{
		"missing name":   {MetaHash: valid},
		"missing hash":   {MetaName: "a.jpg"},
		"malformed hash": {MetaName: "a.jpg", MetaHash: strings.ToUpper(valid)},
	} {
		t.Run(name, func(t *testing.T) {
			if r, _ := h.create(10, meta); r.StatusCode != http.StatusBadRequest {
				t.Fatalf("got %d", r.StatusCode)
			}
		})
	}
	t.Run("deferred length", func(t *testing.T) {
		r := h.do(http.MethodPost, h.srv.URL+BasePath, nil, map[string]string{
			"Upload-Defer-Length": "1",
			"Upload-Metadata":     encodeMeta(map[string]string{MetaName: "a", MetaHash: valid}),
		})
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d", r.StatusCode)
		}
	})
	t.Run("download is disabled", func(t *testing.T) {
		_, url := h.create(4, map[string]string{MetaName: "a.txt", MetaHash: valid})
		if r := h.do(http.MethodGet, url, nil, nil); r.StatusCode < 400 {
			t.Fatalf("GET upload = %d, want an error", r.StatusCode)
		}
	})
	t.Run("output folder gone", func(t *testing.T) {
		h2 := newHarness(t)
		if err := os.RemoveAll(h2.out); err != nil {
			t.Fatal(err)
		}
		if r, _ := h2.create(4, map[string]string{MetaName: "a.txt", MetaHash: valid}); r.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("got %d, want 503", r.StatusCode)
		}
	})
}

func TestProgressIsReported(t *testing.T) {
	h := newHarness(t)
	content := strings.Repeat("x", 64*1024)
	hash := hashOf(t, content)
	resp, url := h.create(len(content), map[string]string{MetaName: "big.MOV", MetaHash: hash})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	half := len(content) / 2
	h.patch(url, 0, content[:half])
	h.patch(url, half, content[half:])

	// tusd reports a request's last progress when its (deliberately delayed)
	// context ends, so events can arrive late and out of order across
	// requests. Only rely on what the engine relies on: each event describes
	// the upload correctly and never claims more than the file holds.
	deadline := time.Now().Add(3 * time.Second)
	var got []Progress
	for time.Now().Before(deadline) {
		h.mu.Lock()
		got = append([]Progress(nil), h.progress...)
		h.mu.Unlock()
		if len(got) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(got) == 0 {
		t.Fatal("no progress events")
	}
	for _, p := range got {
		if p.Size != int64(len(content)) || p.Hash != hash || p.Name != "big.MOV" || p.SessionID != "s1" || p.UploadID == "" {
			t.Fatalf("progress = %+v", p)
		}
		if p.Offset <= 0 || p.Offset > p.Size || p.Offset%int64(half) != 0 {
			t.Fatalf("progress offset %d, want a PATCH boundary within the file", p.Offset)
		}
		if p.UploadID != got[0].UploadID {
			t.Fatalf("progress for two uploads: %+v", got)
		}
	}
	if len(h.done) != 1 || h.done[0].UploadID != got[0].UploadID {
		t.Fatalf("Result.UploadID = %+v, want the progress upload ID %q", h.done, got[0].UploadID)
	}
}

type fakePlacer struct {
	got []organizer.IncomingFile
}

func (p *fakePlacer) Organize(_ context.Context, f organizer.IncomingFile) (string, error) {
	p.got = append(p.got, f)
	dir := filepath.Join(f.OutDir, "Sorted")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, f.Name)
	return dst, os.Rename(f.TmpPath, dst)
}

func TestPlacerDecidesWhereFilesGo(t *testing.T) {
	out := t.TempDir()
	store, err := dedup.OpenJSONL(filepath.Join(t.TempDir(), "index.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	placer := &fakePlacer{}
	var done []Result
	svc, err := New(Config{OutDir: out, Store: store, Placer: placer, OnDone: func(r Result) { done = append(done, r) }})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, out: out}
	mux := http.NewServeMux()
	mux.Handle(BasePath, svc.Handler())
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)

	content := "photo bytes"
	lm := time.Date(2024, 3, 15, 10, 30, 0, 0, time.UTC)
	resp, url := h.create(len(content), map[string]string{
		MetaName: "../IMG 1.HEIC", MetaHash: hashOf(t, content), MetaMIME: "image/heic",
		MetaLastModified: strconv.FormatInt(lm.UnixMilli(), 10),
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	if r := h.patch(url, 0, content); r.StatusCode != http.StatusNoContent {
		t.Fatalf("patch: %d", r.StatusCode)
	}

	if len(placer.got) != 1 {
		t.Fatalf("placer calls = %d", len(placer.got))
	}
	f := placer.got[0]
	if f.Name != "IMG 1.HEIC" || f.MIME != "image/heic" || !f.LastModified.Equal(lm) || f.OutDir != out || f.Hash != hashOf(t, content) {
		t.Fatalf("placer got %+v", f)
	}
	want := filepath.Join(out, "Sorted", "IMG 1.HEIC")
	if len(done) != 1 || done[0].Path != want {
		t.Fatalf("Result = %+v, want path %s", done, want)
	}
	if recs := store.List(); len(recs) != 1 || recs[0].Path != want {
		t.Fatalf("index = %+v", recs)
	}
}
