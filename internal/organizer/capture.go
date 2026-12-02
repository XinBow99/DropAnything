package organizer

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

// CaptureTime reads when a photo or video was taken from the file at path:
// EXIF DateTimeOriginal for JPEG/TIFF/DNG and HEIC/HEIF/AVIF (EXIF item in the
// ISOBMFF container), and the movie header (mvhd) creation time for
// MOV/MP4. name picks the parser by its extension (an upload's temp file has
// none). ok is false when the file carries no usable date.
func CaptureTime(path, name string) (t time.Time, ok bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".tif", ".tiff", ".dng":
		return exifTimeFromFile(path)
	case ".heic", ".heif", ".avif":
		return heifTime(path)
	case ".mov", ".mp4", ".m4v", ".3gp":
		return movieTime(path)
	}
	return time.Time{}, false
}

// plausible rejects zero and obviously wrong clock values (cameras with an
// unset clock write 1970, 1904 or 2000-01-01).
func plausible(t time.Time) bool {
	return t.Year() >= 2001 && t.Before(time.Now().Add(48*time.Hour))
}

func exifTimeFromFile(path string) (time.Time, bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	return exifTime(f)
}

func exifTime(r io.Reader) (time.Time, bool) {
	x, err := exif.Decode(r)
	if err != nil {
		return time.Time{}, false
	}
	t, err := x.DateTime()
	if err != nil || !plausible(t) {
		return time.Time{}, false
	}
	return t, true
}

// ---- ISOBMFF (HEIC/HEIF/AVIF, MOV/MP4) ---------------------------------------

// box is one ISOBMFF box: its payload is [start, end) in the file.
type box struct {
	typ        string
	start, end int64
}

// readBoxes lists the boxes between start and end.
func readBoxes(r io.ReaderAt, start, end int64) ([]box, error) {
	var boxes []box
	hdr := make([]byte, 16)
	for pos := start; pos+8 <= end; {
		if _, err := r.ReadAt(hdr[:8], pos); err != nil {
			return boxes, err
		}
		size := int64(binary.BigEndian.Uint32(hdr[:4]))
		typ := string(hdr[4:8])
		headerLen := int64(8)
		switch size {
		case 0: // extends to the end
			size = end - pos
		case 1: // 64-bit size follows
			if _, err := r.ReadAt(hdr[8:16], pos+8); err != nil {
				return boxes, err
			}
			size = int64(binary.BigEndian.Uint64(hdr[8:16]))
			headerLen = 16
		}
		if size < headerLen || pos+size > end {
			return boxes, errors.New("isobmff: bad box size")
		}
		boxes = append(boxes, box{typ: typ, start: pos + headerLen, end: pos + size})
		pos += size
	}
	return boxes, nil
}

func find(boxes []box, typ string) (box, bool) {
	for _, b := range boxes {
		if b.typ == typ {
			return b, true
		}
	}
	return box{}, false
}

func fileEnd(f *os.File) (int64, bool) {
	st, err := f.Stat()
	if err != nil {
		return 0, false
	}
	return st.Size(), true
}

// heifTime finds the Exif item in a HEIF file (meta → iinf + iloc) and reads
// its DateTimeOriginal.
func heifTime(path string) (time.Time, bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	size, ok := fileEnd(f)
	if !ok {
		return time.Time{}, false
	}
	top, _ := readBoxes(f, 0, size)
	meta, ok := find(top, "meta")
	if !ok || meta.end-meta.start > 16<<20 {
		return time.Time{}, false
	}
	data := make([]byte, meta.end-meta.start)
	if _, err := f.ReadAt(data, meta.start); err != nil {
		return time.Time{}, false
	}
	// meta is a full box: skip version + flags, then its children follow.
	mr := bytes.NewReader(data)
	children, _ := readBoxes(mr, 4, int64(len(data)))
	iinf, ok1 := find(children, "iinf")
	iloc, ok2 := find(children, "iloc")
	if !ok1 || !ok2 {
		return time.Time{}, false
	}
	id, ok := exifItemID(data[iinf.start:iinf.end])
	if !ok {
		return time.Time{}, false
	}
	offset, length, ok := itemExtent(data[iloc.start:iloc.end], id)
	if !ok || length < 10 || length > 4<<20 {
		return time.Time{}, false
	}
	item := make([]byte, length)
	if _, err := f.ReadAt(item, int64(offset)); err != nil {
		return time.Time{}, false
	}
	// The Exif item starts with a 4-byte offset to the TIFF header.
	skip := 4 + int(binary.BigEndian.Uint32(item[:4]))
	if skip >= len(item) {
		return time.Time{}, false
	}
	return exifTime(bytes.NewReader(item[skip:]))
}

// exifItemID returns the item_ID of the 'Exif' entry in an iinf payload.
func exifItemID(p []byte) (uint32, bool) {
	if len(p) < 6 {
		return 0, false
	}
	version := p[0]
	pos := int64(6) // version/flags + u16 entry count
	if version > 0 {
		pos = 8 // u32 entry count
	}
	r := bytes.NewReader(p)
	entries, _ := readBoxes(r, pos, int64(len(p)))
	for _, e := range entries {
		if e.typ != "infe" || e.end-e.start < 12 {
			continue
		}
		b := p[e.start:e.end]
		v := b[0]
		var id uint32
		var typ string
		switch v {
		case 2:
			id = uint32(binary.BigEndian.Uint16(b[4:6]))
			typ = string(b[8:12])
		case 3:
			if len(b) < 14 {
				continue
			}
			id = binary.BigEndian.Uint32(b[4:8])
			typ = string(b[10:14])
		default:
			continue
		}
		if typ == "Exif" {
			return id, true
		}
	}
	return 0, false
}

// itemExtent returns the file offset and length of an item's first extent.
func itemExtent(p []byte, want uint32) (offset, length uint64, ok bool) {
	if len(p) < 8 {
		return 0, 0, false
	}
	version := p[0]
	offsetSize := int(p[4] >> 4)
	lengthSize := int(p[4] & 0x0f)
	baseSize := int(p[5] >> 4)
	indexSize := 0
	if version == 1 || version == 2 {
		indexSize = int(p[5] & 0x0f)
	}
	pos := 6
	read := func(n int) (uint64, bool) {
		if n == 0 {
			return 0, true
		}
		if pos+n > len(p) {
			return 0, false
		}
		var v uint64
		for i := 0; i < n; i++ {
			v = v<<8 | uint64(p[pos+i])
		}
		pos += n
		return v, true
	}
	countSize := 2
	if version == 2 {
		countSize = 4
	}
	count, ok := read(countSize)
	if !ok {
		return 0, 0, false
	}
	for i := uint64(0); i < count; i++ {
		id, ok := read(countSize)
		if !ok {
			return 0, 0, false
		}
		method := uint64(0)
		if version == 1 || version == 2 {
			if method, ok = read(2); !ok {
				return 0, 0, false
			}
			method &= 0x0f
		}
		if _, ok = read(2); !ok { // data_reference_index
			return 0, 0, false
		}
		base, ok := read(baseSize)
		if !ok {
			return 0, 0, false
		}
		extents, ok := read(2)
		if !ok {
			return 0, 0, false
		}
		for e := uint64(0); e < extents; e++ {
			if _, ok = read(indexSize); !ok {
				return 0, 0, false
			}
			off, ok1 := read(offsetSize)
			n, ok2 := read(lengthSize)
			if !ok1 || !ok2 {
				return 0, 0, false
			}
			if uint32(id) == want && e == 0 {
				if method != 0 { // only "file offset" is supported
					return 0, 0, false
				}
				return base + off, n, true
			}
		}
	}
	return 0, 0, false
}

// movieEpoch is the QuickTime/MP4 time origin.
var movieEpoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)

// movieTime reads moov → mvhd creation_time (UTC).
func movieTime(path string) (time.Time, bool) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	size, ok := fileEnd(f)
	if !ok {
		return time.Time{}, false
	}
	top, _ := readBoxes(f, 0, size)
	moov, ok := find(top, "moov")
	if !ok {
		return time.Time{}, false
	}
	children, _ := readBoxes(f, moov.start, moov.end)
	mvhd, ok := find(children, "mvhd")
	if !ok || mvhd.end-mvhd.start < 12 {
		return time.Time{}, false
	}
	b := make([]byte, 12)
	if _, err := f.ReadAt(b, mvhd.start); err != nil {
		return time.Time{}, false
	}
	var secs uint64
	if b[0] == 1 {
		secs = binary.BigEndian.Uint64(b[4:12])
	} else {
		secs = uint64(binary.BigEndian.Uint32(b[4:8]))
	}
	if secs == 0 {
		return time.Time{}, false
	}
	t := movieEpoch.Add(time.Duration(secs) * time.Second).Local()
	return t, plausible(t)
}
