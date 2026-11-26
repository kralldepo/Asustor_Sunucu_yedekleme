package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	_ "golang.org/x/crypto/x509roots/fallback" // CA roots when the NAS has none
	_ "time/tzdata"                            // time zones when the NAS has no zoneinfo
)

var version = "1.0.7"

func defaultDataDir() string {
	if d := os.Getenv("APKG_PKG_DIR"); d != "" {
		return filepath.Join(d, "var")
	}
	if st, err := os.Stat("/usr/local/AppCentral/remoterunner"); err == nil && st.IsDir() {
		return "/usr/local/AppCentral/remoterunner/var"
	}
	return "./data"
}

func detectRoots() []string {
	matches, _ := filepath.Glob("/volume[0-9]*")
	var out []string
	for _, m := range matches {
		if m == "/volume0" { // ADM system volume
			continue
		}
		if st, err := os.Stat(m); err == nil && st.IsDir() {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

func main() {
	dataDir := flag.String("data", defaultDataDir(), "veri klasörü (ayarlar, loglar, anahtarlar)")
	listen := flag.String("listen", ":9480", "dinlenecek adres")
	plainHTTP := flag.Bool("http", false, "TLS olmadan HTTP sun (sadece test için)")
	rootsFlag := flag.String("roots", "", "izin verilen hedef kökleri, virgülle (varsayılan: /volume1, /volume2 ...)")
	certFile := flag.String("cert", "/usr/builtin/etc/certificate/ssl.crt", "TLS sertifikası")
	keyFile := flag.String("key", "/usr/builtin/etc/certificate/ssl.key", "TLS anahtarı")
	pemFile := flag.String("pem", "/usr/builtin/etc/certificate/ssl.pem", "TLS sertifika+anahtar (yedek)")
	showVersion := flag.Bool("version", false, "sürümü yazdır")
	uiDir := flag.String("ui-dir", "", "geliştirme: arayüz dosyalarını bu klasörden sun")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatalf("veri klasörü oluşturulamadı: %v", err)
	}
	_ = os.Chmod(*dataDir, 0o700)
	logw, err := newRotatingWriter(filepath.Join(*dataDir, "app.log"), 5<<20)
	if err != nil {
		log.Fatalf("log açılamadı: %v", err)
	}
	var out io.Writer = logw
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		out = io.MultiWriter(logw, os.Stdout)
	}
	lg := log.New(out, "", log.LstdFlags)
	lg.Printf("Remote Runner %s başlıyor (veri: %s)", version, *dataDir)

	var roots []string
	if *rootsFlag != "" {
		for _, r := range strings.Split(*rootsFlag, ",") {
			if r = strings.TrimSpace(r); r != "" {
				abs, err := filepath.Abs(r)
				if err == nil {
					roots = append(roots, filepath.Clean(abs))
				}
			}
		}
	} else {
		roots = detectRoots()
	}
	lg.Printf("hedef kökleri: %v", roots)

	store, err := OpenStore(filepath.Join(*dataDir, "config.json"))
	if err != nil {
		lg.Fatalf("ayarlar okunamadı: %v", err)
	}
	hist, err := OpenHistory(*dataDir)
	if err != nil {
		lg.Fatalf("geçmiş okunamadı: %v", err)
	}
	appKey, err := loadOrCreateAppKey(*dataDir)
	if err != nil {
		lg.Fatalf("uygulama anahtarı: %v", err)
	}
	lg.Printf("uygulama SSH anahtarı: %s", appKey.Fingerprint)

	notifier := NewNotifier(store, lg)
	engine := NewEngine(store, hist, notifier, appKey, *dataDir, roots, lg)
	sched := NewScheduler(store, func(jobID string) {
		if _, err := engine.Trigger(jobID, "schedule"); err != nil && !errors.Is(err, errAlreadyRunning) {
			lg.Printf("zamanlanmış görev başlatılamadı (%s): %v", jobID, err)
		}
	}, lg)
	sched.Reload()
	store.OnChange(sched.Reload)

	health := NewHealth(store, appKey, notifier, lg)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go health.Loop(ctx)
	go func() {
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			if n := hist.Prune(store.Settings().HistoryDays); n > 0 {
				lg.Printf("geçmiş temizlendi: %d kayıt", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	web := &Web{store: store, hist: hist, engine: engine, health: health, notify: notifier, appKey: appKey,
		roots: roots, dataDir: *dataDir, version: version, uiDir: *uiDir, log: lg}
	srv := &http.Server{
		Handler:           web.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		lg.Fatalf("%s dinlenemiyor: %v", *listen, err)
	}
	go func() {
		var serr error
		if *plainHTTP {
			lg.Printf("HTTP dinleniyor: %s (TLS kapalı!)", *listen)
			serr = srv.Serve(ln)
		} else {
			cm := &certManager{certFile: *certFile, keyFile: *keyFile, pemFile: *pemFile, selfDir: filepath.Join(*dataDir, "tls"), log: lg}
			srv.TLSConfig = &tls.Config{GetCertificate: cm.GetCertificate, MinVersion: tls.VersionTLS12}
			lg.Printf("HTTPS dinleniyor: %s", *listen)
			serr = srv.ServeTLS(ln, "", "")
		}
		if serr != nil && !errors.Is(serr, http.ErrServerClosed) {
			lg.Fatalf("web sunucusu: %v", serr)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	s := <-sig
	lg.Printf("sinyal alındı (%v), kapanıyor", s)
	sched.Stop()
	stop()
	shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = srv.Shutdown(shCtx)
	cancel()
	engine.Shutdown(20 * time.Second)
	lg.Printf("durdu")
}
