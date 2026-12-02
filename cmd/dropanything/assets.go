package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/XinBow99/DropAnything/internal/core"
	"github.com/XinBow99/DropAnything/internal/smart"
)

// csp keeps the desktop page from talking to anything but this app. MediaPipe,
// which runs the smart-sorting model, would otherwise report usage metrics to
// Google. A worker follows the policy of its own response, so every response
// carries it. 'wasm-unsafe-eval' only allows compiling WebAssembly.
//
// The page is http://wails.localhost on Windows and wails://localhost on macOS
// and Linux, where 'self' may not cover a custom scheme, hence "wails:". That
// scheme only reaches this app.
const csp = "default-src 'self' wails:; script-src 'self' wails: 'wasm-unsafe-eval'; worker-src 'self' wails:; " +
	"connect-src 'self' wails:; style-src 'self' wails: 'unsafe-inline'; img-src 'self' wails: data: blob:; " +
	"object-src 'none'; base-uri 'none'; form-action 'none'"

// chunkSize is how much one request returns of a big file. The WebView bridge
// holds each response in memory, so the 388 MB model is read piece by piece.
const chunkSize = 4 << 20

// smartAssets adds the CSP to every response and serves what the smart-sorting
// worker reads: the model, stored photos, and reference pictures. Only the
// app's own WebView can reach these; the phone server is separate.
func smartAssets(engine func() *core.Engine) application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			h.Set("X-Content-Type-Options", "nosniff")
			// Windows takes these types from the registry, which other programs
			// change; a wrong one stops modules and WebAssembly from loading.
			switch path.Ext(r.URL.Path) {
			case ".js", ".mjs":
				h.Set("Content-Type", "text/javascript; charset=utf-8")
			case ".wasm":
				h.Set("Content-Type", "application/wasm")
			}
			switch r.URL.Path {
			case "/smart/model":
				m := engine().Model()
				if m.Status().State != smart.ModelReady {
					http.Error(w, "model is not downloaded", http.StatusNotFound)
					return
				}
				f, err := os.Open(m.Path())
				if err != nil {
					http.Error(w, "cannot open the model", http.StatusNotFound)
					return
				}
				defer f.Close()
				serveChunk(w, r, f, smart.EmbeddingGemma.Size)
			case "/smart/file":
				f, size, err := engine().OpenStored(r.URL.Query().Get("hash"))
				if err != nil {
					http.Error(w, "cannot open the file", http.StatusNotFound)
					return
				}
				defer f.Close()
				serveChunk(w, r, f, size)
			case "/smart/ref":
				p, ok := engine().Labels().ImagePath(r.URL.Query().Get("id"))
				if !ok {
					http.NotFound(w, r)
					return
				}
				h.Set("Content-Type", "image/jpeg")
				http.ServeFile(w, r, p)
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}

// serveChunk writes up to chunkSize bytes from ?off= on. X-Size is the size of
// the whole file.
func serveChunk(w http.ResponseWriter, r *http.Request, f io.Reader, size int64) {
	ra, ok := f.(io.ReaderAt)
	off, err := strconv.ParseInt(r.URL.Query().Get("off"), 10, 64)
	if !ok || err != nil || off < 0 || off > size {
		http.Error(w, "bad offset", http.StatusBadRequest)
		return
	}
	buf := make([]byte, min(chunkSize, size-off))
	if n, err := ra.ReadAt(buf, off); n < len(buf) && !errors.Is(err, io.EOF) {
		http.Error(w, "cannot read the file", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Size", strconv.FormatInt(size, 10))
	w.Write(buf)
}
