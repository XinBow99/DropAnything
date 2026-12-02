package organizer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/XinBow99/DropAnything/internal/fsutil"
)

// CategoryScreenshot is the photo category a file name alone can decide.
const CategoryScreenshot = "螢幕截圖"

var (
	screenshotPrefixes = []string{"screenshot", "screen shot", "螢幕擷取畫面", "螢幕截圖", "螢幕快照"}

	documentExts = extSet("pdf doc docx xls xlsx ppt pptx odt ods odp rtf txt md csv pages numbers key epub")
	audioExts    = extSet("mp3 m4a wav flac aac ogg opus aiff")
	archiveExts  = extSet("zip rar 7z tar gz tgz bz2 xz")

	yearName  = regexp.MustCompile(`^\d{4}$`)
	monthName = regexp.MustCompile(`^\d{2}$`)
)

func extSet(list string) map[string]bool {
	set := map[string]bool{}
	for _, e := range strings.Fields(list) {
		set["."+e] = true
	}
	return set
}

// RuleCategory is the category that a file's name and type decide without the
// model: screenshots by name, and every file that is neither photo nor video.
// It is empty for videos and for photos the model has to look at.
func RuleCategory(name, sentMIME string) string {
	m := MIMEOf(name, sentMIME)
	lower := strings.ToLower(name)
	ext := filepath.Ext(lower)
	switch {
	case strings.HasPrefix(m, "image/"):
		for _, p := range screenshotPrefixes {
			if strings.HasPrefix(lower, p) {
				return CategoryScreenshot
			}
		}
		return ""
	case strings.HasPrefix(m, "video/"):
		return ""
	case documentExts[ext]:
		return "文件"
	case audioExts[ext] || strings.HasPrefix(m, "audio/"):
		return "音訊"
	case archiveExts[ext]:
		return "壓縮檔"
	default:
		return "其他"
	}
}

// NeedsModel reports whether smart mode asks the model about this file.
func NeedsModel(name, sentMIME string) bool {
	return strings.HasPrefix(MIMEOf(name, sentMIME), "image/") && RuleCategory(name, sentMIME) == ""
}

// ruleDir is the folder RuleCategory gives f, if it decides one.
func ruleDir(f IncomingFile) (string, bool) {
	cat := RuleCategory(f.Name, f.MIME)
	switch cat {
	case "":
		return "", false
	case CategoryScreenshot:
		return monthDir(f, filepath.Join("Photos", cat)), true
	default:
		return filepath.Join(f.OutDir, "Files", cat, f.ReceivedAt.Local().Format("2006-01-02")), true
	}
}

// categoryDirs maps Photos/YYYY/MM folders to Photos/<category>/YYYY/MM for
// every category folder that exists.
func categoryDirs(outDir string, monthDirs []string) []string {
	photos := filepath.Join(outDir, "Photos")
	entries, err := os.ReadDir(photos)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() || yearName.MatchString(e.Name()) {
			continue
		}
		for _, d := range monthDirs {
			dirs = append(dirs, filepath.Join(photos, e.Name(), filepath.Base(filepath.Dir(d)), filepath.Base(d)))
		}
	}
	return dirs
}

// Recategorize moves a stored photo from Photos/YYYY/MM to
// Photos/<category>/YYYY/MM, with its Live Photo video, and returns the
// photo's new path. A photo anywhere else (already sorted, or moved by the
// user) stays where it is. The caller keeps uploads from being placed
// meanwhile (upload.Service.Exclusive).
func Recategorize(index Relocator, outDir, path, category string) (string, error) {
	month := filepath.Dir(path)
	year := filepath.Dir(month)
	if filepath.Dir(year) != filepath.Join(outDir, "Photos") ||
		!yearName.MatchString(filepath.Base(year)) || !monthName.MatchString(filepath.Base(month)) {
		return path, nil
	}
	dir := filepath.Join(outDir, "Photos", category, filepath.Base(year), filepath.Base(month))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return path, fmt.Errorf("create %q: %w", dir, err)
	}
	dest, err := relocate(index, path, dir, filepath.Base(path))
	if err != nil {
		return path, err
	}

	// The video takes the photo's new base name, so they still pair up. If it
	// cannot move, the photo is still sorted correctly.
	oldBase := strings.TrimSuffix(path, filepath.Ext(path))
	newBase := strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
	for _, ext := range []string{".MOV", ".mov"} {
		if _, err := os.Stat(oldBase + ext); err == nil {
			relocate(index, oldBase+ext, dir, newBase+ext)
			break
		}
	}
	return dest, nil
}

// relocate moves a stored file and its index record, or neither.
func relocate(index Relocator, path, dir, name string) (string, error) {
	dest, err := fsutil.MoveUnique(path, dir, name)
	if err != nil {
		return "", err
	}
	if err := index.Relocate(path, dest); err != nil {
		if rerr := os.Rename(dest, path); rerr != nil {
			return "", fmt.Errorf("%w (and could not move it back: %v)", err, rerr)
		}
		return "", err
	}
	return dest, nil
}
