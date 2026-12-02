package core

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/organizer"
	"github.com/XinBow99/DropAnything/internal/settings"
	"github.com/XinBow99/DropAnything/internal/smart"
	"github.com/XinBow99/DropAnything/internal/upload"
)

// Smart sorting runs after a photo is stored, so it can never fail or delay an
// upload: the photo's index record is marked pending, the desktop UI asks for
// the next pending photo (NextSmart), looks at it with the model and reports
// the category (FinishSmart), and the Engine moves the file. Pending photos are
// in the index, so they survive a restart.

// SmartStatus is what the UI needs to show and run smart sorting.
type SmartStatus struct {
	Model   smart.ModelStatus `json:"model"`
	Pending int               `json:"pending"` // photos waiting for the model
	Failed  int               `json:"failed"`  // photos it could not read
}

// SmartJob is a photo to classify.
type SmartJob struct {
	Hash string `json:"hash"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// SmartStatus returns the current state of smart sorting.
func (e *Engine) SmartStatus() SmartStatus {
	st := SmartStatus{Model: e.model.Status()}
	if o := e.out.Load(); o != nil {
		st.Pending = len(o.index.WithSmart(dedup.SmartPending))
		st.Failed = len(o.index.WithSmart(dedup.SmartFailed))
	}
	return st
}

func (e *Engine) emitSmart() { e.emit(EventSmart, e.SmartStatus()) }

// Model is the manager of the model file.
func (e *Engine) Model() *smart.Model { return e.model }

// Labels are the user's own categories.
func (e *Engine) Labels() *smart.Labels { return e.labels }

// RemoveModel deletes the model. Smart sorting needs it, so the app goes back
// to sorting by date.
func (e *Engine) RemoveModel() error {
	if cfg := e.Settings(); cfg.Organize == settings.OrganizeSmart {
		cfg.Organize = settings.OrganizeByDate
		if err := e.SaveSettings(cfg); err != nil {
			return err
		}
	}
	return e.model.Remove()
}

// annotate fills in the smart-sorting fields of a new record.
func (e *Engine) annotate(r *dedup.Record) {
	if e.Settings().Organize != settings.OrganizeSmart {
		return
	}
	r.Category = organizer.RuleCategory(r.Name, r.MIME)
	if organizer.NeedsModel(r.Name, r.MIME) {
		r.Smart = dedup.SmartPending
	}
}

// NextSmart returns the oldest photo waiting for the model, or nil when there
// is nothing to do (also while another organize mode is selected).
func (e *Engine) NextSmart() (*SmartJob, error) {
	o := e.out.Load()
	if o == nil || e.Settings().Organize != settings.OrganizeSmart {
		return nil, nil
	}
	for _, r := range o.index.WithSmart(dedup.SmartPending) {
		if _, err := os.Stat(r.Path); err != nil {
			// Deleted or moved by the user meanwhile: nothing left to sort.
			if err := o.index.Update(r.Hash, func(r *dedup.Record) { r.Smart = "" }); err != nil {
				return nil, err
			}
			continue
		}
		return &SmartJob{Hash: r.Hash, Name: r.Name, Size: r.Size}, nil
	}
	return nil, nil
}

// OpenStored opens a stored file for the model to look at.
func (e *Engine) OpenStored(hash string) (io.ReadCloser, int64, error) {
	o := e.out.Load()
	if o == nil {
		return nil, 0, errors.New("output folder is not available")
	}
	r, ok := o.index.Get(hash)
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	f, err := os.Open(r.Path)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}

// FinishSmart records the model's answer for a photo and moves it. An empty
// category means the model was not sure: the photo stays in its date folder.
// failed means the photo could not be read or classified.
func (e *Engine) FinishSmart(hash, category string, failed bool) error {
	o := e.out.Load()
	if o == nil {
		return errors.New("輸出資料夾無法使用")
	}
	// The category becomes a folder name, so only known ones are accepted. A
	// label deleted while its photo was being classified counts as "not sure".
	if !e.labels.Known(category) {
		category = ""
	}
	var rec dedup.Record
	err := o.uploads.Exclusive(func() error {
		r, ok := o.index.Get(hash)
		if !ok || r.Smart != dedup.SmartPending {
			return nil // already handled
		}
		if failed {
			return o.index.Update(hash, func(r *dedup.Record) { r.Smart = dedup.SmartFailed })
		}
		if category != "" {
			if _, err := organizer.Recategorize(o.index, o.dir, r.Path, category); err != nil {
				// Leave the photo where it is rather than retry forever.
				uerr := o.index.Update(hash, func(r *dedup.Record) { r.Smart = dedup.SmartFailed })
				return errors.Join(fmt.Errorf("搬移照片失敗：%w", err), uerr)
			}
		}
		state := ""
		if category == "" {
			state = dedup.SmartUnsure
		}
		if err := o.index.Update(hash, func(r *dedup.Record) { r.Smart, r.Category = state, category }); err != nil {
			return err
		}
		rec, _ = o.index.Get(hash)
		return nil
	})
	if err != nil {
		e.log.Warn("smart sorting", "err", err)
	}
	if rec.Hash != "" {
		e.updateRowPaths(rec)
	}
	e.emitSmart()
	return err
}

// RetrySmart queues the photos that failed again.
func (e *Engine) RetrySmart() error {
	o := e.out.Load()
	if o == nil {
		return errors.New("輸出資料夾無法使用")
	}
	for _, r := range o.index.WithSmart(dedup.SmartFailed) {
		if err := o.index.Update(r.Hash, func(r *dedup.Record) { r.Smart = dedup.SmartPending }); err != nil {
			return err
		}
	}
	e.emitSmart()
	return nil
}

// updateRowPaths points the transfers screen at a moved file.
func (e *Engine) updateRowPaths(rec dedup.Record) {
	var rows []FileRow
	e.mu.Lock()
	for _, d := range e.devices {
		if fs, ok := d.files[rec.Hash]; ok && fs.row.Path != "" && fs.row.Path != rec.Path {
			fs.row.Path = rec.Path
			rows = append(rows, fs.row)
		}
	}
	e.mu.Unlock()
	if len(rows) > 0 {
		e.emit(EventTransferFiles, rows)
	}
}

// smartAfterUpload tells the UI about a new photo to classify.
func (e *Engine) smartAfterUpload(r upload.Result) {
	if r.Outcome == upload.Stored && e.Settings().Organize == settings.OrganizeSmart {
		e.emitSmart()
	}
}
