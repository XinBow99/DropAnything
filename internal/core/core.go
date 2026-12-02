// Package core runs DropAnything for the desktop app. An Engine owns the
// settings, the upload pipeline (dedup index + tus) and the HTTP server the
// phones talk to; it applies setting changes while running (output folder,
// network interface, port) and reports what happens through an Emit callback,
// which the desktop app forwards to its UI as events.
//
// The output folder can disappear (a USB drive unplugged) or be changed at any
// time. Requests go through small proxies, so swapping the folder never needs
// a server restart, and while no usable folder is set uploads are refused.
package core

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/fsutil"
	"github.com/XinBow99/DropAnything/internal/netif"
	"github.com/XinBow99/DropAnything/internal/progress"
	"github.com/XinBow99/DropAnything/internal/server"
	"github.com/XinBow99/DropAnything/internal/settings"
	"github.com/XinBow99/DropAnything/internal/upload"
)

// Event names passed to Emit, with the type of their data.
const (
	EventStatus          = "status:changed"   // Status
	EventQR              = "qr:changed"       // QRCode
	EventDeviceConnected = "device:connected" // Device
	EventFileDone        = "file:done"        // FileEvent
	EventFileSkipped     = "file:skipped"     // FileEvent
	EventFileFailed      = "file:failed"      // FileEvent
)

// Emit delivers an event to the UI. It must not block for long.
type Emit func(name string, data any)

// Options tweak an Engine; the zero value is what the app uses.
type Options struct {
	// ListenAddr overrides "0.0.0.0:<port>" (tests use "127.0.0.1:0").
	ListenAddr string
	// Mobile is the phone web app to serve. Required.
	Mobile fs.FS
	// Logger defaults to slog.Default().
	Logger *slog.Logger
}

// Interface is a network interface the QR code can point at.
type Interface struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	IP          string `json:"ip"`
	Kind        string `json:"kind"` // wifi, hotspot, usb, ethernet, other, virtual
}

// Device is a phone that signed in during this run.
type Device struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Addr        string    `json:"addr"`
	ConnectedAt time.Time `json:"connectedAt"`
	Stored      int       `json:"stored"`
	Skipped     int       `json:"skipped"`
	Failed      int       `json:"failed"`
	StoredBytes int64     `json:"storedBytes"`
}

// Status is the snapshot the main screen shows.
type Status struct {
	Running       bool      `json:"running"`
	ServerError   string    `json:"serverError"`
	Port          int       `json:"port"`
	URL           string    `json:"url"` // what a person types, without the token
	Interface     Interface `json:"interface"`
	AutoInterface bool      `json:"autoInterface"`
	OutputDir     string    `json:"outputDir"`
	OutputOK      bool      `json:"outputOk"`
	OutputError   string    `json:"outputError"`
	FreeBytes     uint64    `json:"freeBytes"`
	Devices       []Device  `json:"devices"`
}

// QRCode is what the phone scans.
type QRCode struct {
	URL       string    `json:"url"`   // full URL including the one-time token
	Image     string    `json:"image"` // PNG data URL
	ExpiresAt time.Time `json:"expiresAt"`
}

// FileEvent describes one completed (or failed) upload.
type FileEvent struct {
	DeviceID string `json:"deviceId"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Path     string `json:"path,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// output is one usable output folder with its index and upload service.
type output struct {
	dir     string
	index   *dedup.JSONL
	uploads *upload.Service
}

// Engine is safe for concurrent use.
type Engine struct {
	store *settings.Store
	emit  Emit
	opts  Options
	log   *slog.Logger

	auth    *auth.Manager
	tracker progress.Tracker
	handler http.Handler
	out     atomic.Pointer[output]

	mu       sync.Mutex
	cfg      settings.Settings
	outErr   string
	srv      *http.Server
	port     int
	srvErr   string
	chosen   netif.Interface
	auto     bool
	devices  map[string]*Device
	cancel   context.CancelFunc
	shutdown bool

	// saveMu serialises SaveSettings so two changes cannot interleave.
	saveMu sync.Mutex
}

// New prepares an Engine; call Start to begin serving.
func New(store *settings.Store, emit Emit, opts Options) *Engine {
	if emit == nil {
		emit = func(string, any) {}
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	e := &Engine{store: store, emit: emit, opts: opts, log: opts.Logger, devices: map[string]*Device{}}
	e.auth = auth.New(auth.Options{OnRotate: func(string, time.Time) { e.emitQR() }})
	e.handler = server.New(server.Config{
		Mobile:    opts.Mobile,
		Auth:      e.auth,
		OnConnect: e.deviceConnected,
		Files:     http.HandlerFunc(e.serveFiles),
		Index:     indexProxy{e},
		Progress:  &e.tracker,
	})
	return e
}

// Start loads the settings, opens the output folder and starts the server.
// Problems (folder missing, port busy) are reported in Status rather than
// returned, so the UI can show them and let the user fix them.
func (e *Engine) Start(ctx context.Context) error {
	cfg, err := e.store.Load()
	if err != nil {
		e.log.Warn("settings damaged, using defaults", "err", err)
	}
	ctx, cancel := context.WithCancel(ctx)

	e.mu.Lock()
	e.cfg = cfg
	e.cancel = cancel
	e.mu.Unlock()

	// The default folder is created on first start; one the user picked is
	// never re-created behind their back (it may be an unplugged drive).
	if cfg.OutputDir == settings.DefaultOutputDir() {
		if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
			e.log.Warn("create default output folder", "err", err)
		}
	}
	e.openOutput(cfg.OutputDir)
	e.chooseInterface(cfg.Interface)
	e.listen(cfg.Port)
	go e.auth.Run(ctx)
	e.emitStatus()
	return nil
}

// Stop shuts the server down and closes the index.
func (e *Engine) Stop() {
	e.mu.Lock()
	e.shutdown = true
	srv := e.srv
	cancel := e.cancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if srv != nil {
		ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		if err := srv.Shutdown(ctx); err != nil {
			e.log.Warn("server shutdown", "err", err)
		}
	}
	if old := e.out.Swap(nil); old != nil {
		old.index.Close()
	}
}

// ---- queries ------------------------------------------------------------------

// Status returns the current snapshot.
func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := Status{
		Running:       e.srv != nil,
		ServerError:   e.srvErr,
		Port:          e.port,
		Interface:     toInterface(e.chosen),
		AutoInterface: e.auto,
		OutputDir:     e.cfg.OutputDir,
		OutputError:   e.outErr,
		Devices:       e.deviceListLocked(),
	}
	if st.Interface.IP != "" && st.Port != 0 {
		st.URL = "http://" + net.JoinHostPort(st.Interface.IP, strconv.Itoa(st.Port))
	}
	if o := e.out.Load(); o != nil {
		st.OutputOK = true
		if free, err := fsutil.FreeSpace(o.dir); err == nil {
			st.FreeBytes = free
		}
	}
	return st
}

// QRCode returns the current code, as a PNG data URL.
func (e *Engine) QRCode() (QRCode, error) {
	tok, exp := e.auth.Token()
	e.mu.Lock()
	ip, port := e.chosen.IP, e.port
	e.mu.Unlock()
	if !ip.IsValid() || port == 0 {
		return QRCode{ExpiresAt: exp}, errors.New("沒有可用的網路或伺服器沒有啟動")
	}
	url := "http://" + net.JoinHostPort(ip.String(), strconv.Itoa(port)) + "/m/?t=" + tok
	png, err := qrcode.Encode(url, qrcode.Medium, 512)
	if err != nil {
		return QRCode{}, fmt.Errorf("make QR code: %w", err)
	}
	return QRCode{URL: url, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), ExpiresAt: exp}, nil
}

// RefreshQR replaces the one-time token now.
func (e *Engine) RefreshQR() { e.auth.Rotate() }

// Interfaces lists the usable network interfaces, best first.
func (e *Engine) Interfaces() []Interface {
	list, err := netif.List()
	if err != nil {
		e.log.Warn("list interfaces", "err", err)
	}
	out := make([]Interface, 0, len(list))
	for _, i := range list {
		out = append(out, toInterface(i))
	}
	return out
}

// Settings returns the current settings.
func (e *Engine) Settings() settings.Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg
}

// ---- changes ------------------------------------------------------------------

// SetInterface picks the interface for the QR code by name ("" = automatic).
func (e *Engine) SetInterface(name string) error {
	cfg := e.Settings()
	cfg.Interface = name
	return e.SaveSettings(cfg)
}

// SetOutputDir switches the output folder. Files already received stay where
// they are; only new files go to dir.
func (e *Engine) SetOutputDir(dir string) error {
	cfg := e.Settings()
	cfg.OutputDir = dir
	return e.SaveSettings(cfg)
}

// SaveSettings validates, applies and saves new settings. Nothing changes if
// they are invalid or the new output folder or port cannot be used.
func (e *Engine) SaveSettings(next settings.Settings) error {
	if err := next.Validate(); err != nil {
		return err
	}
	e.saveMu.Lock()
	defer e.saveMu.Unlock()
	prev := e.Settings()

	if next.OutputDir != prev.OutputDir || e.out.Load() == nil {
		if err := fsutil.CheckWritableDir(next.OutputDir); err != nil {
			return fmt.Errorf("無法使用這個資料夾：%w", err)
		}
	}
	if next.Port != prev.Port {
		if err := e.listen(next.Port); err != nil {
			return err
		}
	}
	if err := e.store.Save(next); err != nil {
		return err
	}

	e.mu.Lock()
	e.cfg = next
	e.mu.Unlock()

	if next.OutputDir != prev.OutputDir || e.out.Load() == nil {
		e.openOutput(next.OutputDir)
	}
	if next.Interface != prev.Interface {
		e.chooseInterface(next.Interface)
	}
	e.emitStatus()
	if next.Interface != prev.Interface || next.Port != prev.Port {
		e.emitQR()
	}
	return nil
}

// ---- internals ----------------------------------------------------------------

// openOutput opens dir's index and upload service and swaps them in. On
// failure uploads are refused until a usable folder is set.
func (e *Engine) openOutput(dir string) {
	o, err := e.newOutput(dir)
	e.mu.Lock()
	if err != nil {
		e.outErr = err.Error()
	} else {
		e.outErr = ""
	}
	e.mu.Unlock()
	if err != nil {
		e.log.Warn("output folder unavailable", "dir", dir, "err", err)
	}
	if old := e.out.Swap(o); old != nil {
		// In-flight uploads to the old folder fail and the phone re-sends them
		// into the new one.
		old.index.Close()
	}
}

func (e *Engine) newOutput(dir string) (*output, error) {
	if err := fsutil.CheckWritableDir(dir); err != nil {
		return nil, err
	}
	index, err := dedup.OpenJSONL(filepath.Join(dir, ".dropanything", "index.jsonl"))
	if err != nil {
		return nil, err
	}
	svc, err := upload.New(upload.Config{OutDir: dir, Store: index, OnDone: e.uploadDone, OnFailed: e.uploadFailed, Logger: e.log})
	if err != nil {
		index.Close()
		return nil, err
	}
	return &output{dir: dir, index: index, uploads: svc}, nil
}

// serveFiles routes tus requests to the current output folder.
func (e *Engine) serveFiles(w http.ResponseWriter, r *http.Request) {
	o := e.out.Load()
	if o == nil {
		w.Header().Set("Tus-Resumable", "1.0.0")
		http.Error(w, "ERR_OUTPUT_UNAVAILABLE: output folder is not available on the computer", http.StatusServiceUnavailable)
		return
	}
	o.uploads.Handler().ServeHTTP(w, r)
}

// indexProxy answers /api/check from the current output folder's index.
type indexProxy struct{ e *Engine }

func (p indexProxy) Has(hash string) (bool, error) {
	o := p.e.out.Load()
	if o == nil {
		return false, errors.New("output folder is not available")
	}
	return o.index.Has(hash)
}

// chooseInterface picks the interface for the QR code; an unknown or vanished
// name falls back to automatic.
func (e *Engine) chooseInterface(name string) {
	list, err := netif.List()
	if err != nil {
		e.log.Warn("list interfaces", "err", err)
	}
	chosen, err := netif.Pick(list, name)
	auto := name == ""
	if err != nil && name != "" {
		chosen, err = netif.Pick(list, "")
		auto = true
	}
	if err != nil {
		e.log.Warn("no usable network interface", "err", err)
	}
	e.mu.Lock()
	e.chosen = chosen
	e.auto = auto
	e.mu.Unlock()
}

// listen (re)starts the server on port. The old server keeps running until
// the new port is actually listening.
func (e *Engine) listen(port int) error {
	addr := e.opts.ListenAddr
	if addr == "" {
		addr = net.JoinHostPort("0.0.0.0", strconv.Itoa(port))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		msg := fmt.Sprintf("連接埠 %d 已被其他程式使用", port)
		e.mu.Lock()
		if e.srv == nil {
			e.srvErr = msg
		}
		e.mu.Unlock()
		e.log.Warn("listen", "addr", addr, "err", err)
		return errors.New(msg)
	}
	srv := &http.Server{
		Handler:           e.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	e.mu.Lock()
	old := e.srv
	e.srv = srv
	e.port = ln.Addr().(*net.TCPAddr).Port
	e.srvErr = ""
	e.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			e.log.Error("server stopped", "err", err)
			e.mu.Lock()
			if e.srv == srv && !e.shutdown {
				e.srv = nil
				e.srvErr = "伺服器意外停止：" + err.Error()
			}
			e.mu.Unlock()
			e.emitStatus()
		}
	}()
	if old != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			old.Shutdown(ctx)
		}()
	}
	return nil
}

func (e *Engine) deviceConnected(s auth.Session) {
	d := &Device{ID: s.ID[:12], Name: s.Device, Addr: s.Addr, ConnectedAt: s.CreatedAt}
	e.mu.Lock()
	e.devices[s.ID] = d
	snapshot := *d
	e.mu.Unlock()
	e.emit(EventDeviceConnected, snapshot)
	e.emitStatus()
}

func (e *Engine) uploadDone(r upload.Result) {
	e.mu.Lock()
	d := e.devices[r.SessionID]
	if d != nil {
		if r.Outcome == upload.Duplicate {
			d.Skipped++
		} else {
			d.Stored++
			d.StoredBytes += r.Size
		}
	}
	e.mu.Unlock()

	ev := FileEvent{Name: r.Name, Size: r.Size, Path: r.Path}
	if d != nil {
		ev.DeviceID = d.ID
	}
	if r.Outcome == upload.Duplicate {
		e.tracker.Skipped(r.SessionID, 1)
		e.emit(EventFileSkipped, ev)
	} else {
		e.tracker.Stored(r.SessionID, r.Size)
		e.emit(EventFileDone, ev)
	}
	e.emitStatus()
}

func (e *Engine) uploadFailed(f upload.Failure) {
	e.mu.Lock()
	d := e.devices[f.SessionID]
	if d != nil {
		d.Failed++
	}
	e.mu.Unlock()
	e.tracker.Failed(f.SessionID)
	ev := FileEvent{Name: f.Name, Reason: f.Reason}
	if d != nil {
		ev.DeviceID = d.ID
	}
	e.emit(EventFileFailed, ev)
	e.emitStatus()
}

func (e *Engine) deviceListLocked() []Device {
	list := make([]Device, 0, len(e.devices))
	for _, d := range e.devices {
		list = append(list, *d)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ConnectedAt.Before(list[j].ConnectedAt) })
	return list
}

func (e *Engine) emitStatus() { e.emit(EventStatus, e.Status()) }

func (e *Engine) emitQR() {
	qr, err := e.QRCode()
	if err != nil {
		e.log.Warn("qr code", "err", err)
	}
	e.emit(EventQR, qr)
}

func toInterface(i netif.Interface) Interface {
	out := Interface{Name: i.Name, Description: i.Description, Kind: string(i.Kind)}
	if i.IP.IsValid() {
		out.IP = i.IP.String()
	}
	return out
}
