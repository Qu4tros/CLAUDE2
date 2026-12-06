// StreamDesk turns a phone into a touch button panel for this computer.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"streamdesk/internal/actions"
	"streamdesk/internal/deck"
	"streamdesk/internal/input"
	"streamdesk/internal/server"
	"streamdesk/web"
)

var version = "1.0.0"

func main() {
	port := flag.Int("port", 8765, "dinlenecek port")
	cfgPath := flag.String("config", "", "ayar dosyası (varsayılan: kullanıcı ayar klasöründe StreamDesk/config.json)")
	dryRun := flag.Bool("dry-run", false, "eylemleri uygulamadan yalnızca ekrana yaz (deneme için)")
	noBrowser := flag.Bool("no-browser", false, "açılışta tarayıcıyı açma")
	showVersion := flag.Bool("version", false, "sürümü yaz ve çık")
	flag.Parse()
	if *showVersion {
		fmt.Println("StreamDesk", version)
		return
	}

	prepareConsole()
	// Log through a channel so a slow or paused console never delays a button press.
	logs := make(chan string, 256)
	go func() {
		for line := range logs {
			fmt.Println(line)
		}
	}()
	logf := func(format string, args ...any) {
		select {
		case logs <- time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...):
		default:
		}
	}

	path := *cfgPath
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			fatal("Ayar klasörü bulunamadı: %v", err)
		}
		path = filepath.Join(dir, "StreamDesk", "config.json")
	}
	store, warning, err := deck.Open(path, runtime.GOOS)
	if err != nil {
		fatal("Ayar dosyası açılamadı (%s): %v", path, err)
	}
	if warning != "" {
		logf("Uyarı: %s", warning)
	}

	drv := input.New(*dryRun, logf)
	srv := server.New(server.Options{
		Port: *port, Version: version, Store: store, Runner: actions.NewRunner(drv),
		Web: web.Files, Logf: logf, TrustLoopback: true,
	})
	localURL := fmt.Sprintf("http://localhost:%d/", *port)

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		if alreadyRunning(*port) {
			fmt.Println("StreamDesk zaten çalışıyor; düzenleyici açılıyor.")
			_ = drv.Open(localURL, "")
			return
		}
		fatal("%d portu açılamadı: %v\nBaşka bir port deneyin: streamdesk -port %d", *port, err, *port+1)
	}
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fatal("Sunucu durdu: %v", err)
		}
	}()

	printBanner(srv, *port, *dryRun)
	if !*noBrowser && len(store.Devices()) == 0 {
		if err := drv.Open(localURL, ""); err != nil {
			logf("Tarayıcı açılamadı: %v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	<-ctx.Done()
	stop()
	fmt.Println("\nKapatılıyor…")
	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = hs.Shutdown(sctx)
}

func printBanner(srv *server.Server, port int, dryRun bool) {
	ips := server.LANIPs()
	pin := srv.PIN()
	pairURL := fmt.Sprintf("http://%s/?pin=%s", net.JoinHostPort(ips[0], fmt.Sprint(port)), pin)
	fmt.Printf("\n  StreamDesk %s · Kesit Cloud\n", version)
	if dryRun {
		fmt.Println("  DENEME MODU: eylemler uygulanmaz, yalnızca ekrana yazılır.")
	}
	fmt.Println("\n  Telefonun kamerasıyla bu QR kodu okut (telefon ve bilgisayar aynı Wi-Fi'da olmalı):")
	if qr, err := server.QRText(pairURL); err == nil {
		for _, line := range strings.Split(strings.TrimRight(qr, "\n"), "\n") {
			fmt.Println("  " + line)
		}
	}
	fmt.Println("  Adres :", pairURL)
	fmt.Println("  PIN   :", pin)
	if len(ips) > 1 {
		fmt.Println("  Diğer adresler:", strings.Join(ips[1:], ", "))
	}
	fmt.Printf("  Düzenleyici (bu bilgisayarda): http://localhost:%d\n", port)
	fmt.Println("  Kapatmak için bu pencereyi kapatın ya da Ctrl+C'ye basın.")
	fmt.Println()
}

// alreadyRunning reports whether StreamDesk already answers on port.
func alreadyRunning(port int) bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var h struct{ App string }
	return json.NewDecoder(resp.Body).Decode(&h) == nil && h.App == "streamdesk"
}

// fatal prints an error and exits. On Windows it waits for Enter first, so a
// double-clicked console window does not vanish before the error can be read.
func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "\nHATA: "+format+"\n", args...)
	if runtime.GOOS == "windows" {
		fmt.Fprintln(os.Stderr, "Kapatmak için Enter'a basın…")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(1)
}
