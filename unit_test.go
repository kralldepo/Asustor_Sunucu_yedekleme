package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScheduleNormalize(t *testing.T) {
	loc := time.UTC
	cases := []struct {
		in   Schedule
		spec string
		desc string
		bad  bool
	}{
		{in: Schedule{Type: "daily", Time: "3:5"}, spec: "5 3 * * *", desc: "Her gün 03:05"},
		{in: Schedule{Type: "weekly", Time: "14:30", Days: []int{5, 1, 3, 3}}, spec: "30 14 * * 1,3,5", desc: "Pzt, Çar, Cum 14:30"},
		{in: Schedule{Type: "monthly", Time: "01:00", Day: 15}, spec: "0 1 15 * *", desc: "Her ayın 15. günü 01:00"},
		{in: Schedule{Type: "hourly", Every: 6, Minute: 15}, spec: "15 */6 * * *", desc: "6 saatte bir (dakika 15)"},
		{in: Schedule{Type: "hourly", Every: 1, Minute: 0}, spec: "0 * * * *"},
		{in: Schedule{Type: "minutes", Every: 30}, spec: "*/30 * * * *", desc: "30 dakikada bir"},
		{in: Schedule{Type: "cron", Expr: "  0  3 * *   1-5 "}, spec: "0 3 * * 1-5", desc: "Cron: 0 3 * * 1-5"},
		{in: Schedule{Type: "daily", Time: "24:00"}, bad: true},
		{in: Schedule{Type: "weekly", Time: "10:00"}, bad: true},
		{in: Schedule{Type: "monthly", Time: "10:00", Day: 32}, bad: true},
		{in: Schedule{Type: "cron", Expr: "CRON_TZ=UTC 0 3 * * *"}, bad: true},
		{in: Schedule{Type: "cron", Expr: "@every 5m"}, bad: true},
		{in: Schedule{Type: "cron", Expr: "0 3 30 2 *"}, bad: true}, // never fires
		{in: Schedule{Type: "x"}, bad: true},
	}
	for _, c := range cases {
		s := c.in
		spec, err := s.Normalize(loc)
		if c.bad {
			if err == nil {
				t.Errorf("%+v: hata bekleniyordu, spec=%q", c.in, spec)
			}
			continue
		}
		if err != nil {
			t.Errorf("%+v: beklenmeyen hata %v", c.in, err)
			continue
		}
		if spec != c.spec {
			t.Errorf("%+v: spec %q, beklenen %q", c.in, spec, c.spec)
		}
		if c.desc != "" && s.Describe() != c.desc {
			t.Errorf("%+v: açıklama %q, beklenen %q", c.in, s.Describe(), c.desc)
		}
	}
}

func TestNextRunsMergesAndDedupes(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Istanbul")
	from := time.Date(2026, 11, 18, 2, 0, 0, 0, loc)
	scheds := []Schedule{{Type: "daily", Time: "03:00"}, {Type: "cron", Expr: "0 3 * * *"}, {Type: "daily", Time: "14:30"}}
	got := NextRuns(scheds, loc, from, 3)
	want := []string{"2026-11-18 03:00", "2026-11-18 14:30", "2026-11-19 03:00"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if g := got[i].In(loc).Format("2006-01-02 15:04"); g != want[i] {
			t.Errorf("%d: %s != %s", i, g, want[i])
		}
	}
}

func TestShQuoteRoundTrip(t *testing.T) {
	for _, s := range []string{"basit", "boşluk ve 'tek tırnak'", `çift "tırnak" $HOME ` + "`id`", "satır\nsonu", "'", "", "a'b'c"} {
		out, err := exec.Command("sh", "-c", "printf %s "+shQuote(s)).Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != s {
			t.Errorf("%q -> %q", s, out)
		}
	}
}

func TestSafeRelAndUnique(t *testing.T) {
	bad := []string{"", "..", "a/../b", "a//b", "./a", "a/.", `a\b`, "x.rrpart"}
	for _, b := range bad {
		if _, ok := safeRel(b); ok {
			t.Errorf("%q güvenli sayılmamalıydı", b)
		}
	}
	if r, ok := safeRel("/yedek/dosya.zip"); !ok || r != "yedek/dosya.zip" {
		t.Errorf("baştaki / temizlenmeliydi: %q %v", r, ok)
	}
	used := map[string]bool{"a.zip": true, "a (2).zip": true, "x.tar.gz": true}
	if u := uniqueRel("A.zip", used); u != "A (3).zip" {
		t.Errorf("uniqueRel: %q", u)
	}
	if u := uniqueRel("x.tar.gz", used); u != "x (2).tar.gz" {
		t.Errorf("uniqueRel tar.gz: %q", u)
	}
	if u := uniqueRel("yeni.txt", used); u != "yeni.txt" {
		t.Errorf("uniqueRel değişmemeliydi: %q", u)
	}
}

func TestValidateDestDir(t *testing.T) {
	root := t.TempDir()
	vol := filepath.Join(root, "volume1")
	if err := os.MkdirAll(filepath.Join(vol, "Paylasim"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(vol, ".@plugins"), 0o755)
	roots := []string{vol}
	ok := []string{vol + "/Paylasim", vol + "/Paylasim/alt/klasör"}
	for _, p := range ok {
		if err := validateDestDir(p, roots); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	bad := []string{"", "göreli/yol", vol, vol + "/Yok", vol + "/.@plugins/x", "/etc", vol + "/Paylasim/../../x", vol + "/Paylasim/"}
	for _, p := range bad {
		if err := validateDestDir(p, roots); err == nil {
			t.Errorf("%q reddedilmeliydi", p)
		}
	}
}

func TestParseAddressList(t *testing.T) {
	got, err := parseAddressList("a@firma.com, b@firma.de;c@localhost")
	if err != nil || len(got) != 3 {
		t.Fatalf("%v %v", got, err)
	}
	for _, b := range []string{"", "yanlis", "a@b", "x@y.com\r\nBcc: z@q.com", "<a@b.com>"} {
		if _, err := parseAddressList(b); err == nil {
			t.Errorf("%q reddedilmeliydi", b)
		}
	}
}

func TestBuildMessage(t *testing.T) {
	msg := string(buildMessage("nas@firma.com", []string{"a@firma.com"}, "Görev başarısız ❌", "Satır 1\nŞ ğ ü ı\n"))
	head, body, ok := strings.Cut(msg, "\r\n\r\n")
	if !ok {
		t.Fatal("başlık/gövde ayrımı yok")
	}
	if !strings.Contains(head, "Subject: =?utf-8?b?") {
		t.Errorf("konu kodlanmamış: %s", head)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(body, "\r\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "Satır 1\r\nŞ ğ ü ı\r\n" {
		t.Errorf("gövde: %q", raw)
	}
	for _, line := range strings.Split(body, "\r\n") {
		if len(line) > 76 {
			t.Errorf("satır çok uzun: %d", len(line))
		}
	}
}

func TestLineWriter(t *testing.T) {
	l := newDiscardRunLog(time.UTC)
	var got []string
	w := &lineWriter{l: l, stream: "out", onLine: func(s string) { got = append(got, s) }}
	w.Write([]byte("bir\r\niki\nüç"))
	w.Write([]byte("\rdört\r"))
	w.Write([]byte("\nbeş\xff"))
	w.Flush()
	want := []string{"bir", "iki", "üç", "dört", "beş�"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestPruneDatedFolders(t *testing.T) {
	dir := t.TempDir()
	names := []string{"2026-01-01_03-00-00", "2026-01-02_03-00-00", "2026-01-03_03-00-00", "2026-01-04_03-00-00", "diger-klasor"}
	for _, n := range names {
		os.MkdirAll(filepath.Join(dir, n), 0o755)
	}
	os.WriteFile(filepath.Join(dir, "2026-01-05_03-00-00"), []byte("dosya, klasör değil"), 0o644)
	if n := pruneDatedFolders(dir, 2, newDiscardRunLog(time.UTC)); n != 2 {
		t.Errorf("silinen %d", n)
	}
	entries, _ := os.ReadDir(dir)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	want := "2026-01-03_03-00-00,2026-01-04_03-00-00,2026-01-05_03-00-00,diger-klasor"
	if strings.Join(left, ",") != want {
		t.Errorf("kalan: %v", left)
	}
}

func TestStoreJobValidationAndSecrets(t *testing.T) {
	dir := t.TempDir()
	vol := filepath.Join(dir, "volume1")
	os.MkdirAll(filepath.Join(vol, "RemoteRunner"), 0o755)
	st, err := OpenStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv, err := st.UpsertServer(Server{Name: "s1", Host: "10.0.0.5", User: "root", AuthType: "password", Password: "gizli"})
	if err != nil {
		t.Fatal(err)
	}
	// Empty password on update keeps the stored one.
	srv.Password = ""
	srv.Notes = "not"
	srv2, err := st.UpsertServer(srv)
	if err != nil || srv2.Password != "gizli" {
		t.Fatalf("parola korunmadı: %v %q", err, srv2.Password)
	}
	// Switching to appkey drops the password.
	srv2.AuthType = "appkey"
	srv3, _ := st.UpsertServer(srv2)
	if srv3.Password != "" {
		t.Error("appkey'e geçince parola silinmeliydi")
	}
	base := Job{Name: "j", ServerID: srv.ID, ScriptMode: "command", Command: "/root/y.sh", CollectOutputDir: true,
		DestDir: vol + "/RemoteRunner/j", FileFilter: "run", Schedules: []Schedule{{Type: "daily", Time: "3:00"}}}
	j, err := st.UpsertJob(base, []string{vol})
	if err != nil {
		t.Fatal(err)
	}
	if j.Schedules[0].Time != "03:00" {
		t.Errorf("zamanlama normalize edilmedi: %+v", j.Schedules[0])
	}
	dup := base
	if _, err := st.UpsertJob(dup, []string{vol}); err == nil {
		t.Error("aynı isim reddedilmeliydi")
	}
	bad := base
	bad.Name = "k"
	bad.DestDir = "/etc"
	if _, err := st.UpsertJob(bad, []string{vol}); err == nil {
		t.Error("/etc hedefi reddedilmeliydi")
	}
	none := base
	none.Name = "none"
	none.ScriptMode = "none"
	none.CollectOutputDir = false
	none.Patterns = nil
	if _, err := st.UpsertJob(none, []string{vol}); err == nil {
		t.Error("hiçbir şey yapmayan görev reddedilmeliydi")
	}
	if err := st.DeleteServer(srv.ID); err == nil {
		t.Error("görevi olan sunucu silinmemeliydi")
	}
	// Reload from disk.
	st2, err := OpenStore(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(st2.Jobs()) != 1 || len(st2.Servers()) != 1 {
		t.Errorf("diskten okuma: %d görev, %d sunucu", len(st2.Jobs()), len(st2.Servers()))
	}
	info, _ := os.Stat(filepath.Join(dir, "config.json"))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config.json izinleri %v", info.Mode().Perm())
	}
}

func TestHistoryPrune(t *testing.T) {
	dir := t.TempDir()
	h, err := OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := RunRecord{ID: "eski-1", JobID: "j", Status: "success", Start: time.Now().AddDate(0, 0, -100)}
	cur := RunRecord{ID: "yeni-1", JobID: "j", Status: "failed", Start: time.Now()}
	os.WriteFile(h.LogPath(old.ID), []byte("x"), 0o600)
	h.Add(old)
	h.Add(cur)
	if n := h.Prune(90); n != 1 {
		t.Errorf("prune %d", n)
	}
	if _, err := os.Stat(h.LogPath(old.ID)); !os.IsNotExist(err) {
		t.Error("eski log silinmeliydi")
	}
	ok, fail := h.Stats(time.Now().Add(-time.Hour))
	if ok != 0 || fail != 1 {
		t.Errorf("stats %d %d", ok, fail)
	}
	if h.LogPath("../../etc/passwd") != filepath.Join(dir, "logs", "etcpasswd.log") {
		t.Errorf("LogPath kaçış: %s", h.LogPath("../../etc/passwd"))
	}
}

func TestParseFindRecord(t *testing.T) {
	p, size, mt, ok := parseFindRecord("1763456789.1234567890 2048 /var/spool/asterisk/monitorDONE/MP3/a b.mp3")
	if !ok || p != "/var/spool/asterisk/monitorDONE/MP3/a b.mp3" || size != 2048 || mt.Unix() != 1763456789 || mt.Nanosecond() != 123456789 {
		t.Errorf("parse: %q %d %v %v", p, size, mt, ok)
	}
	if _, _, mt2, ok := parseFindRecord("1763456789 5 /x"); !ok || mt2.Unix() != 1763456789 {
		t.Errorf("kesirsiz zaman: %v %v", mt2, ok)
	}
	for _, bad := range []string{"", "abc 1 /x", "1.0 x /x", "1.0 5", "1.0 5 "} {
		if _, _, _, ok := parseFindRecord(bad); ok {
			t.Errorf("%q reddedilmeliydi", bad)
		}
	}
}

func TestSplitExistingLocal(t *testing.T) {
	dir := t.TempDir()
	mt := time.Unix(1763456789, 0)
	os.MkdirAll(filepath.Join(dir, "MP3"), 0o755)
	write := func(rel string, data string, m time.Time) {
		p := filepath.Join(dir, rel)
		os.WriteFile(p, []byte(data), 0o644)
		os.Chtimes(p, m, m)
	}
	write("MP3/ayni.mp3", "12345", mt)
	write("MP3/farkli-boyut.mp3", "123", mt)
	write("MP3/farkli-tarih.mp3", "12345", mt.Add(time.Hour))
	files := []remoteFile{
		{Rel: "MP3/ayni.mp3", Size: 5, MTime: mt.Add(300 * time.Millisecond)},
		{Rel: "MP3/farkli-boyut.mp3", Size: 5, MTime: mt},
		{Rel: "MP3/farkli-tarih.mp3", Size: 5, MTime: mt},
		{Rel: "MP3/yeni.mp3", Size: 5, MTime: mt},
	}
	todo, same := splitExistingLocal(files, dir)
	if len(same) != 1 || same[0].Rel != "MP3/ayni.mp3" || len(todo) != 3 {
		t.Errorf("same=%v todo=%v", same, todo)
	}
}

func TestParsePrepareOutput(t *testing.T) {
	out := "ESKI /yedek/remoterunner.aB12cD\nDIR /mnt/yedek diski/remoterunner.Xy9Zz1\n1763456789\n"
	dir, ts, stale, err := parsePrepareOutput(out, true)
	if err != nil || dir != "/mnt/yedek diski/remoterunner.Xy9Zz1" || ts.Unix() != 1763456789 || len(stale) != 1 || stale[0] != "/yedek/remoterunner.aB12cD" {
		t.Errorf("dir=%q ts=%v stale=%v err=%v", dir, ts, stale, err)
	}
	if _, _, _, err := parsePrepareOutput("DIR /etc\n1763456789", true); err == nil {
		t.Error("beklenmeyen klasör kabul edilmemeliydi")
	}
	if d, _, _, err := parsePrepareOutput("1763456789", false); err != nil || d != "" {
		t.Errorf("geçici klasörsüz: %q %v", d, err)
	}
}
