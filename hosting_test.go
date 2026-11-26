package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestExcluder(t *testing.T) {
	x := newExcluder([]string{"error_log", "*.log", "wp-content/cache", "/tmp", "node_modules/", "/public_html/eski"})
	cases := []struct {
		rel   string
		dir   bool
		match bool
	}{
		{"public_html/error_log", false, true},
		{"public_html/a/b/debug.log", false, true},
		{"public_html/wp-content/cache", true, true},
		{"wp-content/cache", true, true},
		{"public_html/wp-content/cache2", true, false},
		{"tmp", true, true},
		{"public_html/tmp", true, false}, // "/tmp" is anchored at the root
		{"public_html/node_modules", true, true},
		{"public_html/node_modules", false, false}, // trailing "/" = folders only
		{"public_html/eski", true, true},
		{"site2/public_html/eski", true, false},
		{"public_html/index.php", false, false},
	}
	for _, c := range cases {
		if got := x.match(c.rel, c.dir); got != c.match {
			t.Errorf("%s (dir=%v): %v, beklenen %v", c.rel, c.dir, got, c.match)
		}
	}
}

func TestResolveRemoteAndFileSafe(t *testing.T) {
	for in, want := range map[string]string{"": "/home/u", ".": "/home/u", "~": "/home/u", "public_html": "/home/u/public_html",
		"~/public_html": "/home/u/public_html", "/var/www": "/var/www", "/a/../b": "/b"} {
		if got := resolveRemote("/home/u", in); got != want {
			t.Errorf("resolveRemote(%q) = %q, beklenen %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"firma.com.tr": "firma.com.tr", "Benim Sitem": "Benim_Sitem", "a/b:c": "a_b_c", "  ": "hosting", "çğü şirket": "çğü_şirket"} {
		if got := fileSafe(in); got != want {
			t.Errorf("fileSafe(%q) = %q, beklenen %q", in, got, want)
		}
	}
}

func TestParseWPConfig(t *testing.T) {
	src := `<?php
// ** MySQL settings ** //
define( 'DB_NAME', 'user_wp123' );
define('DB_USER', "user_wp");
define( 'DB_PASSWORD', 'p@ss\'w"rd' );
define( 'DB_HOST', 'localhost:3307' );
/* define( 'DB_NAME', 'yorum' ); */`
	c, ok := parseWPConfig(src)
	if !ok || c.Name != "user_wp123" || c.User != "user_wp" || c.Password != `p@ss'w"rd` || c.Host != "localhost" || c.Port != 3307 {
		t.Errorf("wp-config: %+v %v", c, ok)
	}
	if _, ok := parseWPConfig("<?php echo 1;"); ok {
		t.Error("boş config bulunmamalı")
	}
}

func TestSQLEscapeAndKinds(t *testing.T) {
	var b bytes.Buffer
	sqlEscape(&b, []byte("a'b\"c\\d\x00e\nf\rg\x1ah"))
	if got := b.String(); got != `'a\'b\"c\\d\0e\nf\rg\Zh'` {
		t.Errorf("escape: %s", got)
	}
	for typ, want := range map[string]byte{"INT": 'n', "UNSIGNED BIGINT": 'n', "DECIMAL": 'n', "VARBINARY": 'b', "BIT": 'b', "LONGBLOB": 'b', "TEXT": 's', "JSON": 's', "DATETIME": 's'} {
		if got := colKind(typ); got != want {
			t.Errorf("colKind(%s) = %c", typ, got)
		}
	}
	if got := stripDefiner("CREATE DEFINER=`u`@`localhost` TRIGGER t"); got != "CREATE TRIGGER t" {
		t.Errorf("definer: %q", got)
	}
}

func TestHostingValidation(t *testing.T) {
	store, _ := OpenStore(filepath.Join(t.TempDir(), "config.json"))
	ok := Hosting{Name: "Site", Protocol: "ftpes", Host: "ftp.site.com", User: "u", Password: "p", DBMethod: "php", SiteURL: "https://site.com/",
		WebRoot: "public_html", Databases: []HostingDB{{Name: "u_wp", User: "u_wp", Password: "x"}}}
	h, err := store.UpsertHosting(ok)
	if err != nil {
		t.Fatal(err)
	}
	if h.Port != 21 || h.DBHost != "localhost" || h.DBPort != 3306 || h.SiteURL != "https://site.com" || h.RootDir != "" {
		t.Errorf("varsayılanlar: %+v", h)
	}
	// Empty secrets keep the stored ones.
	h.Password, h.Databases[0].Password = "", ""
	h2, err := store.UpsertHosting(h)
	if err != nil || h2.Password != "p" || h2.Databases[0].Password != "x" {
		t.Errorf("parolalar korunmadı: %v %+v", err, h2)
	}
	bad := []Hosting{
		{Name: "", Protocol: "ftp", Host: "h", User: "u", Password: "p"},
		{Name: "a", Protocol: "scp", Host: "h", User: "u", Password: "p"},
		{Name: "b", Protocol: "ftp", Host: "h", User: "u", Password: "p", DBMethod: "ssh", Databases: []HostingDB{{Name: "d", User: "u", Password: "p"}}},
		{Name: "c", Protocol: "ftp", Host: "h", User: "u", Password: "p", DBMethod: "php", SiteURL: "site.com", Databases: []HostingDB{{Name: "d", User: "u", Password: "p"}}},
		{Name: "d", Protocol: "ftp", Host: "h", User: "u", Password: "p", DBMethod: "remote", Databases: []HostingDB{{Name: "d", User: "u", Password: "p"}}},
		{Name: "e", Protocol: "ftp", Host: "h", User: "u", Password: "p", DBMethod: "php", SiteURL: "https://x.com", Databases: []HostingDB{{Name: "d;drop", User: "u", Password: "p"}}},
	}
	for _, b := range bad {
		if _, err := store.UpsertHosting(b); err == nil {
			t.Errorf("geçersiz hosting kabul edildi: %+v", b)
		}
	}
	// A hosting job needs something to back up and a valid hosting.
	if _, err := store.UpsertJob(Job{Name: "j", Kind: "hosting", HostingID: h.ID}, nil); err == nil {
		t.Error("boş hosting görevi kabul edildi")
	}
	if err := store.DeleteHosting(h.ID); err != nil {
		t.Errorf("silinemedi: %v", err)
	}
}

// The folder picker opens the nearest existing folder when the suggested
// destination doesn't exist yet, and can create the whole path.
func TestDirsMissingFallbackAndMkdirPath(t *testing.T) {
	vol := filepath.Join(t.TempDir(), "volume1")
	os.MkdirAll(filepath.Join(vol, "RemoteRunner"), 0o755)
	w := &Web{roots: []string{vol}}
	want := filepath.Join(vol, "RemoteRunner", "Hosting", "site")

	rec := httptest.NewRecorder()
	w.handleDirs(rec, httptest.NewRequest("GET", "/api/fs/dirs?path="+url.QueryEscape(want), nil))
	var d struct{ Path, Missing string }
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != 200 {
		t.Fatalf("dirs: %d %s", rec.Code, rec.Body)
	}
	if d.Path != filepath.Join(vol, "RemoteRunner") || d.Missing != want {
		t.Errorf("en yakın klasör açılmalıydı: %+v", d)
	}

	mk := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/fs/mkdir", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w.handleMkdir(rec, req)
		return rec
	}
	if rec := mk(`{"path":` + strconv.Quote(want) + `}`); rec.Code != 200 {
		t.Fatalf("mkdir: %d %s", rec.Code, rec.Body)
	}
	if st, err := os.Stat(want); err != nil || !st.IsDir() {
		t.Errorf("klasör oluşmadı: %v", err)
	}
	for _, bad := range []string{filepath.Join(vol, "RemoteRunner", ".gizli", "x"), vol, "/etc/x"} {
		if rec := mk(`{"path":` + strconv.Quote(bad) + `}`); rec.Code == 200 {
			t.Errorf("izin verilmemeliydi: %s", bad)
		}
	}
}
