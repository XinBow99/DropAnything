// Package organizer decides where a received file goes inside the output
// folder. Handlers are tried in order and the first whose Match accepts the
// file's MIME type places it:
//
//	livephoto  a .MOV with the same name as a stored photo → next to the photo
//	photo      image/*  → Photos/YYYY/MM/   (by capture date)
//	video      video/*  → Videos/YYYY/MM/   (by capture date)
//	generic    anything → Files/YYYY-MM-DD/ (by date received)
//
// In smart mode, name and type rules also pick a category folder (smart.go);
// photos the rules cannot sort start in Photos/YYYY/MM and Recategorize moves
// them once the model has looked at them.
//
// In flat mode everything goes straight into the output folder. Adding a file
// type means adding a Handler; nothing else changes.
package organizer

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/XinBow99/DropAnything/internal/fsutil"
)

// Modes, matching settings.OrganizeByDate / OrganizeFlat / OrganizeSmart.
const (
	ModeByDate = "date"
	ModeFlat   = "flat"
	// ModeSmart sorts by category first (smart.go), then like ModeByDate.
	ModeSmart = "smart"
)

// IncomingFile is a fully received, verified upload waiting to be placed.
type IncomingFile struct {
	TmpPath      string    // where it is now (same volume as OutDir)
	Name         string    // safe file name (fsutil.SafeName)
	MIME         string    // as sent by the phone; may be empty
	Hash         string    // content hash
	LastModified time.Time // from the phone; zero if unknown
	ReceivedAt   time.Time
	OutDir       string
}

// Handler places one kind of file. Organize moves f.TmpPath into the output
// folder and returns the final path.
type Handler interface {
	Match(mime string) bool
	Organize(ctx context.Context, f IncomingFile) (dest string, err error)
}

// Relocator updates the index when an already stored file is moved (a Live
// Photo video joining its photo). dedup.JSONL satisfies it.
type Relocator interface {
	Relocate(oldPath, newPath string) error
}

// Organizer picks a Handler per file. Mode is read on every file, so a
// settings change applies to the next file without rebuilding anything.
type Organizer struct {
	mode   func() string
	byDate []Handler
	flat   Handler
}

// New returns an Organizer. mode returns ModeByDate or ModeFlat; index may be
// nil (Live Photo videos then stay where they are when their photo arrives).
func New(mode func() string, index Relocator) *Organizer {
	video := videoHandler{}
	return &Organizer{
		mode: mode,
		byDate: []Handler{
			livePhotoHandler{video: video},
			photoHandler{index: index},
			video,
			genericHandler{},
		},
		flat: flatHandler{},
	}
}

// Organize places f and returns its final path.
func (o *Organizer) Organize(ctx context.Context, f IncomingFile) (string, error) {
	switch o.mode() {
	case ModeSmart:
		if dir, ok := ruleDir(f); ok {
			return moveInto(f, dir)
		}
	case ModeByDate:
	default:
		return o.flat.Organize(ctx, f)
	}
	m := MIMEOf(f.Name, f.MIME)
	for _, h := range o.byDate {
		if h.Match(m) {
			return h.Organize(ctx, f)
		}
	}
	return o.flat.Organize(ctx, f)
}

// MIMEOf returns the phone's MIME type, or one guessed from the extension
// when the phone sent none or a generic one (iOS often does for HEIC/MOV).
func MIMEOf(name, sent string) string {
	if sent != "" && sent != "application/octet-stream" {
		return sent
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".heic":
		return "image/heic"
	case ".heif":
		return "image/heif"
	case ".dng":
		return "image/x-adobe-dng"
	case ".mov":
		return "video/quicktime"
	}
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); t != "" {
		return t
	}
	return "application/octet-stream"
}

// ---- handlers -----------------------------------------------------------------

type flatHandler struct{}

func (flatHandler) Match(string) bool { return true }

func (flatHandler) Organize(_ context.Context, f IncomingFile) (string, error) {
	return fsutil.MoveUnique(f.TmpPath, f.OutDir, f.Name)
}

type genericHandler struct{}

func (genericHandler) Match(string) bool { return true }

func (genericHandler) Organize(_ context.Context, f IncomingFile) (string, error) {
	dir := filepath.Join(f.OutDir, "Files", f.ReceivedAt.Local().Format("2006-01-02"))
	return moveInto(f, dir)
}

type photoHandler struct{ index Relocator }

func (photoHandler) Match(m string) bool { return strings.HasPrefix(m, "image/") }

func (h photoHandler) Organize(_ context.Context, f IncomingFile) (string, error) {
	dir := monthDir(f, "Photos")
	dest, err := moveInto(f, dir)
	if err != nil {
		return "", err
	}
	// The Live Photo video may have arrived first and gone to Videos/.
	if h.index != nil {
		h.adoptVideo(f, dest)
	}
	return dest, nil
}

// adoptVideo moves a same-named .MOV from the matching Videos/ folder next to
// the photo at dest. Failures only leave the pair apart, so they are ignored.
func (h photoHandler) adoptVideo(f IncomingFile, dest string) {
	base := strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
	videoDir := filepath.Join(f.OutDir, "Videos", filepath.Base(filepath.Dir(filepath.Dir(dest))), filepath.Base(filepath.Dir(dest)))
	for _, ext := range []string{".MOV", ".mov"} {
		old := filepath.Join(videoDir, base+ext)
		if _, err := os.Stat(old); err != nil {
			continue
		}
		moved, err := fsutil.MoveUnique(old, filepath.Dir(dest), base+ext)
		if err != nil {
			return
		}
		if err := h.index.Relocate(old, moved); err != nil {
			// Put it back rather than leave the index pointing nowhere.
			os.Rename(moved, old)
		}
		return
	}
}

type videoHandler struct{}

func (videoHandler) Match(m string) bool { return strings.HasPrefix(m, "video/") }

func (videoHandler) Organize(_ context.Context, f IncomingFile) (string, error) {
	return moveInto(f, monthDir(f, "Videos"))
}

// livePhotoHandler sends a QuickTime video whose photo is already stored to
// that photo's folder; any other video is placed by the video handler.
type livePhotoHandler struct{ video videoHandler }

func (livePhotoHandler) Match(m string) bool { return m == "video/quicktime" }

var photoExts = []string{".HEIC", ".heic", ".JPG", ".jpg", ".JPEG", ".jpeg", ".HEIF", ".heif"}

func (h livePhotoHandler) Organize(ctx context.Context, f IncomingFile) (string, error) {
	base := strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
	// The photo and its video share a capture moment, so look in the month
	// folder this video would date to, and the one its phone timestamp gives.
	dirs := []string{monthDir(f, "Photos")}
	if !f.LastModified.IsZero() {
		dirs = append(dirs, filepath.Join(f.OutDir, "Photos", f.LastModified.Local().Format("2006"), f.LastModified.Local().Format("01")))
	}
	// The photo may already have moved to a category folder.
	dirs = append(dirs, categoryDirs(f.OutDir, dirs)...)
	for _, dir := range dirs {
		for _, ext := range photoExts {
			if _, err := os.Stat(filepath.Join(dir, base+ext)); err == nil {
				return moveInto(f, dir)
			}
		}
	}
	return h.video.Organize(ctx, f)
}

// ---- helpers ------------------------------------------------------------------

// when returns the best date for f: capture time from the file, else the
// phone's timestamp, else when it was received.
func when(f IncomingFile) time.Time {
	if t, ok := CaptureTime(f.TmpPath, f.Name); ok {
		return t
	}
	if !f.LastModified.IsZero() && plausible(f.LastModified) {
		return f.LastModified.Local()
	}
	return f.ReceivedAt.Local()
}

func monthDir(f IncomingFile, kind string) string {
	t := when(f)
	return filepath.Join(f.OutDir, kind, t.Format("2006"), t.Format("01"))
}

func moveInto(f IncomingFile, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create %q: %w", dir, err)
	}
	return fsutil.MoveUnique(f.TmpPath, dir, f.Name)
}
