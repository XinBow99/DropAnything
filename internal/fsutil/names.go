package fsutil

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// maxNameBytes keeps names well under the 255-byte limit of common file
// systems, leaving room for a "_123" collision suffix.
const maxNameBytes = 200

// fallbackName is used when nothing usable is left of a client's file name.
const fallbackName = "file"

// SafeName turns a file name supplied by a phone into one that is safe to
// create inside the output folder on Windows, macOS and Linux:
//   - any directory part is dropped, so "../../x" cannot escape the folder;
//   - control characters and characters Windows forbids become "_";
//   - trailing dots and spaces (silently stripped by Windows) are removed;
//   - Windows device names (CON, NUL, COM1, ...) get a "_" prefix;
//   - overly long names are shortened, keeping the extension.
func SafeName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.ToValidUTF8(name, "_")

	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"|?*`, r) {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	name = strings.TrimLeft(strings.TrimRight(b.String(), " ."), " ")
	if name == "" {
		return fallbackName
	}
	if isWindowsDeviceName(name) {
		name = "_" + name
	}
	return truncateName(name, maxNameBytes)
}

func isWindowsDeviceName(name string) bool {
	stem := strings.ToUpper(name)
	if i := strings.IndexByte(stem, '.'); i >= 0 {
		stem = stem[:i]
	}
	stem = strings.TrimRight(stem, " ")
	switch stem {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) {
		return stem[3] >= '0' && stem[3] <= '9'
	}
	return false
}

// truncateName shortens name to at most max bytes without splitting a UTF-8
// character, keeping a reasonably short extension intact.
func truncateName(name string, max int) string {
	if len(name) <= max {
		return name
	}
	base, ext := splitExt(name)
	if len(ext) > 20 {
		base, ext = name, ""
	}
	limit := max - len(ext)
	for limit > 0 && !utf8.RuneStart(base[limit]) {
		limit--
	}
	return base[:limit] + ext
}

// splitExt splits "IMG_0001.HEIC" into "IMG_0001" and ".HEIC". A leading dot
// (".profile") is part of the base, not an extension.
func splitExt(name string) (base, ext string) {
	ext = filepath.Ext(name)
	if ext == name {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

// maxCollisions bounds the "_1", "_2", ... search.
const maxCollisions = 10000

// MoveUnique moves src into dir under name, or name_1, name_2, ... if that
// name is taken. The destination is first reserved with an exclusive create,
// so two uploads finishing at once can never overwrite each other, then src
// is renamed over the reservation. src and dir must be on the same volume.
// It returns the final path.
func MoveUnique(src, dir, name string) (string, error) {
	base, ext := splitExt(name)
	for i := 0; i < maxCollisions; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s_%d%s", base, i, ext)
		}
		dst := filepath.Join(dir, candidate)

		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("reserve %q: %w", dst, err)
		}
		if err := f.Close(); err != nil {
			os.Remove(dst)
			return "", fmt.Errorf("reserve %q: %w", dst, err)
		}
		if err := os.Rename(src, dst); err != nil {
			os.Remove(dst)
			return "", fmt.Errorf("move into %q: %w", dst, err)
		}
		return dst, nil
	}
	return "", fmt.Errorf("move %q: more than %d files named like %q", src, maxCollisions, name)
}
