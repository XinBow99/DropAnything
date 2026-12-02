// Command dropanything-poc is the phase-1 proof of concept: a plain CLI (no
// Wails) that serves the phone web page on the LAN and prints a QR code to the
// terminal. Upload, resume and dedup are added in the following steps.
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
	"syscall"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/XinBow99/DropAnything/internal/fsutil"
	"github.com/XinBow99/DropAnything/internal/netif"
	"github.com/XinBow99/DropAnything/internal/server"
	"github.com/XinBow99/DropAnything/mobile"
)

type options struct {
	out      string
	port     int
	iface    string
	qrInvert bool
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
	flag.Parse()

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

	url := fmt.Sprintf("http://%s/m/", net.JoinHostPort(chosen.IP.String(), strconv.Itoa(opt.port)))
	printInterfaces(ifaces, chosen)
	if err := printQR(url, opt.qrInvert); err != nil {
		ln.Close()
		return err
	}
	fmt.Printf("\nOutput folder: %s\nOpen on your phone: %s\nPress Ctrl+C to stop.\n", out, url)

	srv := &http.Server{
		Handler: server.New(server.Config{Mobile: mobile.Dist()}),
		// No ReadTimeout/WriteTimeout: large uploads legitimately take minutes.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

func printQR(url string, invert bool) error {
	qr, err := qrcode.New(url, qrcode.Medium)
	if err != nil {
		return fmt.Errorf("make QR code: %w", err)
	}
	fmt.Print(qr.ToSmallString(invert))
	return nil
}
