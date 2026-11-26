package main

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Integration test against a real SSH server. Run with:
//
//	RR_IT_ADDR=127.0.0.1:2222 RR_IT_USER=root RR_IT_PASS=... go test -race -run Integration
func TestIntegrationEngine(t *testing.T) {
	addr := os.Getenv("RR_IT_ADDR")
	if addr == "" {
		t.Skip("RR_IT_ADDR ayarlı değil")
	}
	host, port := addr, 22
	if i := strings.LastIndex(addr, ":"); i > 0 {
		host = addr[:i]
		port = atoiOr(addr[i+1:], 22)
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
	key, err := loadOrCreateAppKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	notifier := NewNotifier(store, lg)
	roots := []string{vol}
	eng := NewEngine(store, hist, notifier, key, dir, roots, lg)
	srv, err := store.UpsertServer(Server{Name: "it", Host: host, Port: port, User: envOr("RR_IT_USER", "root"), AuthType: "password", Password: os.Getenv("RR_IT_PASS")})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name, body string, extra func(*Job)) Job {
		j := Job{Name: name, ServerID: srv.ID, ScriptMode: "inline", Interpreter: "sh", ScriptBody: body,
			CollectOutputDir: true, UseMarkers: true, DestDir: filepath.Join(vol, "RemoteRunner", name), DatedFolder: true, FileFilter: "run"}
		if extra != nil {
			extra(&j)
		}
		saved, err := store.UpsertJob(j, roots)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	wait := func(runID string) RunRecord {
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			if _, _, active := eng.ActiveRun(runID); !active {
				if r, ok := hist.Get(runID); ok {
					return r
				}
			}
			eng.Active() // exercise concurrent readers
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("çalıştırma bitmedi: %s", runID)
		return RunRecord{}
	}

	// A temp dir left behind 10 days ago must be cleaned by the next run.
	sshRun := func(cmd string) string {
		cur, _ := store.Server(srv.ID)
		c, hk, err := dialSSH(context.Background(), DialOptions{Server: cur, AppKey: key})
		if err != nil {
			t.Fatalf("ssh: %v", err)
		}
		defer c.Close()
		if hk != nil && hk.New {
			store.SetHostKey(srv.ID, hk.Line)
		}
		out, _, _, err := runShort(context.Background(), c, "sh -c "+shQuote(cmd), nil, 30*time.Second)
		if err != nil {
			t.Fatalf("komut: %v", err)
		}
		return strings.TrimSpace(out)
	}
	old := time.Now().AddDate(0, 0, -10).Format("2006-01-02 15:04:05")
	sshRun("rm -rf /tmp/remoterunner.*; mkdir -p /tmp/remoterunner.ESKI01/out && echo x > /tmp/remoterunner.ESKI01/out/kalan.zip && touch -d '" + old + "' /tmp/remoterunner.ESKI01")

	good := mk("iyi", "mkdir -p \"$OUTPUT_DIR/alt\" /tmp/rr-it-desen\nhead -c 3000000 /dev/urandom > \"$OUTPUT_DIR/alt/a.bin\"\necho merhaba > \"$OUTPUT_DIR/b.txt\"\necho desen > \"/tmp/rr-it-desen/kayıt $RR_RUN_ID.mp3\"\necho NAS_FETCH:/etc/hostname\n",
		func(j *Job) { j.Patterns = []string{"/tmp/rr-it-desen"}; j.SkipDownloaded = true })
	bad := mk("kotu", "echo hata >&2\nexit 7\n", nil)
	slow := mk("yavas", "sleep 100\n", nil)

	// Run three jobs concurrently (maxConcurrent=2 → one waits in the queue).
	r1, err := eng.Trigger(good.ID, "manual")
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := eng.Trigger(bad.ID, "manual")
	r3, _ := eng.Trigger(slow.ID, "manual")
	if _, err := eng.Trigger(good.ID, "manual"); err != errAlreadyRunning {
		t.Errorf("ikinci tetikleme reddedilmeliydi: %v", err)
	}

	rec := wait(r1)
	if rec.Status != "success" || len(rec.Files) != 4 {
		t.Fatalf("iyi görev: %s %s dosya=%d", rec.Status, rec.Error, len(rec.Files))
	}
	st, err := os.Stat(filepath.Join(rec.DestPath, "alt", "a.bin"))
	if err != nil || st.Size() != 3000000 {
		t.Errorf("a.bin: %v %v", err, st)
	}
	if m, _ := filepath.Glob(filepath.Join(rec.DestPath, "rr-it-desen", "kayıt *.mp3")); len(m) != 1 {
		t.Errorf("desen dosyası (find/SFTP) indirilmedi: %v", m)
	}
	if _, err := os.Stat(filepath.Join(rec.DestPath, "hostname")); err != nil {
		t.Errorf("NAS_FETCH dosyası yok: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(rec.DestPath, "*.rrpart")); len(matches) != 0 {
		t.Errorf("yarım dosya kaldı: %v", matches)
	}

	rec2 := wait(r2)
	if rec2.Status != "failed" || rec2.ExitCode == nil || *rec2.ExitCode != 7 {
		t.Errorf("kötü görev: %+v", rec2)
	}

	time.Sleep(2 * time.Second)
	if err := eng.Cancel(r3); err != nil {
		t.Fatalf("iptal: %v", err)
	}
	rec3 := wait(r3)
	if rec3.Status != "cancelled" {
		t.Errorf("yavaş görev: %s %s", rec3.Status, rec3.Error)
	}
	logb, _ := os.ReadFile(hist.LogPath(r1))
	if !strings.Contains(string(logb), "İndirme tamamlandı") {
		t.Errorf("log eksik:\n%s", logb)
	}
	if !strings.Contains(string(logb), "Sunucudaki geçici dosyalar silindi") {
		t.Errorf("silme logu eksik:\n%s", logb)
	}
	// The three runs start together; whichever prepares first removes the
	// stale folder, so look for that line in all of their logs.
	var all strings.Builder
	for _, id := range []string{r1, r2, r3} {
		b, _ := os.ReadFile(hist.LogPath(id))
		all.Write(b)
	}
	if !strings.Contains(all.String(), "remoterunner.ESKI01") {
		t.Errorf("eski geçici klasörün silindiği hiçbir logda yok:\n%s", all.String())
	}
	if left := sshRun("ls -d /tmp/remoterunner.* 2>/dev/null | wc -l"); left != "0" {
		t.Errorf("sunucuda geçici klasör kaldı: %s", sshRun("ls -la /tmp"))
	}
	eng.Shutdown(10 * time.Second)
}

func atoiOr(s string, d int) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return d
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
