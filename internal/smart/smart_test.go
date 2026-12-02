package smart

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3}

func TestLabelsSaveReloadAndDelete(t *testing.T) {
	dir := t.TempDir()
	l, err := OpenLabels(dir)
	if err != nil {
		t.Fatal(err)
	}
	made, err := l.Save(LabelInput{Name: " 我的水瓶 ", NewImages: [][]byte{jpeg, jpeg}, Texts: []string{"藍色水瓶", "  "}})
	if err != nil {
		t.Fatal(err)
	}
	if made.Name != "我的水瓶" || len(made.Images) != 2 || len(made.Texts) != 1 || !l.Known("我的水瓶") {
		t.Fatalf("saved %+v", made)
	}

	// Drop one picture and rename; the dropped file goes away.
	edited, err := l.Save(LabelInput{ID: made.ID, Name: "水瓶", Images: made.Images[:1], Texts: made.Texts})
	if err != nil || len(edited.Images) != 1 {
		t.Fatalf("edited %+v, %v", edited, err)
	}
	gone, _ := l.ImagePath(made.Images[1])
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Error("the removed picture is still there")
	}

	again, err := OpenLabels(dir)
	if err != nil || len(again.List()) != 1 || again.List()[0].Name != "水瓶" {
		t.Fatalf("reloaded %+v, %v", again.List(), err)
	}
	if err := again.Delete(made.ID); err != nil || len(again.List()) != 0 {
		t.Fatalf("delete: %v, left %v", err, again.List())
	}
	kept, _ := l.ImagePath(made.Images[0])
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		t.Error("the deleted label's picture is still there")
	}
}

func TestLabelsRejectBadInput(t *testing.T) {
	l, _ := OpenLabels(t.TempDir())
	if _, err := l.Save(LabelInput{Name: "Bottle", Texts: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]LabelInput{
		"empty name":      {Texts: []string{"x"}},
		"default name":    {Name: "食物", Texts: []string{"x"}},
		"duplicate name":  {Name: "bottle", Texts: []string{"x"}},
		"path in name":    {Name: `..\evil`, Texts: []string{"x"}},
		"slash in name":   {Name: "a/b", Texts: []string{"x"}},
		"looks like year": {Name: "2026", Texts: []string{"x"}},
		"no references":   {Name: "a", Texts: []string{" "}},
		"not a JPEG":      {Name: "b", NewImages: [][]byte{[]byte("<svg>")}},
		"unknown ID":      {ID: "nope", Name: "c", Texts: []string{"x"}},
		"long text":       {Name: "d", Texts: []string{strings.Repeat("字", maxTextRunes+1)}},
	} {
		if _, err := l.Save(in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if len(l.List()) != 1 {
		t.Errorf("labels after rejected input: %+v", l.List())
	}
	if _, ok := l.ImagePath("../../secret"); ok {
		t.Error("ImagePath accepted a path")
	}
}

// waitFor polls until the model leaves the downloading state.
func waitFor(t *testing.T, m *Model) ModelStatus {
	t.Helper()
	for range 500 {
		if st := m.Status(); st.State != ModelDownloading {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("download did not finish")
	return ModelStatus{}
}

func source(url string, content []byte) Source {
	sum := sha256.Sum256(content)
	return Source{URL: url, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
}

func TestModelDownloadResumesAfterInterruption(t *testing.T) {
	content := bytes.Repeat([]byte("model"), 200_000)
	var calls atomic.Int32
	var resumedFrom atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			// Promise everything, send a part, drop the connection.
			w.Header().Set("Content-Length", "1000000")
			w.Write(content[:300_000])
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		resumedFrom.Store(r.Header.Get("Range"))
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
	}))
	defer srv.Close()

	dir := t.TempDir()
	m := NewModel(dir, source(srv.URL, content), func() {}, slog.Default())
	m.Start()
	if st := waitFor(t, m); st.State != ModelFailed || st.Error == "" {
		t.Fatalf("after the interruption: %+v", st)
	}
	m.Start()
	if st := waitFor(t, m); st.State != ModelReady {
		t.Fatalf("after the retry: %+v", st)
	}
	if r, _ := resumedFrom.Load().(string); !strings.HasPrefix(r, "bytes=") || r == "bytes=0-" {
		t.Errorf("the retry asked for range %q", r)
	}
	if got, _ := os.ReadFile(m.Path()); !bytes.Equal(got, content) {
		t.Error("the stored model differs")
	}
	if st := NewModel(dir, source(srv.URL, content), func() {}, slog.Default()).Status(); st.State != ModelReady {
		t.Errorf("after a restart: %+v", st)
	}
	if err := m.Remove(); err != nil || m.Status().State != ModelNone {
		t.Errorf("remove: %v, %+v", err, m.Status())
	}
}

func TestModelRejectsWrongContent(t *testing.T) {
	want := []byte("the real model")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("a tampered one"))
	}))
	defer srv.Close()
	m := NewModel(t.TempDir(), source(srv.URL, want), func() {}, slog.Default())
	m.Start()
	if st := waitFor(t, m); st.State != ModelFailed || st.Received != 0 {
		t.Fatalf("status %+v", st)
	}
	if _, err := os.Stat(m.Path()); !os.IsNotExist(err) {
		t.Error("an unverified model was kept")
	}
}

func TestModelCancel(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("part"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer srv.Close()
	m := NewModel(t.TempDir(), source(srv.URL, []byte("a longer model")), func() {}, slog.Default())
	m.Start()
	<-started
	m.Cancel()
	if st := m.Status(); st.State != ModelNone || st.Error != "" {
		t.Errorf("after cancel: %+v", st)
	}
}
