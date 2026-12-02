package core

import (
	"context"
	"sort"
	"time"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/server"
	"github.com/XinBow99/DropAnything/internal/upload"
)

// File states shown on the transfers screen.
const (
	FileWaiting   = "waiting"   // the phone will send it; not started yet
	FileUploading = "uploading" // bytes are arriving
	FileVerifying = "verifying" // every byte arrived; the hash is being checked
	FileDone      = "done"      // stored in the output folder
	FileSkipped   = "skipped"   // the computer already had it
	FileFailed    = "failed"    // rejected or not saved; the phone may retry
)

// Device is a phone that signed in during this run, with its progress.
// Counts and bytes are derived from its files, so a retried file is never
// counted as both failed and done.
type Device struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Addr        string    `json:"addr"`
	ConnectedAt time.Time `json:"connectedAt"`

	Total   int  `json:"total"` // files the phone picked and asked about
	Stored  int  `json:"stored"`
	Skipped int  `json:"skipped"`
	Failed  int  `json:"failed"`
	Active  bool `json:"active"` // something waiting or in flight

	NeededBytes   int64   `json:"neededBytes"`   // bytes the phone has to send
	ReceivedBytes int64   `json:"receivedBytes"` // of those, received so far
	StoredBytes   int64   `json:"storedBytes"`
	Speed         float64 `json:"speed"` // bytes per second over the last few seconds
}

// FileRow is one file of one phone on the transfers screen. DeviceID + Hash
// identify it, so a retry updates the same row.
type FileRow struct {
	DeviceID  string    `json:"deviceId"`
	Hash      string    `json:"hash"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Received  int64     `json:"received"`
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	Path      string    `json:"path,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Transfers is everything the transfers screen needs when it opens.
type Transfers struct {
	Devices []Device  `json:"devices"`
	Files   []FileRow `json:"files"`
}

type fileState struct {
	row FileRow
	// needed is false for files the computer already had at check time:
	// they are never sent, so they don't count towards the bytes to receive.
	needed bool
	// uploadID is the tus upload last seen for this file (a retry starts a
	// new one).
	uploadID string
}

type sample struct {
	at    time.Time
	bytes int64
}

type deviceState struct {
	info    Device
	files   map[string]*fileState // by hash
	order   []string              // hashes in the order first seen
	samples []sample              // ReceivedBytes over time, for Speed
}

// speedWindow is how far back Speed looks.
const speedWindow = 5 * time.Second

// Transfers returns a snapshot of every device and file in this run.
func (e *Engine) Transfers() Transfers {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := Transfers{Devices: e.deviceListLocked(), Files: []FileRow{}}
	for _, d := range e.devices {
		for _, h := range d.order {
			t.Files = append(t.Files, d.files[h].row)
		}
	}
	return t
}

func (e *Engine) deviceConnected(s auth.Session) {
	d := &deviceState{
		info:  Device{ID: shortID(s.ID), Name: s.Device, Addr: s.Addr, ConnectedAt: s.CreatedAt},
		files: map[string]*fileState{},
	}
	e.mu.Lock()
	e.devices[s.ID] = d
	info := d.info
	e.mu.Unlock()
	e.emit(EventDeviceConnected, info)
	e.emit(EventTransferDevice, info)
	e.emitStatus()
}

// filesChecked records what a phone is about to send (or skip).
func (e *Engine) filesChecked(s auth.Session, files []server.CheckedFile) {
	now := time.Now()
	e.mu.Lock()
	d := e.devices[s.ID]
	if d == nil {
		e.mu.Unlock()
		return
	}
	changed := make([]FileRow, 0, len(files))
	for _, f := range files {
		fs := d.file(f.Hash, f.Name, f.Size, now)
		switch {
		case !f.Needed && fs.row.State != FileDone:
			fs.row.State, fs.row.Reason, fs.needed = FileSkipped, "電腦上已經有了", false
		case f.Needed && (fs.row.State == FileFailed || fs.row.State == ""):
			// New, or the phone is retrying a failed file.
			fs.row.State, fs.row.Reason, fs.row.Received, fs.needed = FileWaiting, "", 0, true
		default:
			continue
		}
		fs.row.UpdatedAt = now
		changed = append(changed, fs.row)
	}
	info := d.recompute(now)
	e.mu.Unlock()

	if len(changed) > 0 {
		e.emit(EventTransferFiles, changed)
	}
	e.emit(EventTransferDevice, info)
}

func (e *Engine) uploadProgress(p upload.Progress) {
	now := time.Now()
	e.mu.Lock()
	d := e.devices[p.SessionID]
	if d == nil || e.finished[p.UploadID] {
		// tusd reports a request's last progress after the upload completed.
		e.mu.Unlock()
		return
	}
	fs := d.file(p.Hash, p.Name, p.Size, now)
	// Events from different requests of one upload can arrive out of order;
	// a tus offset never goes back, so an older, lower one is stale.
	if p.UploadID == fs.uploadID && p.Offset < fs.row.Received {
		e.mu.Unlock()
		return
	}
	fs.uploadID = p.UploadID
	fs.needed = true
	fs.row.Received = p.Offset
	fs.row.Reason = ""
	if p.Offset >= p.Size {
		fs.row.State = FileVerifying
	} else {
		fs.row.State = FileUploading
	}
	fs.row.UpdatedAt = now
	row := fs.row
	info := d.recompute(now)
	e.mu.Unlock()

	e.emit(EventTransferFiles, []FileRow{row})
	e.emit(EventTransferDevice, info)
}

func (e *Engine) uploadDone(r upload.Result) {
	now := time.Now()
	ev := FileEvent{Name: r.Name, Hash: r.Hash, Size: r.Size, Path: r.Path}

	e.mu.Lock()
	e.finished[r.UploadID] = true
	d := e.devices[r.SessionID]
	var row FileRow
	var info Device
	if d != nil {
		fs := d.file(r.Hash, r.Name, r.Size, now)
		fs.needed = true
		fs.row.Received = r.Size
		fs.row.Reason = ""
		switch {
		case r.Outcome == upload.Duplicate && fs.row.State == FileDone:
			// The same content sent again by this phone: it is still stored.
		case r.Outcome == upload.Duplicate:
			fs.row.State, fs.row.Reason = FileSkipped, "電腦上已經有了"
		default:
			fs.row.State, fs.row.Path = FileDone, r.Path
		}
		fs.row.UpdatedAt = now
		row = fs.row
		info = d.recompute(now)
		ev.DeviceID = d.info.ID
	}
	e.mu.Unlock()

	if r.Outcome == upload.Duplicate {
		e.tracker.Skipped(r.SessionID, 1)
		e.emit(EventFileSkipped, ev)
	} else {
		e.tracker.Stored(r.SessionID, r.Size)
		e.emit(EventFileDone, ev)
	}
	if d != nil {
		e.emit(EventTransferFiles, []FileRow{row})
		e.emit(EventTransferDevice, info)
	}
	e.emitStatus()
	e.smartAfterUpload(r)
}

func (e *Engine) uploadFailed(f upload.Failure) {
	now := time.Now()
	ev := FileEvent{Name: f.Name, Hash: f.Hash, Size: f.Size, Reason: failureText(f.Reason)}

	e.mu.Lock()
	e.finished[f.UploadID] = true
	d := e.devices[f.SessionID]
	var row FileRow
	var info Device
	if d != nil {
		fs := d.file(f.Hash, f.Name, f.Size, now)
		fs.needed = true
		fs.row.State, fs.row.Reason, fs.row.Received = FileFailed, ev.Reason, 0
		fs.row.UpdatedAt = now
		row = fs.row
		info = d.recompute(now)
		ev.DeviceID = d.info.ID
	}
	e.mu.Unlock()

	e.tracker.Failed(f.SessionID)
	e.emit(EventFileFailed, ev)
	if d != nil {
		e.emit(EventTransferFiles, []FileRow{row})
		e.emit(EventTransferDevice, info)
	}
	e.emitStatus()
}

// tickSpeeds refreshes the speed of busy devices once a second, so it falls
// back to zero when a phone stops sending (locked screen, lost Wi-Fi).
func (e *Engine) tickSpeeds(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			var updates []Device
			e.mu.Lock()
			for _, d := range e.devices {
				if d.info.Active || d.info.Speed > 0 {
					updates = append(updates, d.recompute(now))
				}
			}
			e.mu.Unlock()
			for _, info := range updates {
				e.emit(EventTransferDevice, info)
			}
		}
	}
}

func (e *Engine) deviceListLocked() []Device {
	list := make([]Device, 0, len(e.devices))
	for _, d := range e.devices {
		list = append(list, d.info)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ConnectedAt.Before(list[j].ConnectedAt) })
	return list
}

// file returns the entry for hash, creating it if needed. Callers hold e.mu.
func (d *deviceState) file(hash, name string, size int64, now time.Time) *fileState {
	if fs, ok := d.files[hash]; ok {
		return fs
	}
	fs := &fileState{row: FileRow{DeviceID: d.info.ID, Hash: hash, Name: name, Size: size, UpdatedAt: now}}
	d.files[hash] = fs
	d.order = append(d.order, hash)
	return fs
}

// recompute derives the device's counts, bytes and speed from its files and
// returns a copy. Callers hold e.mu.
func (d *deviceState) recompute(now time.Time) Device {
	info := &d.info
	info.Total, info.Stored, info.Skipped, info.Failed = len(d.files), 0, 0, 0
	info.Active = false
	info.NeededBytes, info.ReceivedBytes, info.StoredBytes = 0, 0, 0
	for _, fs := range d.files {
		r := fs.row
		switch r.State {
		case FileDone:
			info.Stored++
			info.StoredBytes += r.Size
		case FileSkipped:
			info.Skipped++
		case FileFailed:
			info.Failed++
		case FileWaiting, FileUploading, FileVerifying:
			info.Active = true
		}
		if fs.needed {
			info.NeededBytes += r.Size
			switch r.State {
			case FileDone, FileSkipped, FileVerifying:
				info.ReceivedBytes += r.Size
			case FileUploading:
				info.ReceivedBytes += r.Received
			}
		}
	}

	d.samples = append(d.samples, sample{at: now, bytes: info.ReceivedBytes})
	cut := 0
	for cut < len(d.samples)-1 && now.Sub(d.samples[cut].at) > speedWindow {
		cut++
	}
	d.samples = d.samples[cut:]
	info.Speed = 0
	if first := d.samples[0]; now.Sub(first.at) >= time.Second && info.ReceivedBytes > first.bytes {
		info.Speed = float64(info.ReceivedBytes-first.bytes) / now.Sub(first.at).Seconds()
	}
	return *info
}

func failureText(reason string) string {
	switch reason {
	case "hash mismatch":
		return "內容和手機上的不一致，等手機重傳"
	case "could not save":
		return "電腦存檔失敗"
	case "could not read the upload":
		return "電腦讀取檔案失敗"
	default:
		return reason
	}
}

func shortID(sessionID string) string {
	if len(sessionID) > 12 {
		return sessionID[:12]
	}
	return sessionID
}
