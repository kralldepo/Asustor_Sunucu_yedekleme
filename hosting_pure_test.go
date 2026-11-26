package main

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Pure-FTPd (the usual cPanel server) with explicit TLS: listing must finish
// and must not loop through symlinked folders.
//
//	RR_HOSTSIM=1 go test -race -run HostingSimPure -v
func TestHostingSimPureFTPdListing(t *testing.T) {
	if os.Getenv("RR_HOSTSIM") == "" {
		t.Skip("RR_HOSTSIM ayarlı değil")
	}
	h := Hosting{Name: "pure", Protocol: "ftpes", Host: "127.0.0.1", Port: 2122, User: "site", Password: "sitepass"}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err := openHostFS(ctx, h)
	var ue *UntrustedCertError
	if !errors.As(err, &ue) {
		t.Fatalf("sertifika hatası bekleniyordu: %v", err)
	}
	h.TLSPin = ue.Info.Fingerprint
	fs, err := openHostFS(ctx, h)
	if err != nil {
		t.Fatalf("bağlantı: %v", err)
	}
	defer fs.Close()
	t.Logf("giriş klasörü %s", fs.Home())
	start := time.Now()
	done := make(chan struct{})
	var files []hostFile
	var st listStats
	go func() {
		defer close(done)
		files, st, err = listHostingFiles(ctx, fs, 3, fs.Home(), []string{"/public_html"}, newExcluder(nil), nil, nil)
	}()
	select {
	case <-done:
	case <-time.After(90 * time.Second):
		t.Fatalf("listeleme 90 sn'de bitmedi (takıldı)")
	}
	if err != nil {
		t.Fatalf("liste: %v", err)
	}
	t.Logf("%d dosya, %d kısayol, %d hata, %s", len(files), st.links, len(st.errs), time.Since(start))
	for _, f := range files {
		if len(f.Rel) > 200 {
			t.Fatalf("döngü: %s", f.Rel)
		}
	}
}

// Fast mode (PHP helper lists and packs the files) must produce the same
// archive as FTP; a second run copies unchanged files from the previous zip
// and only downloads what changed.
//
//	RR_HOSTSIM=1 go test -race -run HostingSimFast -v
func TestHostingSimFastAndReuse(t *testing.T) {
	if os.Getenv("RR_HOSTSIM") == "" {
		t.Skip("RR_HOSTSIM ayarlı değil")
	}
	dir := t.TempDir()
	vol := filepath.Join(dir, "volume1")
	os.MkdirAll(filepath.Join(vol, "RemoteRunner"), 0o755)
	lg := log.New(io.Discard, "", 0)
	store, _ := OpenStore(filepath.Join(dir, "config.json"))
	hist, _ := OpenHistory(dir)
	eng := NewEngine(store, hist, NewNotifier(store, lg), nil, dir, []string{vol}, lg)
	defer eng.Shutdown(10 * time.Second)
	sh := func(cmd string) {
		if out, err := exec.Command("docker", "exec", "rr-hostsim", "sh", "-c", cmd).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", cmd, err, out)
		}
	}
	sh("rm -f /home/site/public_html/yeni.txt; echo '<?php echo 1;' > /home/site/public_html/index.php; chown site:site /home/site/public_html/index.php")

	h := Hosting{Name: "Hizli", Protocol: "ftpes", Host: "127.0.0.1", Port: 2122, User: "site", Password: "sitepass",
		SiteURL: "http://127.0.0.1:8088", WebRoot: "public_html", DBMethod: "php", DBHost: "127.0.0.1",
		Databases: []HostingDB{{Name: "wpdb", User: "wpuser", Password: "wppass"}}}
	if _, err := openHostFS(context.Background(), h); err != nil {
		var ue *UntrustedCertError
		if !errors.As(err, &ue) {
			t.Fatal(err)
		}
		h.TLSPin = ue.Info.Fingerprint
	}
	saved, err := store.UpsertHosting(h)
	if err != nil {
		t.Fatal(err)
	}
	ftpOnly := h
	ftpOnly.Name, ftpOnly.FTPOnlyFiles = "FTP", true
	savedFTP, err := store.UpsertHosting(ftpOnly)
	if err != nil {
		t.Fatal(err)
	}
	newJob := func(name, hid string) Job {
		j, err := store.UpsertJob(Job{Name: name, Kind: "hosting", HostingID: hid, HostingFiles: true, HostingPaths: []string{"/"},
			HostingExclude: []string{"/tmp", "/logs", "wp-content/cache"}, HostingDBs: []string{"*"}, ZipLevel: "fast",
			DestDir: filepath.Join(vol, "RemoteRunner", "Hosting", name), DatedFolder: true, KeepRuns: 5, TimeoutMin: 30}, []string{vol})
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	run := func(j Job) (RunRecord, string, string) {
		t.Helper()
		time.Sleep(1100 * time.Millisecond) // dated folders are per second
		id, err := eng.Trigger(j.ID, "manual")
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 900; i++ {
			if _, _, active := eng.ActiveRun(id); !active {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		rec, _ := hist.Get(id)
		b, _ := os.ReadFile(hist.LogPath(id))
		zipPath := ""
		for _, f := range rec.Files {
			if strings.Contains(f.Local, "_dosyalar_") {
				zipPath = f.Local
			}
		}
		if rec.Status != "success" || zipPath == "" {
			t.Fatalf("%s: %s %s\n%s", j.Name, rec.Status, rec.Error, b)
		}
		return rec, string(b), zipPath
	}
	entries := func(p string) map[string]uint32 {
		zr, err := zip.OpenReader(p)
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		m := map[string]uint32{}
		for _, f := range zr.File {
			m[f.Name] = f.CRC32
		}
		return m
	}

	fastJob := newJob("Hizli", saved.ID)
	_, log1, zip1 := run(fastJob)
	for _, want := range []string{"hızlı mod", "PHP yardımcısıyla indirildi", "Veritabanı yedeklendi", "Geçici yardımcı silindi"} {
		if !strings.Contains(log1, want) {
			t.Errorf("1. çalıştırma logunda %q yok:\n%s", want, log1)
		}
	}
	_, logFTP, zipFTP := run(newJob("FTP", savedFTP.ID))
	if strings.Contains(logFTP, "hızlı mod") || !strings.Contains(logFTP, "6 bağlantı") {
		t.Errorf("FTP modunda PHP kullanılmamalı:\n%s", logFTP)
	}
	a, b := entries(zip1), entries(zipFTP)
	if len(a) != len(b) {
		t.Errorf("hızlı mod %d, FTP %d dosya", len(a), len(b))
	}
	for n, crc := range b {
		if a[n] != crc {
			t.Errorf("fark: %s", n)
			break
		}
	}

	// Second run: everything comes from the previous zip.
	_, log2, zip2 := run(fastJob)
	// (gizli.txt is unreadable on the server: it is always tried, never stored)
	if !strings.Contains(log2, "değişmemiş, oradan kopyalanıyor; 1 yeni/değişen") || strings.Contains(log2, "PHP yardımcısıyla indirildi") {
		t.Errorf("2. çalıştırmada her şey önceki yedekten gelmeliydi:\n%s", log2)
	}
	c := entries(zip2)
	for n, crc := range a {
		if c[n] != crc {
			t.Errorf("kopyalanan arşiv farklı: %s", n)
			break
		}
	}

	// Third run after a change and a new file: only those are downloaded.
	sh("sleep 1; echo '<?php echo 2;' > /home/site/public_html/index.php; echo yeni > /home/site/public_html/yeni.txt; chown site:site /home/site/public_html/index.php /home/site/public_html/yeni.txt")
	_, log3, zip3 := run(fastJob)
	if !strings.Contains(log3, "3 yeni/değişen dosya indirilecek") || !strings.Contains(log3, "PHP yardımcısıyla indirildi: 2 dosya") {
		t.Errorf("3. çalıştırmada 2 dosya inmeliydi:\n%s", log3)
	}
	d := entries(zip3)
	if _, ok := d["public_html/yeni.txt"]; !ok || d["public_html/index.php"] == a["public_html/index.php"] {
		t.Errorf("değişiklikler arşive girmedi")
	}
}
