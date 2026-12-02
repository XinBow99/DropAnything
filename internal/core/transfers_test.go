package core

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/server"
	"github.com/XinBow99/DropAnything/internal/settings"
	"github.com/XinBow99/DropAnything/internal/upload"
)

// transferEngine returns an Engine with one connected phone, without starting
// the server: the transfer hooks are driven directly.
func transferEngine(t *testing.T) (*Engine, *recorder, auth.Session) {
	t.Helper()
	rec := &recorder{}
	e := New(settings.NewStore(filepath.Join(t.TempDir(), "s.json")), rec.emit, Options{})
	sess := auth.Session{ID: "session-0123456789abcdef", Device: "iPhone", Addr: "192.168.1.42", CreatedAt: time.Now()}
	e.deviceConnected(sess)
	return e, rec, sess
}

func device(t *testing.T, e *Engine) Device {
	t.Helper()
	list := e.Transfers().Devices
	if len(list) != 1 {
		t.Fatalf("devices = %+v", list)
	}
	return list[0]
}

func row(t *testing.T, e *Engine, hash string) FileRow {
	t.Helper()
	for _, f := range e.Transfers().Files {
		if f.Hash == hash {
			return f
		}
	}
	t.Fatalf("no row for %s", hash)
	return FileRow{}
}

func TestCheckCreatesWaitingAndSkippedRows(t *testing.T) {
	e, rec, sess := transferEngine(t)
	e.filesChecked(sess, []server.CheckedFile{
		{Hash: "a", Name: "IMG_1.HEIC", Size: 100, Needed: true},
		{Hash: "b", Name: "IMG_2.HEIC", Size: 50, Needed: false},
	})

	if r := row(t, e, "a"); r.State != FileWaiting || r.DeviceID != shortID(sess.ID) {
		t.Errorf("a = %+v", r)
	}
	if r := row(t, e, "b"); r.State != FileSkipped || r.Reason == "" {
		t.Errorf("b = %+v", r)
	}
	d := device(t, e)
	if d.Total != 2 || d.Skipped != 1 || !d.Active || d.NeededBytes != 100 || d.ReceivedBytes != 0 {
		t.Fatalf("device = %+v (skipped files are never sent, so need no bytes)", d)
	}
	if rows := rec.last(t, EventTransferFiles).([]FileRow); len(rows) != 2 {
		t.Errorf("transfer:files = %+v", rows)
	}
}

func TestProgressThenVerifyThenDone(t *testing.T) {
	e, _, sess := transferEngine(t)
	e.filesChecked(sess, []server.CheckedFile{{Hash: "a", Name: "IMG_1.MOV", Size: 1000, Needed: true}})

	e.uploadProgress(upload.Progress{UploadID: "u1", SessionID: sess.ID, Hash: "a", Name: "IMG_1.MOV", Size: 1000, Offset: 400})
	if r := row(t, e, "a"); r.State != FileUploading || r.Received != 400 {
		t.Fatalf("after 400 bytes: %+v", r)
	}
	if d := device(t, e); d.ReceivedBytes != 400 || d.NeededBytes != 1000 {
		t.Fatalf("device bytes = %d / %d", d.ReceivedBytes, d.NeededBytes)
	}

	e.uploadProgress(upload.Progress{UploadID: "u1", SessionID: sess.ID, Hash: "a", Size: 1000, Offset: 1000})
	if r := row(t, e, "a"); r.State != FileVerifying {
		t.Fatalf("all bytes in, hash not checked yet: %+v", r)
	}

	e.uploadDone(upload.Result{UploadID: "u1", SessionID: sess.ID, Hash: "a", Name: "IMG_1.MOV", Size: 1000, Path: `D:\out\IMG_1.MOV`})
	if r := row(t, e, "a"); r.State != FileDone || r.Path == "" || r.Received != 1000 {
		t.Fatalf("after done: %+v", r)
	}
	// tusd reports a request's last progress after the upload finished.
	e.uploadProgress(upload.Progress{UploadID: "u1", SessionID: sess.ID, Hash: "a", Size: 1000, Offset: 1000})
	if r := row(t, e, "a"); r.State != FileDone {
		t.Fatalf("late progress reopened a finished file: %+v", r)
	}
	if d := device(t, e); d.Stored != 1 || d.Active || d.StoredBytes != 1000 || d.ReceivedBytes != 1000 {
		t.Fatalf("device = %+v", d)
	}
}

func TestFailureThenRetryCountsOnce(t *testing.T) {
	e, _, sess := transferEngine(t)
	e.filesChecked(sess, []server.CheckedFile{{Hash: "a", Name: "IMG_1.HEIC", Size: 10, Needed: true}})
	e.uploadFailed(upload.Failure{UploadID: "u1", SessionID: sess.ID, Hash: "a", Name: "IMG_1.HEIC", Size: 10, Reason: "hash mismatch"})

	r := row(t, e, "a")
	if r.State != FileFailed || r.Reason != "內容和手機上的不一致，等手機重傳" {
		t.Fatalf("after failure: %+v", r)
	}
	if d := device(t, e); d.Failed != 1 || d.Active {
		t.Fatalf("device = %+v", d)
	}

	// The phone retries: it checks the file again, then uploads it.
	e.filesChecked(sess, []server.CheckedFile{{Hash: "a", Name: "IMG_1.HEIC", Size: 10, Needed: true}})
	if r := row(t, e, "a"); r.State != FileWaiting || r.Reason != "" {
		t.Fatalf("after re-check: %+v", r)
	}
	e.uploadDone(upload.Result{UploadID: "u2", SessionID: sess.ID, Hash: "a", Name: "IMG_1.HEIC", Size: 10})
	if d := device(t, e); d.Total != 1 || d.Stored != 1 || d.Failed != 0 {
		t.Fatalf("a retried file must count once: %+v", d)
	}
}

func TestDoneFileStaysDoneWhenCheckedAgain(t *testing.T) {
	e, _, sess := transferEngine(t)
	e.uploadDone(upload.Result{UploadID: "u1", SessionID: sess.ID, Hash: "a", Name: "a.jpg", Size: 5})
	// Picking the same photo again: the computer has it now.
	e.filesChecked(sess, []server.CheckedFile{{Hash: "a", Name: "a.jpg", Size: 5, Needed: false}})
	if r := row(t, e, "a"); r.State != FileDone {
		t.Fatalf("re-picked file = %+v, want still done", r)
	}
}

func TestEventsForUnknownSessionAreIgnored(t *testing.T) {
	e, _, _ := transferEngine(t)
	e.uploadProgress(upload.Progress{UploadID: "x", SessionID: "someone-else", Hash: "z", Size: 1, Offset: 1})
	e.filesChecked(auth.Session{ID: "someone-else"}, []server.CheckedFile{{Hash: "z", Needed: true}})
	if files := e.Transfers().Files; len(files) != 0 {
		t.Fatalf("rows for an unknown session: %+v", files)
	}
}

func TestSpeedOverRecentWindow(t *testing.T) {
	d := &deviceState{files: map[string]*fileState{}}
	start := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	fs := d.file("a", "a.mov", 100_000_000, start)
	fs.needed = true
	fs.row.State = FileUploading

	d.recompute(start) // 0 bytes at t=0
	fs.row.Received = 20_000_000
	if got := d.recompute(start.Add(2 * time.Second)).Speed; got != 10_000_000 {
		t.Fatalf("speed = %v, want 10 MB/s", got)
	}
	// No new bytes for longer than the window: speed drops to zero.
	if got := d.recompute(start.Add(2*time.Second + speedWindow + time.Second)).Speed; got != 0 {
		t.Fatalf("stalled speed = %v, want 0", got)
	}
	// Under a second of history is not enough to say anything.
	d2 := &deviceState{files: map[string]*fileState{}}
	if got := d2.recompute(start).Speed; got != 0 {
		t.Fatalf("speed with one sample = %v", got)
	}
}

func TestStaleProgressIsIgnored(t *testing.T) {
	e, _, sess := transferEngine(t)
	p := upload.Progress{UploadID: "u1", SessionID: sess.ID, Hash: "a", Name: "a.mov", Size: 1000}
	p.Offset = 800
	e.uploadProgress(p)
	p.Offset = 400 // the first request's late "done" event
	e.uploadProgress(p)
	if r := row(t, e, "a"); r.Received != 800 {
		t.Fatalf("received = %d, want 800 (a late, lower offset must not move it back)", r.Received)
	}

	// A new upload of the same file (a retry after a failure) starts over.
	e.uploadFailed(upload.Failure{UploadID: "u1", SessionID: sess.ID, Hash: "a", Name: "a.mov", Size: 1000, Reason: "hash mismatch"})
	e.uploadProgress(upload.Progress{UploadID: "u2", SessionID: sess.ID, Hash: "a", Size: 1000, Offset: 100})
	if r := row(t, e, "a"); r.Received != 100 || r.State != FileUploading {
		t.Fatalf("retry = %+v, want uploading from 100", r)
	}
}
