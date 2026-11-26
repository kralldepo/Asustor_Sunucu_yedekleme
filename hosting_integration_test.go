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

// Runs against test/hosting-sim (see its Dockerfile):
//
//	RR_HOSTSIM=1 go test -race -run HostingSim -v
func TestHostingSimBackup(t *testing.T) {
	if os.Getenv("RR_HOSTSIM") == "" {
		t.Skip("RR_HOSTSIM ayarlı değil")
	}
	dir := t.TempDir()
	vol := filepath.Join(dir, "volume1")
	os.MkdirAll(filepath.Join(vol, "RemoteRunner"), 0o755)
	lg := log.New(io.Discard, "", 0)
	store, err := OpenStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	hist, _ := OpenHistory(dir)
	eng := NewEngine(store, hist, NewNotifier(store, lg), nil, dir, []string{vol}, lg)
	defer eng.Shutdown(10 * time.Second)
	ctx := context.Background()

	base := Hosting{Name: "Test Site", Protocol: "ftpes", Host: "127.0.0.1", Port: 2121, User: "site", Password: "sitepass", RootDir: "",
		DBMethod: "php", SiteURL: "http://127.0.0.1:8088", WebRoot: "public_html", DBHost: "127.0.0.1", DBPort: 3306,
		Databases: []HostingDB{{Name: "wpdb", User: "wpuser", Password: "wppass"}, {Name: "shopdb", User: "wpuser", Password: "wppass"}}}

	// 1) The self-signed FTPS certificate must be refused until it is pinned.
	_, err = openHostFS(ctx, base)
	var ue *UntrustedCertError
	if !errors.As(err, &ue) || ue.Info.Fingerprint == "" {
		t.Fatalf("güvenilmeyen sertifika hatası bekleniyordu: %v", err)
	}
	base.TLSPin = ue.Info.Fingerprint
	fs, err := openHostFS(ctx, base)
	if err != nil {
		t.Fatalf("sabitlenmiş sertifikayla bağlanılamadı: %v", err)
	}
	ents, err := fs.List("/public_html")
	if err != nil {
		t.Fatalf("liste: %v", err)
	}
	hasHT := false
	for _, e := range ents {
		hasHT = hasHT || e.Name == ".htaccess"
	}
	if !hasHT {
		t.Errorf(".htaccess listede yok (gizli dosyalar): %+v", ents)
	}
	fs.Close()

	run := func(name string, h Hosting, files bool) (RunRecord, string) {
		t.Helper()
		h.Name = name
		saved, err := store.UpsertHosting(h)
		if err != nil {
			t.Fatalf("hosting: %v", err)
		}
		job, err := store.UpsertJob(Job{Name: name + " yedek", Kind: "hosting", HostingID: saved.ID, HostingFiles: files, HostingPaths: []string{"/"},
			HostingExclude: []string{"error_log", "/tmp", "/logs", "wp-content/cache"}, HostingDBs: []string{"*"}, ZipLevel: "fast",
			DestDir: filepath.Join(vol, "RemoteRunner", "Hosting", name), DatedFolder: true, KeepRuns: 3, TimeoutMin: 30}, []string{vol})
		if err != nil {
			t.Fatalf("görev: %v", err)
		}
		id, err := eng.Trigger(job.ID, "manual")
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(3 * time.Minute)
		for time.Now().Before(deadline) {
			if _, _, active := eng.ActiveRun(id); !active {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		rec, ok := hist.Get(id)
		if !ok {
			t.Fatalf("%s: kayıt yok", name)
		}
		b, _ := os.ReadFile(hist.LogPath(id))
		return rec, string(b)
	}

	// 2) FTP+TLS files + PHP helper databases.
	rec, logText := run("php", base, true)
	if rec.Status != "success" {
		t.Fatalf("php: %s %s\n%s", rec.Status, rec.Error, logText)
	}
	if !strings.Contains(rec.Error, "okunamadığı için atlandı") {
		t.Errorf("okunamayan dosya uyarısı yok: %q", rec.Error)
	}
	var filesZip string
	var dbZips []string
	for _, f := range rec.Files {
		if strings.Contains(f.Local, "_dosyalar_") {
			filesZip = f.Local
		} else {
			dbZips = append(dbZips, f.Local)
		}
	}
	if filesZip == "" || len(dbZips) != 2 {
		t.Fatalf("arşivler eksik: %+v", rec.Files)
	}
	names := zipNames(t, filesZip)
	for _, want := range []string{"public_html/index.php", "public_html/.htaccess", "public_html/wp-content/uploads/2026/11/video.mp4",
		"public_html/wp-content/uploads/çalışma şğü.txt", "mail/new/1.eml", "public_html/wp-content/plugins/demo/f400.php"} {
		if _, ok := names[want]; !ok {
			t.Errorf("zip'te yok: %s", want)
		}
	}
	for _, not := range []string{"public_html/error_log", "tmp/x", "public_html/wp-content/cache/page/c1.html", "public_html/gizli.txt"} {
		if _, ok := names[not]; ok {
			t.Errorf("hariç tutulması gerekirdi: %s", not)
		}
	}
	if m := names["public_html/wp-content/uploads/2026/11/video.mp4"]; m != zip.Store {
		t.Errorf("mp4 sıkıştırmasız saklanmalı (method %d)", m)
	}
	for _, z := range dbZips {
		sql := readZipEntry(t, z)
		if !strings.Contains(sql, dumpDoneMarker) {
			t.Errorf("%s: döküm tamamlanmamış", z)
		}
		if strings.Contains(z, "_db_wpdb_") {
			checkRestore(t, "php", sql)
		}
	}
	// the helper must be gone from the web root
	fs, _ = openHostFS(ctx, base)
	ents, _ = fs.List("/public_html")
	for _, e := range ents {
		if helperNameRe.MatchString(e.Name) {
			t.Errorf("yardımcı dosya silinmemiş: %s", e.Name)
		}
	}
	fs.Close()
	if !strings.Contains(logText, "Geçici yardımcı silindi") {
		t.Errorf("log'da yardımcı silme satırı yok:\n%s", logText)
	}

	// 3) Remote MySQL from the NAS side (databases only).
	remote := base
	remote.DBMethod, remote.DBHost, remote.DBPort, remote.SiteURL, remote.WebRoot = "remote", "127.0.0.1", 3307, "", ""
	rec, logText = run("remote", remote, false)
	if rec.Status != "success" || len(rec.Files) != 2 {
		t.Fatalf("remote: %s %s\n%s", rec.Status, rec.Error, logText)
	}
	for _, f := range rec.Files {
		if strings.Contains(f.Local, "_db_wpdb_") {
			checkRestore(t, "remote", readZipEntry(t, f.Local))
		}
	}

	// 4) SFTP files + mysqldump over SSH.
	sshH := base
	sshH.Protocol, sshH.Port, sshH.TLSPin, sshH.DBMethod, sshH.DBHost, sshH.DBPort, sshH.SiteURL, sshH.WebRoot = "sftp", 2224, "", "ssh", "127.0.0.1", 3306, "", ""
	rec, logText = run("ssh", sshH, true)
	if rec.Status != "success" {
		t.Fatalf("ssh: %s %s\n%s", rec.Status, rec.Error, logText)
	}
	for _, f := range rec.Files {
		if strings.Contains(f.Local, "_db_wpdb_") {
			checkRestore(t, "ssh", readZipEntry(t, f.Local))
		}
	}

	// 5) Wrong database password: the run fails and says why.
	bad := base
	bad.Databases = []HostingDB{{Name: "wpdb", User: "wpuser", Password: "yanlis"}}
	rec, _ = run("bad", bad, false)
	if rec.Status != "failed" || !strings.Contains(rec.Error, "MySQL") {
		t.Errorf("yanlış parola: %s %q", rec.Status, rec.Error)
	}

	// 6) Pure-FTPd + TLS (the usual cPanel server, with MLSD and a symlink
	// loop) — files and the PHP helper, like a real shared hosting.
	pure := base
	pure.Port = 2122
	rec, logText = run("pure", pure, true)
	if rec.Status != "success" {
		t.Fatalf("pure-ftpd: %s %s\n%s", rec.Status, rec.Error, logText)
	}
	if !strings.Contains(logText, "Listeleme bitti") || !strings.Contains(logText, "hızlı mod") {
		t.Errorf("listeleme logu eksik:\n%s", logText)
	}
	for _, f := range rec.Files {
		if strings.Contains(f.Local, "_dosyalar_") {
			names := zipNames(t, f.Local)
			if _, ok := names["public_html/wp-content/uploads/2025/12/resim.jpg"]; !ok {
				t.Errorf("pure-ftpd zip'inde derin klasör yok (%d girdi)", len(names))
			}
			for n := range names {
				if strings.Contains(n, "geri/") {
					t.Errorf("kısayol döngüsü izlenmiş: %s", n)
					break
				}
			}
		}
	}
}

func zipNames(t *testing.T, p string) map[string]uint16 {
	t.Helper()
	zr, err := zip.OpenReader(p)
	if err != nil {
		t.Fatalf("zip açılamadı: %v", err)
	}
	defer zr.Close()
	out := map[string]uint16{}
	for _, f := range zr.File {
		out[f.Name] = f.Method
	}
	return out
}

func readZipEntry(t *testing.T, p string) string {
	t.Helper()
	zr, err := zip.OpenReader(p)
	if err != nil {
		t.Fatalf("zip açılamadı: %v", err)
	}
	defer zr.Close()
	if len(zr.File) != 1 {
		t.Fatalf("%s: tek dosya bekleniyordu", p)
	}
	rc, _ := zr.File[0].Open()
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

// checkRestore imports the dump into a fresh database in the simulator and
// compares it with the original.
func checkRestore(t *testing.T, label, sql string) {
	t.Helper()
	sh := func(stdin string, args ...string) string {
		cmd := exec.Command("docker", append([]string{"exec", "-i", "rr-hostsim"}, args...)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	sh("", "mariadb", "-e", "DROP DATABASE IF EXISTS restore_wpdb; CREATE DATABASE restore_wpdb CHARACTER SET utf8mb4")
	sh(sql, "mariadb", "restore_wpdb")
	q := func(db string) string {
		return sh("", "mariadb", "-N", "-B", db, "-e",
			"SELECT COUNT(*), SUM(CRC32(CONCAT_WS('|', ID, post_title, post_content, post_date, price, ratio, HEX(flags), HEX(thumb), meta, title_len))) FROM wp_posts;"+
				" SELECT GROUP_CONCAT(msg ORDER BY id) FROM wp_log; SELECT COUNT(*) FROM v_recent;"+
				" SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE();"+
				" SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE();")
	}
	orig, restored := q("wpdb"), q("restore_wpdb")
	if orig != restored {
		os.WriteFile(filepath.Join(os.TempDir(), "rr-restore-"+label+".sql"), []byte(sql), 0o644)
		t.Errorf("%s: geri yüklenen veritabanı farklı:\norijinal: %s\ngeri yüklenen: %s", label, orig, restored)
	}
}
