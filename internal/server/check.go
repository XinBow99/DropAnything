package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/hashutil"
)

// HashIndex answers whether content with a given hash is already stored.
// dedup.Store satisfies it.
type HashIndex interface {
	Has(hash string) (bool, error)
}

// maxCheckFiles caps one /api/check request; the phone sends batches.
const maxCheckFiles = 1000

type checkFile struct {
	Hash         string `json:"hash"`
	Size         int64  `json:"size"`
	Name         string `json:"name"`
	MIME         string `json:"mime"`
	LastModified int64  `json:"lastModified"`
}

// CheckedFile is one file a phone asked about in /api/check.
type CheckedFile struct {
	Hash   string
	Name   string
	Size   int64
	MIME   string
	Needed bool // false: the computer already has it, the phone skips it
}

type checkResponse struct {
	// Needed lists the hashes the phone should upload; the rest are skipped.
	Needed []string `json:"needed"`
}

// handleCheck takes the phone's list of hashed files and returns the ones
// the computer does not have yet.
func (s *server) handleCheck(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}
	var files []checkFile
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&files); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(files) > maxCheckFiles {
		writeError(w, http.StatusRequestEntityTooLarge, "too many files in one request")
		return
	}

	needed := make([]string, 0, len(files))
	checked := make([]CheckedFile, 0, len(files))
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		if !hashutil.Valid(f.Hash) {
			writeError(w, http.StatusBadRequest, "invalid hash")
			return
		}
		if seen[f.Hash] {
			continue
		}
		seen[f.Hash] = true
		have, err := s.index.Has(f.Hash)
		if err != nil {
			slog.Error("dedup check", "hash", f.Hash, "err", err)
			writeError(w, http.StatusInternalServerError, "could not check files")
			return
		}
		if !have {
			needed = append(needed, f.Hash)
		}
		checked = append(checked, CheckedFile{Hash: f.Hash, Name: f.Name, Size: f.Size, MIME: f.MIME, Needed: !have})
	}
	if sess, ok := auth.FromContext(r.Context()); ok {
		s.progress.Skipped(sess.ID, len(seen)-len(needed))
		if s.onCheck != nil {
			s.onCheck(sess, checked)
		}
	}
	writeJSON(w, http.StatusOK, checkResponse{Needed: needed})
}
