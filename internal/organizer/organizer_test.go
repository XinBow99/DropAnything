package organizer

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ---- fixtures: minimal real files ------------------------------------------------

// tiffWithDate is a little-endian TIFF whose Exif IFD holds DateTimeOriginal.
func tiffWithDate(date string) []byte {
	le := binary.LittleEndian
	var b bytes.Buffer
	b.WriteString("II*\x00")
	binary.Write(&b, le, uint32(8)) // IFD0 at 8
	// IFD0: one entry, ExifIFDPointer → 26.
	binary.Write(&b, le, uint16(1))
	binary.Write(&b, le, uint16(0x8769))
	binary.Write(&b, le, uint16(4)) // LONG
	binary.Write(&b, le, uint32(1))
	binary.Write(&b, le, uint32(26))
	binary.Write(&b, le, uint32(0))
	// Exif IFD at 26: DateTimeOriginal (ASCII, 20 bytes) stored at 44.
	binary.Write(&b, le, uint16(1))
	binary.Write(&b, le, uint16(0x9003))
	binary.Write(&b, le, uint16(2)) // ASCII
	binary.Write(&b, le, uint32(20))
	binary.Write(&b, le, uint32(44))
	binary.Write(&b, le, uint32(0))
	b.WriteString(date + "\x00")
	return b.Bytes()
}

func jpegWithDate(date string) []byte {
	payload := append([]byte("Exif\x00\x00"), tiffWithDate(date)...)
	var b bytes.Buffer
	b.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	binary.Write(&b, binary.BigEndian, uint16(len(payload)+2))
	b.Write(payload)
	b.Write([]byte{0xFF, 0xD9})
	return b.Bytes()
}

func isobox(typ string, payload ...[]byte) []byte {
	body := bytes.Join(payload, nil)
	var b bytes.Buffer
	binary.Write(&b, binary.BigEndian, uint32(8+len(body)))
	b.WriteString(typ)
	b.Write(body)
	return b.Bytes()
}

func be16(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func be32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// heicWithDate is ftyp + meta (iinf with an Exif item, iloc pointing into
// mdat) + mdat holding the Exif item, like an iPhone photo.
func heicWithDate(date string) []byte {
	exifItem := append(be32(6), append([]byte("Exif\x00\x00"), tiffWithDate(date)...)...)
	ftyp := isobox("ftyp", []byte("heic"), be32(0), []byte("mif1heic"))
	build := func(itemOffset uint32) []byte {
		infe := isobox("infe", []byte{2, 0, 0, 0}, be16(1), be16(0), []byte("Exif"), []byte{0})
		iinf := isobox("iinf", []byte{0, 0, 0, 0}, be16(1), infe)
		iloc := isobox("iloc", []byte{0, 0, 0, 0}, []byte{0x44, 0x00}, be16(1), be16(1), be16(0), be16(1),
			be32(itemOffset), be32(uint32(len(exifItem))))
		meta := isobox("meta", []byte{0, 0, 0, 0}, iinf, iloc)
		return append(ftyp, meta...)
	}
	head := build(0)
	offset := uint32(len(head) + 8) // item payload starts after mdat's header
	return append(build(offset), isobox("mdat", exifItem)...)
}

func movWithDate(t time.Time) []byte {
	secs := uint32(t.Sub(movieEpoch) / time.Second)
	mvhd := isobox("mvhd", []byte{0, 0, 0, 0}, be32(secs), be32(secs), make([]byte, 88))
	return append(isobox("ftyp", []byte("qt  "), be32(0)), isobox("moov", mvhd)...)
}

// ---- helpers ---------------------------------------------------------------------

type fakeIndex struct{ moves [][2]string }

func (f *fakeIndex) Relocate(oldPath, newPath string) error {
	f.moves = append(f.moves, [2]string{oldPath, newPath})
	return nil
}

func incoming(t *testing.T, out, name string, data []byte, lastModified time.Time) IncomingFile {
	t.Helper()
	tmpDir := filepath.Join(out, ".dropanything", "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmp, err := os.CreateTemp(tmpDir, "upload-*") // no extension, like tusd's files
	if err != nil {
		t.Fatal(err)
	}
	tmp.Write(data)
	tmp.Close()
	return IncomingFile{
		TmpPath:      tmp.Name(),
		Name:         name,
		LastModified: lastModified,
		ReceivedAt:   time.Date(2026, 12, 2, 14, 0, 0, 0, time.Local),
		OutDir:       out,
	}
}

func byDate() func() string { return func() string { return ModeByDate } }

func rel(t *testing.T, out, path string) string {
	t.Helper()
	r, err := filepath.Rel(out, path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(r)
}

// ---- capture time ----------------------------------------------------------------

func TestCaptureTimeFromFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	want := time.Date(2024, 3, 15, 10, 30, 0, 0, time.Local)

	for name, data := range map[string][]byte{
		"a.jpg":  jpegWithDate("2024:03:15 10:30:00"),
		"b.heic": heicWithDate("2024:03:15 10:30:00"),
	} {
		got, ok := CaptureTime(write(name, data), name)
		if !ok || !got.Equal(want) {
			t.Errorf("%s: CaptureTime = %v, %v; want %v", name, got, ok, want)
		}
	}

	mov := time.Date(2024, 3, 15, 2, 0, 0, 0, time.UTC)
	if got, ok := CaptureTime(write("c.mov", movWithDate(mov)), "c.MOV"); !ok || !got.Equal(mov) {
		t.Errorf("mov: CaptureTime = %v, %v; want %v", got, ok, mov)
	}

	// The parser is chosen by the real name, not the temp file's.
	if _, ok := CaptureTime(write("upload-123", jpegWithDate("2024:03:15 10:30:00")), "IMG_1.JPG"); !ok {
		t.Error("temp file without extension not parsed by its real name")
	}
	// No date, junk, or an unset camera clock.
	for name, data := range map[string][]byte{
		"plain.jpg": {0xFF, 0xD8, 0xFF, 0xD9},
		"junk.heic": []byte("not a heif file at all"),
		"old.jpg":   jpegWithDate("1970:01:01 00:00:00"),
		"empty.mov": isobox("moov", isobox("mvhd", make([]byte, 100))),
		"notes.txt": []byte("hello"),
	} {
		if got, ok := CaptureTime(write(name, data), name); ok {
			t.Errorf("%s: got %v, want no date", name, got)
		}
	}
}

// ---- organizer -------------------------------------------------------------------

func TestPlacesByType(t *testing.T) {
	out := t.TempDir()
	o := New(byDate(), nil)
	ctx := context.Background()
	lm := time.Date(2025, 7, 20, 12, 0, 0, 0, time.Local)

	cases := []struct {
		name string
		data []byte
		mime string
		lm   time.Time
		want string
	}{
		{"IMG_0001.JPG", jpegWithDate("2024:03:15 10:30:00"), "image/jpeg", lm, "Photos/2024/03/IMG_0001.JPG"},
		{"IMG_0002.HEIC", heicWithDate("2023:11:02 08:00:00"), "", lm, "Photos/2023/11/IMG_0002.HEIC"},
		{"IMG_0003.HEIC", []byte("no exif"), "image/heic", lm, "Photos/2025/07/IMG_0003.HEIC"},
		{"IMG_0004.MOV", movWithDate(time.Date(2024, 6, 10, 12, 0, 0, 0, time.UTC)), "", lm, "Videos/2024/06/IMG_0004.MOV"},
		{"clip.mp4", []byte("no header"), "video/mp4", time.Time{}, "Videos/2026/12/clip.mp4"},
		{"合約.pdf", []byte("%PDF"), "application/pdf", lm, "Files/2026-12-02/合約.pdf"},
	}
	for _, c := range cases {
		f := incoming(t, out, c.name, c.data, c.lm)
		f.MIME = c.mime
		dest, err := o.Organize(ctx, f)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := rel(t, out, dest); got != c.want {
			t.Errorf("%s → %s, want %s", c.name, got, c.want)
		}
	}
}

func TestFlatModeAndSwitching(t *testing.T) {
	out := t.TempDir()
	mode := ModeFlat
	o := New(func() string { return mode }, nil)

	dest, err := o.Organize(context.Background(), incoming(t, out, "IMG_1.JPG", jpegWithDate("2024:03:15 10:30:00"), time.Time{}))
	if err != nil || rel(t, out, dest) != "IMG_1.JPG" {
		t.Fatalf("flat: %v, %v", dest, err)
	}
	mode = ModeByDate // a settings change applies to the next file
	dest, err = o.Organize(context.Background(), incoming(t, out, "IMG_2.JPG", jpegWithDate("2024:03:15 10:30:00"), time.Time{}))
	if err != nil || rel(t, out, dest) != "Photos/2024/03/IMG_2.JPG" {
		t.Fatalf("after switching: %v, %v", dest, err)
	}
}

func TestNameCollisionsInsideDateFolders(t *testing.T) {
	out := t.TempDir()
	o := New(byDate(), nil)
	for _, want := range []string{"Photos/2024/03/IMG.JPG", "Photos/2024/03/IMG_1.JPG"} {
		dest, err := o.Organize(context.Background(), incoming(t, out, "IMG.JPG", jpegWithDate("2024:03:15 10:30:00"), time.Time{}))
		if err != nil || rel(t, out, dest) != want {
			t.Fatalf("got %v, %v; want %s", dest, err, want)
		}
	}
}

func TestLivePhotoVideoAfterPhoto(t *testing.T) {
	out := t.TempDir()
	o := New(byDate(), &fakeIndex{})
	ctx := context.Background()
	lm := time.Date(2024, 3, 15, 10, 30, 0, 0, time.Local)

	photo, _ := o.Organize(ctx, incoming(t, out, "IMG_5000.HEIC", heicWithDate("2024:03:15 10:30:00"), lm))
	// The Live Photo's video carries no readable date here; the phone's
	// timestamp still points at the photo's month.
	video, err := o.Organize(ctx, incoming(t, out, "IMG_5000.MOV", []byte("moov-less"), lm))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(video) != filepath.Dir(photo) || rel(t, out, video) != "Photos/2024/03/IMG_5000.MOV" {
		t.Fatalf("video at %s, photo at %s: want them together", rel(t, out, video), rel(t, out, photo))
	}

	// A normal video with no matching photo still goes to Videos/.
	other, _ := o.Organize(ctx, incoming(t, out, "IMG_5001.MOV", movWithDate(time.Date(2024, 3, 15, 12, 0, 0, 0, time.UTC)), lm))
	if rel(t, out, other) != "Videos/2024/03/IMG_5001.MOV" {
		t.Fatalf("plain video at %s", rel(t, out, other))
	}
}

func TestLivePhotoPhotoAfterVideo(t *testing.T) {
	out := t.TempDir()
	idx := &fakeIndex{}
	o := New(byDate(), idx)
	ctx := context.Background()
	lm := time.Date(2024, 3, 15, 10, 30, 0, 0, time.Local)

	video, _ := o.Organize(ctx, incoming(t, out, "IMG_6000.MOV", movWithDate(time.Date(2024, 3, 15, 2, 30, 0, 0, time.UTC)), lm))
	if rel(t, out, video) != "Videos/2024/03/IMG_6000.MOV" {
		t.Fatalf("video first went to %s", rel(t, out, video))
	}
	photo, err := o.Organize(ctx, incoming(t, out, "IMG_6000.HEIC", heicWithDate("2024:03:15 10:30:00"), lm))
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(filepath.Dir(photo), "IMG_6000.MOV")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("video was not moved next to its photo: %v", err)
	}
	if _, err := os.Stat(video); !os.IsNotExist(err) {
		t.Fatal("video still in Videos/")
	}
	if len(idx.moves) != 1 || idx.moves[0] != [2]string{video, moved} {
		t.Fatalf("index relocations = %v", idx.moves)
	}
}

func TestMIMEOf(t *testing.T) {
	for _, c := range []struct{ name, sent, want string }{
		{"a.heic", "", "image/heic"},
		{"a.HEIC", "application/octet-stream", "image/heic"},
		{"a.MOV", "", "video/quicktime"},
		{"a.jpg", "image/png", "image/png"}, // what the phone said wins
		{"noext", "", "application/octet-stream"},
	} {
		if got := MIMEOf(c.name, c.sent); got != c.want {
			t.Errorf("MIMEOf(%q, %q) = %q, want %q", c.name, c.sent, got, c.want)
		}
	}
}

func TestSmartModeSortsByDateForNow(t *testing.T) {
	out := t.TempDir()
	o := New(func() string { return ModeSmart }, nil)
	dest, err := o.Organize(context.Background(), incoming(t, out, "IMG_7.JPG", jpegWithDate("2024:03:15 10:30:00"), time.Time{}))
	if err != nil || rel(t, out, dest) != "Photos/2024/03/IMG_7.JPG" {
		t.Fatalf("smart mode placed it at %v, %v; want the by-date folder", dest, err)
	}
}
