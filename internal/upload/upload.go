// Package upload receives files from phones over the tus resumable-upload
// protocol. Partial uploads live in {outDir}/.dropanything/tmp so that a
// dropped connection can resume where it stopped. When an upload completes,
// the server recomputes its BLAKE3 hash, rejects it if it differs from the
// hash the phone announced, skips it if the same content is already stored,
// and otherwise moves it (rename, same volume) into the output folder under
// a safe, unique name and records it in the dedup store.
//
// Phase 1 stores files flat in the output folder; the organizer (phase 2)
// plugs into finish().
package upload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	"github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
	xslog "golang.org/x/exp/slog" // tusd still uses the x/exp copy of slog

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/fsutil"
	"github.com/XinBow99/DropAnything/internal/hashutil"
	"github.com/XinBow99/DropAnything/internal/organizer"
)

// BasePath is where the tus endpoint is mounted.
const BasePath = "/files/"

// Metadata keys the phone sends with each upload.
const (
	MetaName         = "name"
	MetaMIME         = "mime"
	MetaLastModified = "lastModified" // milliseconds since the Unix epoch
	MetaHash         = "hash"         // hashutil format, computed on the phone
)

// ResultHeader tells the phone how a completed upload was handled, on the
// response to its final PATCH: ResultStored or ResultDuplicate.
const (
	ResultHeader    = "X-DropAnything-Result"
	ResultStored    = "stored"
	ResultDuplicate = "duplicate"
)

// Outcome says what happened to a completed upload.
type Outcome int

const (
	Stored Outcome = iota
	Duplicate
)

// Result describes a completed upload.
type Result struct {
	Outcome Outcome
	Name    string // name as sent by the phone
	Path    string // where it was stored (empty for a duplicate)
	Size    int64
	MIME    string
	Hash    string
	Device  string
	// SessionID identifies the phone's session (empty outside a session).
	SessionID string
	// UploadID is the tus upload this result finishes.
	UploadID string
}

// Failure describes a completed upload that could not be saved.
type Failure struct {
	Name      string
	Hash      string
	Size      int64
	Reason    string
	Device    string
	SessionID string
	UploadID  string
}

// Progress reports bytes received so far for an upload in flight.
type Progress struct {
	UploadID  string
	SessionID string
	Name      string
	Hash      string
	Size      int64
	Offset    int64
}

// Config configures a Service.
type Config struct {
	// OutDir is the output folder. It must exist and be writable.
	OutDir string
	// Store records stored files and answers dedup queries. Required.
	Store dedup.Store
	// OnDone, if set, is called after each completed upload.
	OnDone func(Result)
	// OnFailed, if set, is called when a completed upload is rejected or
	// cannot be saved.
	OnFailed func(Failure)
	// OnProgress, if set, is called about once a second per upload in flight,
	// and once more when its request ends (possibly after OnDone).
	OnProgress func(Progress)
	// Placer decides where a verified file goes (organizer.Organizer). If
	// nil, files go straight into OutDir.
	Placer Placer
	// Annotate, if set, can fill in optional fields of a record before it is
	// saved. It runs under the commit lock.
	Annotate func(*dedup.Record)
	// Logger receives errors. Defaults to slog.Default().
	Logger *slog.Logger
}

// Placer moves a verified upload into the output folder and returns its final
// path. It runs under the commit lock, one file at a time.
type Placer interface {
	Organize(ctx context.Context, f organizer.IncomingFile) (string, error)
}

// Service owns the tus handler.
type Service struct {
	outDir   string
	tmpDir   string
	store    dedup.Store
	onDone   func(Result)
	onFailed func(Failure)
	placer   Placer
	annotate func(*dedup.Record)
	log      *slog.Logger
	tus      *handler.Handler

	// commitMu makes "is it a duplicate? → move → record" atomic, so two
	// uploads of the same content finishing together store only one copy.
	commitMu sync.Mutex
}

// New prepares the temp folder and the tus handler.
func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, errors.New("upload: Config.Store is required")
	}
	s := &Service{
		outDir:   cfg.OutDir,
		tmpDir:   filepath.Join(cfg.OutDir, ".dropanything", "tmp"),
		store:    cfg.Store,
		onDone:   cfg.OnDone,
		onFailed: cfg.OnFailed,
		placer:   cfg.Placer,
		annotate: cfg.Annotate,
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
		NotifyUploadProgress:      cfg.OnProgress != nil,
	})
	if err != nil {
		return nil, fmt.Errorf("upload: create tus handler: %w", err)
	}
	s.tus = tus
	if cfg.OnProgress != nil {
		// tusd sends on an unbuffered channel from inside each PATCH request:
		// it must be drained for as long as the handler can receive requests.
		go func() {
			for ev := range tus.UploadProgress {
				p := Progress{
					UploadID: ev.Upload.ID,
					Name:     ev.Upload.MetaData[MetaName],
					Hash:     ev.Upload.MetaData[MetaHash],
					Size:     ev.Upload.Size,
					Offset:   ev.Upload.Offset,
				}
				if sess, ok := auth.FromContext(ev.Context); ok {
					p.SessionID = sess.ID
				}
				cfg.OnProgress(p)
			}
		}()
	}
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
	case !hashutil.Valid(info.MetaData[MetaHash]):
		return reject("ERR_HASH_REQUIRED", "metadata 'hash' must be a lowercase hex BLAKE3-256 digest", http.StatusBadRequest)
	}
	// Refuse uploads up front if the output folder went away (e.g. a USB
	// drive was unplugged) rather than failing after gigabytes were sent.
	if err := fsutil.CheckWritableDir(s.outDir); err != nil {
		s.log.Error("output folder unavailable", "err", err)
		return reject("ERR_OUTPUT_UNAVAILABLE", "output folder is not available on the computer", http.StatusServiceUnavailable)
	}
	// Keep only the metadata we understand.
	meta := handler.MetaData{MetaName: info.MetaData[MetaName], MetaHash: info.MetaData[MetaHash]}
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
// response, so its outcome reaches the phone. Every failure path discards
// the upload: a retry then finds no upload (404) and starts over, instead of
// seeing "complete" and stopping.
func (s *Service) finish(hook handler.HookEvent) (handler.HTTPResponse, error) {
	info := hook.Upload
	binPath := info.Storage[filestore.StorageKeyPath]
	infoPath := info.Storage[filestore.StorageKeyInfoPath]
	res := Result{
		Name:     info.MetaData[MetaName],
		Size:     info.Size,
		MIME:     info.MetaData[MetaMIME],
		Hash:     info.MetaData[MetaHash],
		UploadID: info.ID,
	}
	if sess, ok := auth.FromContext(hook.Context); ok {
		res.Device = sess.Device
		res.SessionID = sess.ID
	}
	fail := func(reason string, err handler.Error) (handler.HTTPResponse, error) {
		s.discard(binPath, infoPath)
		if s.onFailed != nil {
			s.onFailed(Failure{Name: res.Name, Hash: res.Hash, Size: res.Size, Reason: reason, Device: res.Device, SessionID: res.SessionID, UploadID: res.UploadID})
		}
		return handler.HTTPResponse{}, err
	}

	// Hash outside the lock: it reads the whole file and can take seconds.
	got, err := hashutil.File(binPath)
	if err != nil {
		s.log.Error("hash upload", "id", info.ID, "err", err)
		return fail("could not read the upload", handler.NewError("ERR_STORE_FAILED", "could not read the uploaded file on the computer", http.StatusInternalServerError))
	}
	if got != res.Hash {
		s.log.Warn("hash mismatch", "id", info.ID, "name", res.Name, "want", res.Hash, "got", got)
		// 422: not retried automatically; the phone shows a retry button.
		return fail("hash mismatch", handler.NewError("ERR_HASH_MISMATCH", "the received file does not match its hash", http.StatusUnprocessableEntity))
	}

	s.commitMu.Lock()
	lastModified, _ := parseMillis(info.MetaData[MetaLastModified])
	res, err = s.commit(hook.Context, res, binPath, lastModified)
	s.commitMu.Unlock()
	if err != nil {
		s.log.Error("store upload", "id", info.ID, "name", res.Name, "err", err)
		return fail("could not save", handler.NewError("ERR_STORE_FAILED", "could not save the file on the computer", http.StatusInternalServerError))
	}

	if res.Outcome == Duplicate {
		s.discard(binPath)
	}
	if err := os.Remove(infoPath); err != nil {
		s.log.Warn("remove upload info", "path", infoPath, "err", err)
	}
	if res.Outcome == Stored {
		if mtime, ok := parseMillis(info.MetaData[MetaLastModified]); ok {
			// Keep the phone's timestamp on the file. Cosmetic, so not fatal.
			if err := os.Chtimes(res.Path, mtime, mtime); err != nil {
				s.log.Warn("set file time", "path", res.Path, "err", err)
			}
		}
	}

	if s.onDone != nil {
		s.onDone(res)
	}
	result := ResultStored
	if res.Outcome == Duplicate {
		result = ResultDuplicate
	}
	return handler.HTTPResponse{Header: handler.HTTPHeader{ResultHeader: result}}, nil
}

// commit decides duplicate-or-store and, if storing, moves the file into
// place and records it. Callers hold commitMu.
func (s *Service) commit(ctx context.Context, res Result, binPath string, lastModified time.Time) (Result, error) {
	dup, err := s.store.Has(res.Hash)
	if err != nil {
		return res, err
	}
	if dup {
		res.Outcome = Duplicate
		return res, nil
	}

	dst, err := s.place(ctx, res, binPath, lastModified)
	if err != nil {
		return res, err
	}
	rec := dedup.Record{Hash: res.Hash, Size: res.Size, Name: res.Name, MIME: res.MIME, Path: dst, StoredAt: time.Now()}
	if s.annotate != nil {
		s.annotate(&rec)
	}
	if err := s.store.Add(rec); err != nil {
		// Without a record the file would be invisible to dedup; undo the move
		// so the phone's retry stores it properly.
		if rerr := os.Rename(dst, binPath); rerr != nil {
			s.log.Error("undo move", "path", dst, "err", rerr)
		}
		return res, err
	}
	res.Outcome = Stored
	res.Path = dst
	return res, nil
}

// Exclusive runs fn while no upload is being placed, so fn can move stored
// files without racing the organizer or the duplicate check.
func (s *Service) Exclusive(fn func() error) error {
	s.commitMu.Lock()
	defer s.commitMu.Unlock()
	return fn()
}

func (s *Service) place(ctx context.Context, res Result, binPath string, lastModified time.Time) (string, error) {
	name := fsutil.SafeName(res.Name)
	if s.placer == nil {
		return fsutil.MoveUnique(binPath, s.outDir, name)
	}
	return s.placer.Organize(ctx, organizer.IncomingFile{
		TmpPath:      binPath,
		Name:         name,
		MIME:         res.MIME,
		Hash:         res.Hash,
		LastModified: lastModified,
		ReceivedAt:   time.Now(),
		OutDir:       s.outDir,
	})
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
