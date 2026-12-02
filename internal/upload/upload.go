// Package upload receives files from phones over the tus resumable-upload
// protocol. Partial uploads live in {outDir}/.dropanything/tmp so that a
// dropped connection can resume where it stopped; a finished upload is moved
// (renamed, same volume) into the output folder under a safe, unique name.
//
// Phase 1 stores files flat in the output folder. Hash verification and
// dedup (step 4) and the organizer (phase 2) plug into finish().
package upload

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	"github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
	xslog "golang.org/x/exp/slog" // tusd still uses the x/exp copy of slog

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/fsutil"
)

// BasePath is where the tus endpoint is mounted.
const BasePath = "/files/"

// Metadata keys the phone sends with each upload.
const (
	MetaName         = "name"
	MetaMIME         = "mime"
	MetaLastModified = "lastModified" // milliseconds since the Unix epoch
)

// Stored describes a file that was received and moved into place.
type Stored struct {
	Name   string // name as sent by the phone
	Path   string // absolute path on disk
	Size   int64
	MIME   string
	Device string
}

// Config configures a Service.
type Config struct {
	// OutDir is the output folder. It must exist and be writable.
	OutDir string
	// OnStored, if set, is called after each file is moved into place.
	OnStored func(Stored)
	// Logger receives errors. Defaults to slog.Default().
	Logger *slog.Logger
}

// Service owns the tus handler.
type Service struct {
	outDir   string
	tmpDir   string
	onStored func(Stored)
	log      *slog.Logger
	tus      *handler.Handler
}

// New prepares the temp folder and the tus handler.
func New(cfg Config) (*Service, error) {
	s := &Service{
		outDir:   cfg.OutDir,
		tmpDir:   filepath.Join(cfg.OutDir, ".dropanything", "tmp"),
		onStored: cfg.OnStored,
		log:      cfg.Logger,
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if err := os.MkdirAll(s.tmpDir, 0o755); err != nil {
		return nil, fmt.Errorf("upload: create temp folder: %w", err)
	}

	composer := handler.NewStoreComposer()
	filestore.New(s.tmpDir).UseIn(composer)
	memorylocker.New().UseIn(composer)

	tus, err := handler.NewHandler(handler.Config{
		BasePath:      BasePath,
		StoreComposer: composer,
		// Uploaded files are the user's private data: never serve them back.
		DisableDownload: true,
		// Same-origin only; the page and the endpoint share a host.
		Cors: &handler.CorsConfig{Disable: true},
		// tusd logs every request; silence it, the hooks log what matters.
		Logger:                    xslog.New(xslog.NewTextHandler(io.Discard, nil)),
		PreUploadCreateCallback:   s.validate,
		PreFinishResponseCallback: s.finish,
	})
	if err != nil {
		return nil, fmt.Errorf("upload: create tus handler: %w", err)
	}
	s.tus = tus
	return s, nil
}

// Handler serves the tus protocol. Mount it at BasePath (it strips the prefix
// itself) behind the session check.
func (s *Service) Handler() http.Handler {
	return http.StripPrefix(BasePath, s.tus)
}

// validate runs before an upload is created.
func (s *Service) validate(hook handler.HookEvent) (handler.HTTPResponse, handler.FileInfoChanges, error) {
	info := hook.Upload
	switch {
	case info.SizeIsDeferred:
		return reject("ERR_SIZE_REQUIRED", "Upload-Length is required", http.StatusBadRequest)
	case info.IsPartial || info.IsFinal:
		return reject("ERR_CONCAT_UNSUPPORTED", "concatenation is not supported", http.StatusBadRequest)
	case info.MetaData[MetaName] == "":
		return reject("ERR_NAME_REQUIRED", "metadata 'name' is required", http.StatusBadRequest)
	}
	// Refuse uploads up front if the output folder went away (e.g. a USB
	// drive was unplugged) rather than failing after gigabytes were sent.
	if err := fsutil.CheckWritableDir(s.outDir); err != nil {
		s.log.Error("output folder unavailable", "err", err)
		return reject("ERR_OUTPUT_UNAVAILABLE", "output folder is not available on the computer", http.StatusServiceUnavailable)
	}
	// Keep only the metadata we understand.
	meta := handler.MetaData{MetaName: info.MetaData[MetaName]}
	for _, k := range []string{MetaMIME, MetaLastModified} {
		if v, ok := info.MetaData[k]; ok {
			meta[k] = v
		}
	}
	return handler.HTTPResponse{}, handler.FileInfoChanges{MetaData: meta}, nil
}

func reject(code, msg string, status int) (handler.HTTPResponse, handler.FileInfoChanges, error) {
	return handler.HTTPResponse{}, handler.FileInfoChanges{}, handler.NewError(code, msg, status)
}

// finish runs after the last byte arrived and before the client gets its
// response, so a failure here is reported to the phone.
func (s *Service) finish(hook handler.HookEvent) (handler.HTTPResponse, error) {
	info := hook.Upload
	binPath := info.Storage[filestore.StorageKeyPath]
	infoPath := info.Storage[filestore.StorageKeyInfoPath]
	name := info.MetaData[MetaName]

	dst, err := fsutil.MoveUnique(binPath, s.outDir, fsutil.SafeName(name))
	if err != nil {
		s.log.Error("store upload", "id", info.ID, "name", name, "err", err)
		// Drop the upload entirely. The client's retry then finds no upload
		// (404) and starts over, instead of seeing "complete" and stopping.
		s.discard(binPath, infoPath)
		return handler.HTTPResponse{}, handler.NewError("ERR_STORE_FAILED", "could not save the file on the computer", http.StatusInternalServerError)
	}
	if err := os.Remove(infoPath); err != nil {
		s.log.Warn("remove upload info", "path", infoPath, "err", err)
	}
	if mtime, ok := parseMillis(info.MetaData[MetaLastModified]); ok {
		// Keep the phone's timestamp on the file. Cosmetic, so not fatal.
		if err := os.Chtimes(dst, mtime, mtime); err != nil {
			s.log.Warn("set file time", "path", dst, "err", err)
		}
	}

	if s.onStored != nil {
		sess, _ := auth.FromContext(hook.Context)
		s.onStored(Stored{
			Name:   name,
			Path:   dst,
			Size:   info.Size,
			MIME:   info.MetaData[MetaMIME],
			Device: sess.Device,
		})
	}
	return handler.HTTPResponse{}, nil
}

func (s *Service) discard(paths ...string) {
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.log.Warn("discard upload", "path", p, "err", err)
		}
	}
}

func parseMillis(v string) (time.Time, bool) {
	ms, err := strconv.ParseInt(v, 10, 64)
	if err != nil || ms <= 0 {
		return time.Time{}, false
	}
	return time.UnixMilli(ms), true
}
