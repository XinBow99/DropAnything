// Command dropanything-poc is the phase-1 proof of concept: a plain CLI (no
// Wails) that serves the phone web page on the LAN and prints a QR code with a
// one-time token to the terminal, and stores uploaded files in --out after
// verifying their hash and skipping content it already has.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/XinBow99/DropAnything/internal/auth"
	"github.com/XinBow99/DropAnything/internal/dedup"
	"github.com/XinBow99/DropAnything/internal/fsutil"
	"github.com/XinBow99/DropAnything/internal/netif"
	"github.com/XinBow99/DropAnything/internal/progress"
	"github.com/XinBow99/DropAnything/internal/server"
	"github.com/XinBow99/DropAnything/internal/upload"
	"github.com/XinBow99/DropAnything/mobile"
)

// version is set at build time: go build -ldflags "-X main.version=v1.2.3".
var version = "dev"

type options struct {
	out         string
	port        int
	iface       string
	qrInvert    bool
	showVersion bool
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	var opt options
	flag.StringVar(&opt.out, "out", "", "output folder for received files (required, must exist)")
	flag.IntVar(&opt.port, "port", 8765, "TCP port to listen on")
	flag.StringVar(&opt.iface, "iface", "", "interface name or IP to put in the QR code (default: best guess)")
	flag.BoolVar(&opt.qrInvert, "qr-invert", false, "invert QR colours (use on light-background terminals)")
	flag.BoolVar(&opt.showVersion, "version", false, "print the version and exit")
	flag.Parse()

	if opt.showVersion {
		fmt.Println("dropanything-poc", version)
		return nil
	}
	if opt.out == "" {
		flag.Usage()
		return errors.New("--out is required")
	}
	out, err := filepath.Abs(opt.out)
	if err != nil {
		return fmt.Errorf("resolve --out: %w", err)
	}
	if err := fsutil.CheckWritableDir(out); err != nil {
		return err
	}

	ifaces, err := netif.List()
	if err != nil {
		return err
	}
	chosen, err := netif.Pick(ifaces, opt.iface)
	if err != nil {
		printInterfaces(ifaces, netif.Interface{})
		return err
	}

	// Listen before printing the QR so a busy port fails loudly and early.
	// Bind all interfaces: the phone may arrive via Wi-Fi, hotspot or USB.
	ln, err := net.Listen("tcp", net.JoinHostPort("0.0.0.0", strconv.Itoa(opt.port)))
	if err != nil {
		return fmt.Errorf("listen on port %d (try --port): %w", opt.port, err)
	}

	base := fmt.Sprintf("http://%s/m/", net.JoinHostPort(chosen.IP.String(), strconv.Itoa(opt.port)))
	printInterfaces(ifaces, chosen)
	fmt.Printf("Output folder: %s\n", out)

	term := &terminal{base: base, invert: opt.qrInvert}
	index, err := dedup.OpenJSONL(filepath.Join(out, ".dropanything", "index.jsonl"))
	if err != nil {
		ln.Close()
		return err
	}
	defer index.Close()
	fmt.Printf("Known files: %d\n", index.Len())

	tracker := &progress.Tracker{}
	uploads, err := upload.New(upload.Config{
		OutDir: out,
		Store:  index,
		OnDone: func(r upload.Result) {
			if r.Outcome == upload.Duplicate {
				tracker.Skipped(r.SessionID, 1)
			} else {
				tracker.Stored(r.SessionID, r.Size)
			}
			term.uploadDone(r)
		},
		OnFailed: func(f upload.Failure) {
			tracker.Failed(f.SessionID)
			term.uploadFailed(f)
		},
	})
	if err != nil {
		ln.Close()
		return err
	}
	authMgr := auth.New(auth.Options{OnRotate: term.showQR})
	tok, exp := authMgr.Token()
	term.showQR(tok, exp)

	srv := &http.Server{
		Handler: server.New(server.Config{
			Mobile:    mobile.Dist(),
			Auth:      authMgr,
			OnConnect: term.deviceConnected,
			Files:     uploads.Handler(),
			Index:     index,
			Progress:  tracker,
		}),
		// No ReadTimeout/WriteTimeout: large uploads legitimately take minutes.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go authMgr.Run(ctx)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return fmt.Errorf("server stopped: %w", err)
	case <-ctx.Done():
	}
	fmt.Println("\nShutting down…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func printInterfaces(list []netif.Interface, chosen netif.Interface) {
	fmt.Println("Network interfaces (pick another with --iface):")
	for _, i := range list {
		mark := "  "
		if i == chosen {
			mark = "▶ "
		}
		fmt.Printf("%s%-16s %-9s %s", mark, i.IP, i.Kind, i.Name)
		if i.Description != "" {
			fmt.Printf("  [%s]", i.Description)
		}
		fmt.Println()
	}
	fmt.Println()
}

// terminal serialises output: token rotations and connections arrive from
// different goroutines.
type terminal struct {
	mu     sync.Mutex
	base   string
	invert bool
}

func (t *terminal) showQR(token string, expires time.Time) {
	url := t.base + "?t=" + token
	qr, err := qrcode.New(url, qrcode.Medium)
	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: make QR code:", err)
		return
	}
	fmt.Println()
	fmt.Print(qr.ToSmallString(t.invert))
	fmt.Printf("Scan with your phone, or open: %s\n", url)
	fmt.Printf("This QR code works once and expires at %s. Press Ctrl+C to stop.\n", expires.Format("15:04:05"))
}

func (t *terminal) deviceConnected(s auth.Session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Printf("\n[%s] Device connected: %s (the QR code above is for the next device)\n", s.CreatedAt.Format("15:04:05"), s.Device)
}

func (t *terminal) uploadDone(r upload.Result) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now().Format("15:04:05")
	if r.Outcome == upload.Duplicate {
		fmt.Printf("[%s] Skipped from %s: %s (already on this computer)\n", now, r.Device, r.Name)
		return
	}
	fmt.Printf("[%s] Received from %s: %s (%s, verified)\n", now, r.Device, r.Path, humanBytes(r.Size))
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func (t *terminal) uploadFailed(f upload.Failure) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Printf("[%s] FAILED from %s: %s (%s)\n", time.Now().Format("15:04:05"), f.Device, f.Name, f.Reason)
}
