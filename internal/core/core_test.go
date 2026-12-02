package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/XinBow99/DropAnything/internal/hashutil"
	"github.com/XinBow99/DropAnything/internal/settings"
)

type recorder struct {
	mu     sync.Mutex
	events []string
	data   []any
}

func (r *recorder) emit(name string, data any) {
	r.mu.Lock()
	r.events = append(r.events, name)
	r.data = append(r.data, data)
	r.mu.Unlock()
}

// last returns the most recent data for an event name, waiting briefly for it.
func (r *recorder) last(t *testing.T, name string) any {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		for i := len(r.events) - 1; i >= 0; i-- {
			if r.events[i] == name {
				d := r.data[i]
				r.mu.Unlock()
				return d
			}
		}
		r.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("event %q never emitted", name)
	return nil
}

func (r *recorder) count(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if e == name {
			n++
		}
	}
	return n
}

type harness struct {
	t     *testing.T
	e     *Engine
	rec   *recorder
	store *settings.Store
	base  string
}

// start runs an Engine whose settings point at outDir (which may not exist).
func start(t *testing.T, outDir string) *harness {
	t.Helper()
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	cfg := settings.Defaults()
	cfg.OutputDir = outDir
	// Most tests check where files land; keep them flat unless a test is
	// about organizing (it switches to by-date itself).
	cfg.Organize = settings.OrganizeFlat
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	e := New(store, rec.emit, Options{
		ListenAddr: "127.0.0.1:0",
		Mobile:     fstest.MapFS{"index.html": {Data: []byte("ok")}},
		SmartDir:   t.TempDir(),
		ModelDir:   t.TempDir(),
	})
	if err := e.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Stop)
	return &harness{t: t, e: e, rec: rec, store: store, base: "http://127.0.0.1:" + strconv.Itoa(e.Status().Port)}
}

// signIn redeems the current token like a phone would and returns its cookie.
func (h *harness) signIn() *http.Cookie {
	h.t.Helper()
	tok, _ := h.e.auth.Token()
	req, _ := http.NewRequest(http.MethodPost, h.base+"/api/session", strings.NewReader(`{"token":"`+tok+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == "da_session" {
			return c
		}
	}
	h.t.Fatalf("sign-in failed: %d", resp.StatusCode)
	return nil
}

// upload sends content with tus (create + one PATCH) and returns the final status code.
func (h *harness) upload(cookie *http.Cookie, name, content string) int {
	h.t.Helper()
	hash, _ := hashutil.Reader(strings.NewReader(content))
	meta := "name " + base64.StdEncoding.EncodeToString([]byte(name)) + ",hash " + base64.StdEncoding.EncodeToString([]byte(hash))
	req, _ := http.NewRequest(http.MethodPost, h.base+"/files/", nil)
	req.Header.Set("Tus-Resumable", "1.0.0")
	req.Header.Set("Upload-Length", strconv.Itoa(len(content)))
	req.Header.Set("Upload-Metadata", meta)
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return resp.StatusCode
	}
	patch, _ := http.NewRequest(http.MethodPatch, resp.Header.Get("Location"), strings.NewReader(content))
	patch.Header.Set("Tus-Resumable", "1.0.0")
	patch.Header.Set("Content-Type", "application/offset+octet-stream")
	patch.Header.Set("Upload-Offset", "0")
	patch.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(patch)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestStartWithUsableFolder(t *testing.T) {
	out := t.TempDir()
	h := start(t, out)
	st := h.e.Status()
	if !st.Running || st.ServerError != "" || st.Port == 0 {
		t.Fatalf("server not running: %+v", st)
	}
	if !st.OutputOK || st.OutputDir != out || st.FreeBytes == 0 {
		t.Fatalf("output folder not ready: %+v", st)
	}
	if h.rec.count(EventStatus) == 0 {
		t.Error("Start did not emit a status")
	}
}

func TestMissingFolderRefusesUploadsUntilFixed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "unplugged-drive")
	h := start(t, missing)

	st := h.e.Status()
	if st.OutputOK || st.OutputError == "" {
		t.Fatalf("missing folder reported as OK: %+v", st)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("a folder the user picked must not be re-created")
	}
	cookie := h.signIn()
	if code := h.upload(cookie, "a.jpg", "data"); code != http.StatusServiceUnavailable {
		t.Fatalf("upload with no folder = %d, want 503", code)
	}

	// An unusable folder is refused and changes nothing.
	if err := h.e.SetOutputDir(filepath.Join(t.TempDir(), "also-missing")); err == nil {
		t.Fatal("SetOutputDir accepted a missing folder")
	}
	// A usable folder recovers without a restart.
	good := t.TempDir()
	if err := h.e.SetOutputDir(good); err != nil {
		t.Fatal(err)
	}
	if st := h.rec.last(t, EventStatus).(Status); !st.OutputOK || st.OutputDir != good {
		t.Fatalf("status after fix = %+v", st)
	}
	saved, _ := h.store.Load()
	if saved.OutputDir != good {
		t.Errorf("settings not saved: %+v", saved)
	}
	if code := h.upload(cookie, "a.jpg", "data"); code != http.StatusNoContent {
		t.Fatalf("upload after fix = %d", code)
	}
	if _, err := os.Stat(filepath.Join(good, "a.jpg")); err != nil {
		t.Fatalf("file not stored in the new folder: %v", err)
	}
}

func TestDeviceAndFileEvents(t *testing.T) {
	out := t.TempDir()
	h := start(t, out)
	cookie := h.signIn()

	dev := h.rec.last(t, EventDeviceConnected).(Device)
	if dev.Name != "iPhone" || dev.Addr != "127.0.0.1" || dev.ID == "" {
		t.Fatalf("device = %+v", dev)
	}
	if code := h.upload(cookie, "IMG_0001.HEIC", "photo bytes"); code != http.StatusNoContent {
		t.Fatalf("upload = %d", code)
	}
	done := h.rec.last(t, EventFileDone).(FileEvent)
	if done.DeviceID != dev.ID || done.Name != "IMG_0001.HEIC" || done.Path != filepath.Join(out, "IMG_0001.HEIC") {
		t.Fatalf("file:done = %+v", done)
	}
	if code := h.upload(cookie, "copy.HEIC", "photo bytes"); code != http.StatusNoContent {
		t.Fatalf("duplicate upload = %d", code)
	}
	if skipped := h.rec.last(t, EventFileSkipped).(FileEvent); skipped.DeviceID != dev.ID {
		t.Fatalf("file:skipped = %+v", skipped)
	}

	// One file (one hash) for this phone: sending the same content again under
	// another name must not turn the stored file into a skipped one.
	devices := h.e.Status().Devices
	if len(devices) != 1 || devices[0].Total != 1 || devices[0].Stored != 1 || devices[0].Skipped != 0 || devices[0].StoredBytes != int64(len("photo bytes")) {
		t.Fatalf("devices = %+v", devices)
	}

	// The phone's own /api/status agrees.
	req, _ := http.NewRequest(http.MethodGet, h.base+"/api/status", nil)
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var phone struct{ Stored, Skipped int }
	if err := json.NewDecoder(resp.Body).Decode(&phone); err != nil || phone.Stored != 1 || phone.Skipped != 1 {
		t.Fatalf("/api/status = %+v, %v", phone, err)
	}
}

func TestSaveSettingsRejectsInvalid(t *testing.T) {
	h := start(t, t.TempDir())
	before, _ := h.store.Load()
	bad := before
	bad.Port = 80
	if err := h.e.SaveSettings(bad); err == nil {
		t.Fatal("port 80 accepted")
	}
	if after, _ := h.store.Load(); after != before {
		t.Fatalf("settings changed on a rejected save: %+v", after)
	}
	if h.e.Settings() != before {
		t.Fatal("in-memory settings changed on a rejected save")
	}
}

func TestSaveSettingsAppliesSimpleFields(t *testing.T) {
	h := start(t, t.TempDir())
	cfg := h.e.Settings()
	cfg.CloseToTray = false
	cfg.Organize = settings.OrganizeFlat
	if err := h.e.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if saved, _ := h.store.Load(); saved != cfg || h.e.Settings() != cfg {
		t.Fatalf("saved %+v, in memory %+v, want %+v", saved, h.e.Settings(), cfg)
	}
}

func TestRefreshQR(t *testing.T) {
	h := start(t, t.TempDir())
	if h.e.Status().Interface.IP == "" {
		t.Skip("no usable network interface on this machine")
	}
	first, err := h.e.QRCode()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first.Image, "data:image/png;base64,") || !strings.Contains(first.URL, "/m/?t=") {
		t.Fatalf("QR = %+v", first)
	}
	h.e.RefreshQR()
	next := h.rec.last(t, EventQR).(QRCode)
	if next.URL == first.URL {
		t.Fatal("RefreshQR kept the same token")
	}
}

func TestHistory(t *testing.T) {
	out := t.TempDir()
	h := start(t, out)
	if list, err := h.e.History(); err != nil || len(list) != 0 {
		t.Fatalf("empty history = %v, %v", list, err)
	}
	cookie := h.signIn()
	h.upload(cookie, "IMG_0001.HEIC", "first")
	h.upload(cookie, "IMG_0002.HEIC", "second")
	list, err := h.e.History()
	if err != nil || len(list) != 2 {
		t.Fatalf("history = %+v, %v", list, err)
	}
	if list[0].Name != "IMG_0002.HEIC" || list[0].Path != filepath.Join(out, "IMG_0002.HEIC") {
		t.Errorf("newest first: %+v", list[0])
	}

	// No usable folder: a clear error instead of an empty list.
	missing := start(t, filepath.Join(t.TempDir(), "gone"))
	if _, err := missing.e.History(); err == nil {
		t.Fatal("History with no output folder should fail")
	}
}

func TestOrganizeModeAppliesToNextFile(t *testing.T) {
	out := t.TempDir()
	h := start(t, out)
	cookie := h.signIn()

	byDate := h.e.Settings()
	byDate.Organize = settings.OrganizeByDate
	if err := h.e.SaveSettings(byDate); err != nil {
		t.Fatal(err)
	}
	// By date: a PDF goes to Files/<today>/.
	if code := h.upload(cookie, "receipt.pdf", "pdf bytes"); code != http.StatusNoContent {
		t.Fatalf("upload = %d", code)
	}
	today := time.Now().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(out, "Files", today, "receipt.pdf")); err != nil {
		t.Fatalf("by-date placement: %v", err)
	}

	// Switch to flat: the next file goes straight into the output folder.
	cfg := h.e.Settings()
	cfg.Organize = settings.OrganizeFlat
	if err := h.e.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if code := h.upload(cookie, "notes.txt", "text bytes"); code != http.StatusNoContent {
		t.Fatalf("upload = %d", code)
	}
	if _, err := os.Stat(filepath.Join(out, "notes.txt")); err != nil {
		t.Fatalf("flat placement: %v", err)
	}
	if done := h.rec.last(t, EventFileDone).(FileEvent); done.Path != filepath.Join(out, "notes.txt") {
		t.Fatalf("file:done path = %s", done.Path)
	}
}
