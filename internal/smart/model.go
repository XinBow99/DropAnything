package smart

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Source says where the model comes from and what it must be.
type Source struct {
	URL    string
	Size   int64
	SHA256 string
}

// EmbeddingGemma is EmbeddingGemma 2 Text Vision 440M (Apache-2.0), pinned to
// one revision.
var EmbeddingGemma = Source{
	URL: "https://huggingface.co/litert-community/embeddinggemma-2-text-vision-440m-litert-lm" +
		"/resolve/538e6574db281b4fe17993a3212f10c73bd678c6/embeddinggemma-2-text-vision-440m.litertlm",
	Size:   387710976,
	SHA256: "92dcbea108899e5d6e30d919b0744f90d9967e80c67a4ab5503ac16d54f62eb0",
}

// Model states.
const (
	ModelNone        = "none"
	ModelDownloading = "downloading"
	ModelReady       = "ready"
	ModelFailed      = "failed"
)

// ModelStatus is what the UI shows.
type ModelStatus struct {
	State    string `json:"state"`
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
	Error    string `json:"error,omitempty"`
}

// stallTimeout aborts a download that receives nothing for this long.
const stallTimeout = 60 * time.Second

var errInterrupted = errors.New("下載中斷，重試會從中斷的地方繼續")

// Model manages the model file in a folder. It only downloads after Start.
type Model struct {
	dir      string
	src      Source
	onChange func()
	log      *slog.Logger

	mu     sync.Mutex
	status ModelStatus
	cancel context.CancelFunc
	done   chan struct{} // closed when the last started download returned
}

// NewModel looks for the model in dir. onChange is called after every status
// change (about four times a second while downloading).
func NewModel(dir string, src Source, onChange func(), log *slog.Logger) *Model {
	m := &Model{dir: dir, src: src, onChange: onChange, log: log}
	m.status = ModelStatus{State: ModelNone, Total: src.Size}
	// The content was verified when the download finished. The file name
	// carries the hash, so a newer app never loads an older model.
	if st, err := os.Stat(m.Path()); err == nil && st.Size() == src.Size {
		m.status.State, m.status.Received = ModelReady, src.Size
	} else {
		m.status.Received = m.partial()
	}
	return m
}

// Path is where the verified model is while the state is ModelReady.
func (m *Model) Path() string {
	return filepath.Join(m.dir, "embeddinggemma-2-"+m.src.SHA256[:12]+".litertlm")
}

func (m *Model) partPath() string { return m.Path() + ".part" }

// partial is how many bytes an unfinished download left.
func (m *Model) partial() int64 {
	st, err := os.Stat(m.partPath())
	if err != nil {
		return 0
	}
	return min(st.Size(), m.src.Size)
}

// Status returns the current status.
func (m *Model) Status() ModelStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Model) setStatus(s ModelStatus) {
	m.mu.Lock()
	m.status = s
	m.mu.Unlock()
	m.onChange()
}

// Start downloads the model in the background, continuing a partial download.
func (m *Model) Start() {
	m.mu.Lock()
	if m.status.State == ModelDownloading || m.status.State == ModelReady {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.cancel, m.done = cancel, done
	m.status = ModelStatus{State: ModelDownloading, Received: m.status.Received, Total: m.src.Size}
	m.mu.Unlock()
	m.onChange()

	go func() {
		defer close(done)
		defer cancel()
		err := m.download(ctx)
		switch {
		case err == nil:
			m.setStatus(ModelStatus{State: ModelReady, Received: m.src.Size, Total: m.src.Size})
		case ctx.Err() != nil: // cancelled by the user
			m.setStatus(ModelStatus{State: ModelNone, Received: m.partial(), Total: m.src.Size})
		default:
			m.log.Warn("model download", "err", err)
			m.setStatus(ModelStatus{State: ModelFailed, Received: m.partial(), Total: m.src.Size, Error: err.Error()})
		}
	}()
}

// Cancel stops a running download and waits for it. What arrived is kept.
func (m *Model) Cancel() {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// Remove deletes the model and any partial download.
func (m *Model) Remove() error {
	m.Cancel()
	for _, p := range []string{m.Path(), m.partPath()} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("刪不掉模型檔案：%w", err)
		}
	}
	m.setStatus(ModelStatus{State: ModelNone, Total: m.src.Size})
	return nil
}

func (m *Model) download(ctx context.Context) error {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return fmt.Errorf("建立模型資料夾失敗：%w", err)
	}
	f, err := os.OpenFile(m.partPath(), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("無法寫入模型檔案：%w", err)
	}
	defer f.Close()

	// Hash what is already there, so a resumed download is verified whole.
	h := sha256.New()
	have, err := io.Copy(h, f)
	if err != nil {
		return fmt.Errorf("讀取已下載的部分失敗：%w", err)
	}
	if have < m.src.Size {
		res, stop, err := m.request(ctx, have)
		if err != nil {
			return err
		}
		defer stop()
		defer res.Body.Close()
		if res.StatusCode == http.StatusOK && have > 0 {
			// The server ignored the range and sends everything again.
			if err := f.Truncate(0); err != nil {
				return fmt.Errorf("無法重新下載：%w", err)
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return fmt.Errorf("無法重新下載：%w", err)
			}
			h.Reset()
			have = 0
		}
		if have, err = m.receive(io.MultiWriter(f, h), res.Body, have); err != nil {
			return err
		}
	}

	if have != m.src.Size || hex.EncodeToString(h.Sum(nil)) != m.src.SHA256 {
		f.Truncate(0) // start over next time
		return errors.New("下載的模型沒有通過驗證，請重試")
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("寫入模型檔案失敗：%w", err)
	}
	if err := os.Rename(m.partPath(), m.Path()); err != nil {
		return fmt.Errorf("存不了模型檔案：%w", err)
	}
	return nil
}

// request asks for the model from byte `from` on. Reading the body aborts when
// nothing arrives for stallTimeout; stop releases that timer.
func (m *Model) request(ctx context.Context, from int64) (*http.Response, func(), error) {
	ctx, abort := context.WithCancel(ctx)
	stall := time.AfterFunc(stallTimeout, abort)
	stop := func() { stall.Stop(); abort() }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.src.URL, nil)
	if err != nil {
		stop()
		return nil, nil, err
	}
	if from > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		stop()
		return nil, nil, fmt.Errorf("連不上下載伺服器，請檢查網路後重試")
	}
	if res.StatusCode != http.StatusOK && (res.StatusCode != http.StatusPartialContent || from == 0) {
		res.Body.Close()
		stop()
		return nil, nil, fmt.Errorf("下載伺服器回應 %s，請稍後重試", res.Status)
	}
	res.Body = &stallReader{ReadCloser: res.Body, timer: stall}
	return res, stop, nil
}

// stallReader postpones the stall timer whenever data arrives.
type stallReader struct {
	io.ReadCloser
	timer *time.Timer
}

func (r *stallReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		r.timer.Reset(stallTimeout)
	}
	return n, err
}

// receive copies body to w, reporting progress, and returns the total size.
func (m *Model) receive(w io.Writer, body io.Reader, have int64) (int64, error) {
	buf := make([]byte, 256<<10)
	last := time.Now()
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			have += int64(n)
			if have > m.src.Size {
				return have, nil // the caller rejects the wrong size
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return have, fmt.Errorf("寫入模型檔案失敗（磁碟可能滿了）：%w", err)
			}
			if time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				m.setStatus(ModelStatus{State: ModelDownloading, Received: have, Total: m.src.Size})
			}
		}
		switch {
		case rerr == io.EOF && have == m.src.Size:
			return have, nil
		case rerr != nil:
			return have, errInterrupted
		}
	}
}
