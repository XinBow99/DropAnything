package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/settings"
)

// smartHarness is an Engine in smart mode with one uploaded photo.
func smartHarness(t *testing.T) (*harness, string) {
	t.Helper()
	out := t.TempDir()
	h := start(t, out)
	cfg := h.e.Settings()
	cfg.Organize = settings.OrganizeSmart
	if err := h.e.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if code := h.upload(h.signIn(), "IMG_1.JPG", "photo one"); code != 204 {
		t.Fatalf("upload: %d", code)
	}
	return h, out
}

func TestSmartSortsAfterTheUpload(t *testing.T) {
	h, out := smartHarness(t)
	before := h.e.Transfers().Files[0].Path
	if _, err := os.Stat(before); err != nil {
		t.Fatalf("the photo must be stored before it is classified: %v", err)
	}

	job, err := h.e.NextSmart()
	if err != nil || job == nil || job.Name != "IMG_1.JPG" {
		t.Fatalf("NextSmart = %+v, %v", job, err)
	}
	if err := h.e.FinishSmart(job.Hash, "食物", false); err != nil {
		t.Fatal(err)
	}

	list, _ := h.e.History()
	if len(list) != 1 || list[0].Category != "食物" || list[0].Smart != "" {
		t.Fatalf("history %+v", list)
	}
	if !strings.HasPrefix(list[0].Path, filepath.Join(out, "Photos", "食物")) {
		t.Errorf("photo at %s", list[0].Path)
	}
	if got := h.e.Transfers().Files[0].Path; got != list[0].Path {
		t.Errorf("the transfers screen still points at %s", got)
	}
	if has, err := (indexProxy{h.e}).Has(job.Hash); err != nil || !has {
		t.Errorf("a sorted photo must still be skipped next time: %v, %v", has, err)
	}
	if next, _ := h.e.NextSmart(); next != nil {
		t.Errorf("nothing should be left, got %+v", next)
	}
}

func TestSmartKeepsUnsureAndUnknownPhotosInPlace(t *testing.T) {
	for _, category := range []string{"", "沒有這個標籤", `..\..\evil`} {
		h, _ := smartHarness(t)
		before, _ := h.e.History()
		if err := h.e.FinishSmart(before[0].Hash, category, false); err != nil {
			t.Fatal(err)
		}
		after, _ := h.e.History()
		if after[0].Path != before[0].Path || after[0].Category != "" || after[0].Smart != dedup.SmartUnsure {
			t.Errorf("category %q: %+v", category, after[0])
		}
	}
}

func TestSmartFailureAndRetry(t *testing.T) {
	h, _ := smartHarness(t)
	job, _ := h.e.NextSmart()
	if err := h.e.FinishSmart(job.Hash, "", true); err != nil {
		t.Fatal(err)
	}
	if st := h.e.SmartStatus(); st.Pending != 0 || st.Failed != 1 {
		t.Fatalf("status %+v", st)
	}
	if err := h.e.RetrySmart(); err != nil {
		t.Fatal(err)
	}
	if next, _ := h.e.NextSmart(); next == nil || next.Hash != job.Hash {
		t.Errorf("retry queued %+v", next)
	}
}

func TestSmartQueueSurvivesReopeningTheFolder(t *testing.T) {
	h, out := smartHarness(t)
	h.e.openOutput(out) // reads the index from disk again, like a restart
	if job, err := h.e.NextSmart(); err != nil || job == nil {
		t.Fatalf("NextSmart = %+v, %v", job, err)
	}
}

func TestSmartIgnoresDeletedPhotosAndOtherModes(t *testing.T) {
	h, _ := smartHarness(t)
	cfg := h.e.Settings()
	cfg.Organize = settings.OrganizeByDate
	if err := h.e.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if job, _ := h.e.NextSmart(); job != nil {
		t.Errorf("by-date mode still classifies %+v", job)
	}
	cfg.Organize = settings.OrganizeSmart
	if err := h.e.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	list, _ := h.e.History()
	if err := os.Remove(list[0].Path); err != nil {
		t.Fatal(err)
	}
	if job, err := h.e.NextSmart(); job != nil || err != nil {
		t.Errorf("a deleted photo came up: %+v, %v", job, err)
	}
	if st := h.e.SmartStatus(); st.Pending != 0 {
		t.Errorf("still pending: %+v", st)
	}
}
