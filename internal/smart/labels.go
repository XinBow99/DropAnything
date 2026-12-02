// Package smart holds the parts of smart sorting that live on the Go side: the
// user's own labels with their reference pictures and texts, and the model
// file (download, verification, removal). The model itself runs in the desktop
// UI (desktop/src/smart), which is the only place with WebGPU.
package smart

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/XinBow99/DropAnything/internal/fsutil"
)

// Defaults are the built-in photo categories (also folder names). Their
// descriptions for the model are in desktop/src/smart/match.ts.
var Defaults = []string{"人物", "動物", "食物", "風景", "交通工具", "文件", "螢幕截圖"}

// Limits that keep a label list quick to compare against.
const (
	maxLabels     = 100
	maxRefs       = 20
	maxNameRunes  = 40
	maxTextRunes  = 300
	maxImageBytes = 2 << 20
)

// Label is a user-defined category. A photo that matches any of its reference
// pictures or texts goes to Photos/<Name>/.
type Label struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Images []string `json:"images"` // reference picture IDs, see Labels.ImagePath
	Texts  []string `json:"texts"`
}

// LabelInput is a label as edited in the UI. An empty ID makes a new label.
type LabelInput struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Images    []string `json:"images"`    // existing pictures to keep
	NewImages [][]byte `json:"newImages"` // JPEG thumbnails to add
	Texts     []string `json:"texts"`
}

// Labels stores the labels in dir/labels.json and their pictures in dir/refs.
type Labels struct {
	dir  string
	mu   sync.Mutex
	list []Label
}

// OpenLabels loads the labels in dir; a missing file means none yet. The
// returned Labels is usable even when err reports a damaged file.
func OpenLabels(dir string) (*Labels, error) {
	l := &Labels{dir: dir}
	data, err := os.ReadFile(filepath.Join(dir, "labels.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, fmt.Errorf("smart: read labels: %w", err)
	}
	if err := json.Unmarshal(data, &l.list); err != nil {
		l.list = nil
		return l, fmt.Errorf("smart: labels.json is damaged: %w", err)
	}
	return l, nil
}

// List returns the labels in the order they were made.
func (l *Labels) List() []Label {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Label{}, l.list...)
}

// Known reports whether category is a default category or a label's name.
func (l *Labels) Known(category string) bool {
	return slices.Contains(Defaults, category) ||
		slices.ContainsFunc(l.List(), func(x Label) bool { return x.Name == category })
}

var yearName = regexp.MustCompile(`^\d{4}$`)

// checkName reports why name cannot be a label (and folder) name.
func checkName(name string) error {
	switch {
	case name == "":
		return errors.New("請輸入標籤名稱")
	case utf8.RuneCountInString(name) > maxNameRunes:
		return fmt.Errorf("標籤名稱最多 %d 個字", maxNameRunes)
	case fsutil.SafeName(name) != name:
		return errors.New(`標籤名稱會當作資料夾名稱，不能用 \ / : * ? " < > | 等符號`)
	case yearName.MatchString(name):
		return errors.New("標籤名稱不能是四位數字，會和年份資料夾混在一起")
	case slices.Contains(Defaults, name):
		return fmt.Errorf("「%s」已經是預設分類，請換一個名稱", name)
	}
	return nil
}

// Save adds or changes a label and returns it as stored.
func (l *Labels) Save(in LabelInput) (Label, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	name := strings.TrimSpace(in.Name)
	if err := checkName(name); err != nil {
		return Label{}, err
	}
	at := -1
	for i, x := range l.list {
		if in.ID != "" && x.ID == in.ID {
			at = i
		} else if strings.EqualFold(x.Name, name) {
			return Label{}, fmt.Errorf("已經有「%s」這個標籤", x.Name)
		}
	}
	if in.ID != "" && at < 0 {
		return Label{}, errors.New("找不到這個標籤，可能已經刪除")
	}
	if at < 0 && len(l.list) >= maxLabels {
		return Label{}, fmt.Errorf("最多 %d 個標籤", maxLabels)
	}

	next := Label{ID: in.ID, Name: name, Images: []string{}, Texts: []string{}}
	for _, t := range in.Texts {
		if t = strings.TrimSpace(t); t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > maxTextRunes {
			return Label{}, fmt.Errorf("每段文字最多 %d 個字", maxTextRunes)
		}
		next.Texts = append(next.Texts, t)
	}
	var old []string
	if at >= 0 {
		old = l.list[at].Images
	}
	for _, id := range in.Images {
		if slices.Contains(old, id) && !slices.Contains(next.Images, id) {
			next.Images = append(next.Images, id)
		}
	}
	for _, img := range in.NewImages {
		if len(img) > maxImageBytes || !bytes.HasPrefix(img, []byte{0xFF, 0xD8, 0xFF}) {
			return Label{}, errors.New("參照圖片的格式不正確")
		}
	}
	switch refs := len(next.Texts) + len(next.Images) + len(in.NewImages); {
	case refs == 0:
		return Label{}, errors.New("至少要有一張圖片或一段文字")
	case refs > maxRefs:
		return Label{}, fmt.Errorf("每個標籤最多 %d 個參照", maxRefs)
	}

	added, err := l.addImages(in.NewImages)
	if err != nil {
		return Label{}, err
	}
	next.Images = append(next.Images, added...)
	list := slices.Clone(l.list)
	if at >= 0 {
		list[at] = next
	} else {
		next.ID = newID()
		list = append(list, next)
	}
	if err := l.write(list); err != nil {
		l.removeImages(added)
		return Label{}, err
	}
	l.removeImages(slices.DeleteFunc(slices.Clone(old), func(id string) bool { return slices.Contains(next.Images, id) }))
	return next, nil
}

// Delete removes a label and its pictures. Sorted photos stay where they are.
func (l *Labels) Delete(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	at := slices.IndexFunc(l.list, func(x Label) bool { return x.ID == id })
	if at < 0 {
		return nil
	}
	gone := l.list[at]
	if err := l.write(slices.Delete(slices.Clone(l.list), at, at+1)); err != nil {
		return err
	}
	l.removeImages(gone.Images)
	return nil
}

var validID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ImagePath is the file of a reference picture; ok is false for anything that
// is not a picture ID.
func (l *Labels) ImagePath(id string) (path string, ok bool) {
	if !validID.MatchString(id) {
		return "", false
	}
	return filepath.Join(l.dir, "refs", id+".jpg"), true
}

// addImages stores the pictures and returns their IDs, or stores none.
func (l *Labels) addImages(images [][]byte) ([]string, error) {
	var ids []string
	for _, img := range images {
		id := newID()
		path, _ := l.ImagePath(id)
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		if err == nil {
			ids = append(ids, id)
			err = os.WriteFile(path, img, 0o600)
		}
		if err != nil {
			l.removeImages(ids)
			return nil, fmt.Errorf("存不了參照圖片：%w", err)
		}
	}
	return ids, nil
}

// removeImages deletes pictures no label uses; a leftover file is harmless.
func (l *Labels) removeImages(ids []string) {
	for _, id := range ids {
		if path, ok := l.ImagePath(id); ok {
			os.Remove(path)
		}
	}
}

// write saves list atomically and makes it current. Callers hold l.mu.
func (l *Labels) write(list []Label) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("smart: encode labels: %w", err)
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return fmt.Errorf("存不了標籤：%w", err)
	}
	path := filepath.Join(l.dir, "labels.json")
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return fmt.Errorf("存不了標籤：%w", err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return fmt.Errorf("存不了標籤：%w", err)
	}
	l.list = list
	return nil
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b) // never returns an error
	return hex.EncodeToString(b)
}
