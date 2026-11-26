package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/ssh"
)

// dbDumper writes one database as SQL. Implementations never create files on
// the hosting: the dump streams to the NAS and is zipped there.
type dbDumper interface {
	Test(ctx context.Context, db HostingDB) (string, error)
	Dump(ctx context.Context, db HostingDB, w io.Writer) error
	Close()
}

const dumpDoneMarker = "-- Dump completed"

func dbMethodName(m string) string {
	switch m {
	case "php":
		return "PHP yardımcısı"
	case "remote":
		return "uzak MySQL"
	case "ssh":
		return "SSH (mysqldump)"
	}
	return "yok"
}

func newDumper(ctx context.Context, h Hosting, fs hostFS, ver string, lg *runLog) (dbDumper, error) {
	switch h.DBMethod {
	case "php":
		return newPHPDumper(ctx, h, fs, ver, lg)
	case "remote":
		return &remoteDumper{h: h}, nil
	case "ssh":
		if fs == nil || fs.SSH() == nil {
			return nil, errors.New("SSH bağlantısı yok (bağlantı türü SFTP olmalı)")
		}
		return &sshDumper{h: h, client: fs.SSH()}, nil
	}
	return nil, errors.New("veritabanı yöntemi seçilmemiş")
}

// tailWriter remembers the last bytes written (to find the completion marker).
type tailWriter struct {
	w    io.Writer
	tail []byte
}

func (t *tailWriter) Write(p []byte) (int, error) {
	n, err := t.w.Write(p)
	t.tail = append(t.tail, p[:n]...)
	if len(t.tail) > 512 {
		t.tail = append([]byte(nil), t.tail[len(t.tail)-512:]...)
	}
	return n, err
}

func (t *tailWriter) complete() bool { return bytes.Contains(t.tail, []byte(dumpDoneMarker)) }

func (t *tailWriter) errorLine() string {
	if i := bytes.LastIndex(t.tail, []byte("-- RR-ERROR: ")); i >= 0 {
		return strings.TrimSpace(string(t.tail[i+13:]))
	}
	return ""
}

// ---------------------------------------------------------------------------
// PHP helper: works on any PHP hosting with only FTP access
// ---------------------------------------------------------------------------

//go:embed hosting_helper.php
var phpHelperSrc string

var helperNameRe = regexp.MustCompile(`^rr-[0-9a-f]{16}\.php$`)

type phpDumper struct {
	h       Hosting
	webRoot string // resolved FTP path of the site root
	fs      hostFS
	remote  string // helper path on the hosting
	url     string
	token   string
	client  *http.Client
	lg      *runLog
	ua      string
}

func newPHPDumper(ctx context.Context, h Hosting, fs hostFS, ver string, lg *runLog) (*phpDumper, error) {
	if fs == nil {
		return nil, errors.New("dosya bağlantısı yok")
	}
	webRoot := resolveRemote(fs.Home(), h.WebRoot)
	// Helpers left behind by an interrupted run are removed first.
	if ents, err := fs.List(webRoot); err == nil {
		for _, e := range ents {
			if !e.Dir && helperNameRe.MatchString(e.Name) {
				if fs.Remove(e.Path) == nil && lg != nil {
					lg.Info("Önceki çalıştırmadan kalan yardımcı dosya silindi: %s", e.Path)
				}
			}
		}
	} else {
		return nil, fmt.Errorf("web kök klasörü (%s) okunamadı: %s", webRoot, hostingError(err))
	}
	token := randomToken(24)
	sum := sha256.Sum256([]byte(token))
	name := "rr-" + randomToken(8) + ".php"
	src := strings.Replace(phpHelperSrc, "__RR_TOKEN_SHA256__", hex.EncodeToString(sum[:]), 1)
	src = strings.Replace(src, "__RR_EXPIRES__", strconv.FormatInt(time.Now().Add(12*time.Hour).Unix(), 10), 1)
	p := &phpDumper{h: h, webRoot: webRoot, fs: fs, remote: path.Join(webRoot, name), url: h.SiteURL + "/" + name, token: token, lg: lg,
		ua: "RemoteRunner/" + ver}
	if err := fs.Put(p.remote, []byte(src)); err != nil {
		return nil, fmt.Errorf("yardımcı dosya yüklenemedi (%s): %s", p.remote, hostingError(err))
	}
	if lg != nil {
		lg.Info("Geçici yardımcı yüklendi: %s", p.remote)
	}
	p.client = &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSClientConfig:       trustTLSConfig(siteHostname(h.SiteURL), h.SitePin, nil),
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 5 * time.Minute, // headers come after the MySQL connect
			DisableCompression:    true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var ping struct {
		PHP    string `json:"php"`
		Mysqli bool   `json:"mysqli"`
		Gzip   bool   `json:"gzip"`
	}
	if err := p.postJSON(ctx, url.Values{"action": {"ping"}}, &ping); err != nil {
		p.Close()
		return nil, err
	}
	if !ping.Mysqli {
		p.Close()
		return nil, errors.New("hostingde PHP mysqli eklentisi yok; \"Uzak MySQL\" yöntemini deneyin")
	}
	if lg != nil {
		lg.Info("Yardımcı çalışıyor (PHP %s%s)", ping.PHP, map[bool]string{true: ", gzip", false: ""}[ping.Gzip])
	}
	return p, nil
}

func siteHostname(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Hostname()
}

// post sends a request to the helper, following redirects (http→https,
// www) as POST — the default client would turn them into GETs.
func (p *phpDumper) post(ctx context.Context, form url.Values) (*http.Response, error) {
	form.Set("token", p.token)
	target := p.url
	for hop := 0; hop < 4; hop++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", p.ua)
		resp, err := p.client.Do(req)
		if err != nil {
			var ue *UntrustedCertError
			if errors.As(err, &ue) {
				return nil, &siteCertError{Info: ue.Info}
			}
			return nil, fmt.Errorf("siteye ulaşılamadı (%s): %s", p.url, friendlyError(err))
		}
		switch resp.StatusCode {
		case 301, 302, 303, 307, 308:
			loc, err := resp.Location()
			resp.Body.Close()
			if err != nil {
				return nil, fmt.Errorf("site yönlendirmesi okunamadı: %v", err)
			}
			if !strings.HasSuffix(loc.Path, "/"+path.Base(p.remote)) {
				return nil, fmt.Errorf("site yardımcı dosyayı başka bir sayfaya yönlendiriyor (%s): site adresi veya web kök klasörü yanlış olabilir", loc.String())
			}
			target = loc.String()
			continue
		}
		if target != p.url {
			p.url = target
		}
		return resp, nil
	}
	return nil, errors.New("site çok fazla yönlendirme yaptı")
}

func helperHTTPError(resp *http.Response, body []byte, p *phpDumper) error {
	var j struct {
		RR    int    `json:"rr"`
		Error string `json:"error"`
	}
	trimmed := bytes.TrimSpace(body)
	if json.Unmarshal(trimmed, &j) == nil && j.RR == 1 && j.Error != "" {
		if j.Error == "forbidden" {
			return errors.New("yardımcı isteği reddetti (anahtar uyuşmadı)")
		}
		return errors.New(j.Error)
	}
	switch {
	case bytes.HasPrefix(trimmed, []byte("<?php")):
		return fmt.Errorf("site PHP dosyasını çalıştırmadan gösteriyor: %s PHP çalıştırmıyor ya da web kök klasörü yanlış", p.h.SiteURL)
	case resp.StatusCode == 404:
		return fmt.Errorf("yardımcı dosya sitede bulunamadı (404): site adresi (%s) ile web kök klasörü (%s) aynı yeri göstermiyor olabilir", p.h.SiteURL, p.webRoot)
	case resp.StatusCode == 403 || resp.StatusCode == 406 || resp.StatusCode == 429:
		return fmt.Errorf("hosting güvenlik duvarı isteği engelledi (HTTP %d)", resp.StatusCode)
	case resp.StatusCode >= 500:
		return fmt.Errorf("hostingde PHP hatası (HTTP %d)", resp.StatusCode)
	}
	snippet := string(trimmed)
	if len(snippet) > 160 {
		snippet = snippet[:160] + "…"
	}
	return fmt.Errorf("beklenmeyen yanıt (HTTP %d): %s", resp.StatusCode, snippet)
}

func (p *phpDumper) postJSON(ctx context.Context, form url.Values, out any) error {
	resp, err := p.post(ctx, form)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return helperHTTPError(resp, body, p)
	}
	if err := json.Unmarshal(bytes.TrimSpace(body), out); err != nil {
		return helperHTTPError(resp, body, p)
	}
	return nil
}

func (p *phpDumper) dbForm(action string, db HostingDB) url.Values {
	return url.Values{"action": {action}, "host": {p.h.DBHost}, "port": {strconv.Itoa(p.h.DBPort)},
		"user": {db.User}, "pass": {db.Password}, "name": {db.Name}}
}

func (p *phpDumper) Test(ctx context.Context, db HostingDB) (string, error) {
	var r struct {
		Tables  int     `json:"tables"`
		Bytes   float64 `json:"bytes"`
		Version string  `json:"version"`
	}
	if err := p.postJSON(ctx, p.dbForm("check", db), &r); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d tablo, %s (MySQL %s)", r.Tables, humanBytes(int64(r.Bytes)), r.Version), nil
}

// idleReader fails when no data arrives for a while (a stuck PHP process).
type idleReader struct {
	r     io.Reader
	timer *time.Timer
	idle  time.Duration
}

func (ir *idleReader) Read(b []byte) (int, error) {
	ir.timer.Reset(ir.idle)
	return ir.r.Read(b)
}

func (p *phpDumper) Dump(ctx context.Context, db HostingDB, w io.Writer) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := p.post(ctx, p.dbForm("dump", db))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-RR-Encoding") == "" {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return helperHTTPError(resp, body, p)
	}
	idle := 10 * time.Minute
	timer := time.AfterFunc(idle, func() { cancel(errors.New("hostingden 10 dakikadır veri gelmiyor")) })
	defer timer.Stop()
	var src io.Reader = &idleReader{r: resp.Body, timer: timer, idle: idle}
	if resp.Header.Get("X-RR-Encoding") == "gzip" {
		zr, err := gzip.NewReader(src)
		if err != nil {
			return fmt.Errorf("sıkıştırılmış döküm okunamadı: %w", err)
		}
		defer zr.Close()
		src = zr
	}
	tw := &tailWriter{w: w}
	_, err = io.Copy(tw, src)
	if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
		return cause
	}
	if msg := tw.errorLine(); msg != "" {
		return errors.New(msg)
	}
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("döküm yarıda kesildi: %w", err)
	}
	if !tw.complete() {
		return errors.New("döküm yarıda kesildi: hostingdeki PHP süre sınırına takılmış olabilir (veritabanı büyükse \"Uzak MySQL\" veya SSH yöntemini deneyin)")
	}
	return nil
}

func (p *phpDumper) Close() {
	if p.fs == nil || p.remote == "" {
		return
	}
	if err := p.fs.Remove(p.remote); err != nil {
		if p.lg != nil {
			p.lg.Error("Yardımcı dosya silinemedi: %s (%s) — 12 saat sonra kendiliğinden devre dışı kalır, bir sonraki çalıştırmada silinir", p.remote, hostingError(err))
		}
		return
	}
	if p.lg != nil {
		p.lg.Info("Geçici yardımcı silindi: %s", p.remote)
	}
	p.remote = ""
}

// ---------------------------------------------------------------------------
// Remote MySQL: the NAS connects to the hosting's MySQL directly
// ---------------------------------------------------------------------------

type remoteDumper struct{ h Hosting }

func (r *remoteDumper) Close() {}

func (r *remoteDumper) open(ctx context.Context, db HostingDB) (*sql.Conn, func(), error) {
	cfg := mysql.NewConfig()
	cfg.User = db.User
	cfg.Passwd = db.Password
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(strings.Trim(r.h.DBHost, "[]"), strconv.Itoa(r.h.DBPort))
	cfg.DBName = db.Name
	cfg.Timeout = 20 * time.Second
	cfg.ReadTimeout = 10 * time.Minute
	cfg.WriteTimeout = 2 * time.Minute
	cfg.TLSConfig = "preferred" // encrypt when the server offers TLS
	cfg.AllowNativePasswords = true
	_ = cfg.Apply(mysql.Charset("utf8mb4", ""), mysql.EnableCompression(true))
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, nil, err
	}
	sdb := sql.OpenDB(conn)
	sdb.SetMaxOpenConns(1)
	c, err := sdb.Conn(ctx)
	if err != nil {
		sdb.Close()
		return nil, nil, mysqlError(err)
	}
	return c, func() { c.Close(); sdb.Close() }, nil
}

func mysqlError(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1045:
			return fmt.Errorf("MySQL girişi reddedildi: kullanıcı/parola yanlış ya da bu IP'ye uzak erişim izni yok (cPanel: Uzak MySQL → NAS'ın IP adresini ekleyin). (%s)", me.Message)
		case 1044, 1049:
			return fmt.Errorf("veritabanına erişilemiyor: %s", me.Message)
		}
		return fmt.Errorf("MySQL hatası %d: %s", me.Number, me.Message)
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "connection refused") || strings.Contains(low, "i/o timeout") {
		return fmt.Errorf("MySQL sunucusuna bağlanılamadı (port kapalı ya da uzak erişim kapalı): %s", friendlyError(err))
	}
	return err
}

func (r *remoteDumper) Test(ctx context.Context, db HostingDB) (string, error) {
	c, done, err := r.open(ctx, db)
	if err != nil {
		return "", err
	}
	defer done()
	var n int
	var size sql.NullFloat64
	var ver string
	err = c.QueryRowContext(ctx, "SELECT COUNT(*), SUM(DATA_LENGTH + INDEX_LENGTH), VERSION() FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE()").Scan(&n, &size, &ver)
	if err != nil {
		return "", mysqlError(err)
	}
	return fmt.Sprintf("%d tablo, %s (MySQL %s)", n, humanBytes(int64(size.Float64)), ver), nil
}

func (r *remoteDumper) Dump(ctx context.Context, db HostingDB, w io.Writer) error {
	c, done, err := r.open(ctx, db)
	if err != nil {
		return err
	}
	defer done()
	if err := dumpSQL(ctx, c, w); err != nil {
		return mysqlError(err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// SSH: mysqldump on the hosting, gzip-streamed through the SSH channel
// ---------------------------------------------------------------------------

type sshDumper struct {
	h      Hosting
	client *ssh.Client
}

func (s *sshDumper) Close() {}

func (s *sshDumper) mysqlArgs(db HostingDB) string {
	return fmt.Sprintf("-h %s -P %d -u %s", shQuote(s.h.DBHost), s.h.DBPort, shQuote(db.User))
}

func (s *sshDumper) Test(ctx context.Context, db HostingDB) (string, error) {
	q := "SELECT COUNT(*), IFNULL(SUM(DATA_LENGTH + INDEX_LENGTH), 0), VERSION() FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE()"
	cmd := fmt.Sprintf("command -v mysqldump >/dev/null 2>&1 || { echo 'mysqldump yok' >&2; exit 127; }; MYSQL_PWD=%s mysql %s -N -B -e %s %s",
		shQuote(db.Password), s.mysqlArgs(db), shQuote(q), shQuote(db.Name))
	out, errOut, code, err := runShort(ctx, s.client, cmd, nil, 60*time.Second)
	if err != nil {
		return "", err
	}
	if code != 0 {
		if code == 127 {
			return "", errors.New("hostingde mysql/mysqldump komutu yok; \"PHP yardımcısı\" yöntemini kullanın")
		}
		return "", fmt.Errorf("MySQL: %s", strings.TrimSpace(errOut))
	}
	f := strings.Fields(strings.TrimSpace(out))
	if len(f) < 3 {
		return "", fmt.Errorf("beklenmeyen yanıt: %q", out)
	}
	size, _ := strconv.ParseFloat(f[1], 64)
	return fmt.Sprintf("%s tablo, %s (MySQL %s)", f[0], humanBytes(int64(size)), f[2]), nil
}

func (s *sshDumper) Dump(ctx context.Context, db HostingDB, w io.Writer) error {
	sess, err := s.client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	// --column-statistics=0 only where mysqldump knows it (MySQL 8 client
	// against older servers); gzip only if installed. Nothing touches disk.
	cmd := fmt.Sprintf(`o=""; mysqldump --help 2>/dev/null | grep -q -- '--column-statistics' && o="--column-statistics=0"; `+
		`if command -v gzip >/dev/null 2>&1; then z="gzip -c -6"; else z=cat; fi; `+
		`{ MYSQL_PWD=%s mysqldump $o --single-transaction --quick --routines --triggers --hex-blob --no-tablespaces --default-character-set=utf8mb4 %s %s; echo "RR_STATUS=$?" >&2; } | $z`,
		shQuote(db.Password), s.mysqlArgs(db), shQuote(db.Name))
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return err
	}
	stderr := &limitedBuffer{max: 64 << 10}
	sess.Stderr = stderr
	if err := sess.Start(cmd); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = sess.Signal(ssh.SIGTERM); sess.Close() })
	defer stop()
	br := bufio.NewReaderSize(stdout, 64<<10)
	var src io.Reader = br
	if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return err
		}
		defer zr.Close()
		src = zr
	}
	tw := &tailWriter{w: w}
	_, cerr := io.Copy(tw, src)
	werr := sess.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	msg := strings.TrimSpace(stderr.String())
	if !strings.Contains(msg, "RR_STATUS=0") {
		msg = strings.TrimSpace(strings.ReplaceAll(msg, "RR_STATUS=", "çıkış kodu "))
		if strings.Contains(msg, "not found") || strings.Contains(msg, "çıkış kodu 127") {
			return errors.New("hostingde mysqldump komutu yok; \"PHP yardımcısı\" yöntemini kullanın")
		}
		return fmt.Errorf("mysqldump hatası: %s", msg)
	}
	if cerr != nil {
		return fmt.Errorf("döküm aktarımı kesildi: %w", cerr)
	}
	if werr != nil {
		return fmt.Errorf("döküm aktarımı kesildi: %w", werr)
	}
	if !tw.complete() {
		return errors.New("döküm eksik: mysqldump tamamlanmadı")
	}
	return nil
}

// ---------------------------------------------------------------------------
// dumpSQL: a mysqldump-compatible dump over a database/sql connection
// ---------------------------------------------------------------------------

func qIdent(s string) string { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }

var definerRe = regexp.MustCompile("\\sDEFINER\\s*=\\s*(`[^`]*`|'[^']*'|[^\\s@]+)@(`[^`]*`|'[^']*'|\\S+)")

func stripDefiner(s string) string { return definerRe.ReplaceAllString(s, "") }

// sqlEscape appends a MySQL string literal (mysql_real_escape_string rules).
func sqlEscape(buf *bytes.Buffer, b []byte) {
	buf.WriteByte('\'')
	for _, c := range b {
		switch c {
		case 0:
			buf.WriteString(`\0`)
		case '\n':
			buf.WriteString(`\n`)
		case '\r':
			buf.WriteString(`\r`)
		case '\\':
			buf.WriteString(`\\`)
		case '\'':
			buf.WriteString(`\'`)
		case '"':
			buf.WriteString(`\"`)
		case 0x1a:
			buf.WriteString(`\Z`)
		default:
			buf.WriteByte(c)
		}
	}
	buf.WriteByte('\'')
}

func colKind(dbType string) byte {
	t := strings.TrimPrefix(dbType, "UNSIGNED ")
	switch t {
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "BIGINT", "DECIMAL", "FLOAT", "DOUBLE", "YEAR":
		return 'n'
	case "BINARY", "VARBINARY", "TINYBLOB", "BLOB", "MEDIUMBLOB", "LONGBLOB", "BIT", "GEOMETRY", "VECTOR":
		return 'b'
	}
	return 's'
}

// queryStrings runs a query and returns all rows as nullable strings.
func queryStrings(ctx context.Context, c *sql.Conn, q string, args ...any) ([][]sql.NullString, error) {
	rows, err := c.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out [][]sql.NullString
	for rows.Next() {
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		out = append(out, vals)
	}
	return out, rows.Err()
}

func dumpSQL(ctx context.Context, c *sql.Conn, w io.Writer) error {
	bw := bufio.NewWriterSize(w, 256<<10)
	var dbName, version string
	if err := c.QueryRowContext(ctx, "SELECT DATABASE(), VERSION()").Scan(&dbName, &version); err != nil {
		return err
	}
	fmt.Fprintf(bw, "-- Remote Runner MySQL yedeği\n-- Veritabanı: %s\n-- Sunucu: %s\n-- Tarih: %s UTC\n\n", dbName, version, time.Now().UTC().Format("2006-01-02 15:04:05"))
	bw.WriteString("/*!40101 SET NAMES utf8mb4 */;\n/*!40103 SET TIME_ZONE='+00:00' */;\n/*!40014 SET FOREIGN_KEY_CHECKS=0 */;\n" +
		"/*!40014 SET UNIQUE_CHECKS=0 */;\n/*!40101 SET SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;\n")
	for _, q := range []string{"SET SESSION time_zone = '+00:00'", "SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ",
		"START TRANSACTION /*!40100 WITH CONSISTENT SNAPSHOT */"} {
		_, _ = c.ExecContext(ctx, q)
	}
	defer c.ExecContext(context.WithoutCancel(ctx), "COMMIT")

	list, err := queryStrings(ctx, c, "SHOW FULL TABLES")
	if err != nil {
		return fmt.Errorf("tablolar listelenemedi: %w", err)
	}
	var tables, views []string
	for _, r := range list {
		if len(r) > 1 && strings.EqualFold(r[1].String, "VIEW") {
			views = append(views, r[0].String)
		} else {
			tables = append(tables, r[0].String)
		}
	}
	var line bytes.Buffer
	for _, t := range tables {
		if err := ctx.Err(); err != nil {
			return context.Cause(ctx)
		}
		cr, err := queryStrings(ctx, c, "SHOW CREATE TABLE "+qIdent(t))
		if err != nil || len(cr) == 0 || len(cr[0]) < 2 {
			return fmt.Errorf("%s tablosunun yapısı okunamadı: %v", t, err)
		}
		fmt.Fprintf(bw, "\n--\n-- Tablo: %s\n--\n\nDROP TABLE IF EXISTS %s;\n%s;\n\n", t, qIdent(t), cr[0][1].String)

		colRows, err := queryStrings(ctx, c, "SELECT COLUMN_NAME, EXTRA FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION", t)
		if err != nil {
			return err
		}
		var cols []string
		generated := false
		for _, r := range colRows {
			if strings.Contains(strings.ToUpper(r[1].String), "GENERATED") {
				generated = true
				continue
			}
			cols = append(cols, qIdent(r[0].String))
		}
		sel, colList := "*", ""
		if generated && len(cols) > 0 {
			sel = strings.Join(cols, ",")
			colList = " (" + sel + ")"
		}
		rows, err := c.QueryContext(ctx, "SELECT "+sel+" FROM "+qIdent(t))
		if err != nil {
			return fmt.Errorf("%s tablosu okunamadı: %w", t, err)
		}
		types, err := rows.ColumnTypes()
		if err != nil {
			rows.Close()
			return err
		}
		kinds := make([]byte, len(types))
		for i, ct := range types {
			kinds[i] = colKind(ct.DatabaseTypeName())
		}
		vals := make([]sql.RawBytes, len(types))
		ptrs := make([]any, len(types))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		n, size := 0, 0
		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return err
			}
			line.Reset()
			line.WriteByte('(')
			for i, v := range vals {
				if i > 0 {
					line.WriteByte(',')
				}
				switch {
				case v == nil:
					line.WriteString("NULL")
				case kinds[i] == 'n':
					line.Write(v)
				case kinds[i] == 'b':
					if len(v) == 0 {
						line.WriteString("''")
					} else {
						line.WriteString("0x")
						line.WriteString(hex.EncodeToString(v))
					}
				default:
					sqlEscape(&line, v)
				}
			}
			line.WriteByte(')')
			if n == 0 {
				fmt.Fprintf(bw, "INSERT INTO %s%s VALUES\n", qIdent(t), colList)
			} else {
				bw.WriteString(",\n")
			}
			bw.Write(line.Bytes())
			n++
			size += line.Len()
			if size > 1_000_000 {
				bw.WriteString(";\n")
				n, size = 0, 0
			}
		}
		if n > 0 {
			bw.WriteString(";\n")
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return fmt.Errorf("%s tablosu okunurken hata: %w", t, err)
		}
	}
	for _, v := range views {
		cr, err := queryStrings(ctx, c, "SHOW CREATE VIEW "+qIdent(v))
		if err == nil && len(cr) > 0 && len(cr[0]) > 1 {
			fmt.Fprintf(bw, "\nDROP TABLE IF EXISTS %s;\nDROP VIEW IF EXISTS %s;\n%s;\n", qIdent(v), qIdent(v), stripDefiner(cr[0][1].String))
		}
	}
	if trs, err := queryStrings(ctx, c, "SHOW TRIGGERS"); err == nil {
		for _, r := range trs {
			name := r[0].String
			cr, err := c.QueryContext(ctx, "SHOW CREATE TRIGGER "+qIdent(name))
			if err != nil {
				continue
			}
			body := columnByName(cr, "SQL Original Statement")
			cr.Close()
			if body != "" {
				fmt.Fprintf(bw, "\nDROP TRIGGER IF EXISTS %s;\nDELIMITER ;;\n%s;;\nDELIMITER ;\n", qIdent(name), stripDefiner(body))
			}
		}
	}
	for _, kind := range []string{"PROCEDURE", "FUNCTION"} {
		list, err := queryStrings(ctx, c, "SHOW "+kind+" STATUS WHERE Db = DATABASE()")
		if err != nil {
			continue
		}
		for _, r := range list {
			if len(r) < 2 {
				continue
			}
			name := r[1].String
			cr, err := c.QueryContext(ctx, "SHOW CREATE "+kind+" "+qIdent(name))
			if err != nil {
				continue
			}
			body := columnByName(cr, "Create "+strings.ToUpper(kind[:1])+strings.ToLower(kind[1:]))
			cr.Close()
			if body != "" {
				fmt.Fprintf(bw, "\nDROP %s IF EXISTS %s;\nDELIMITER ;;\n%s;;\nDELIMITER ;\n", kind, qIdent(name), stripDefiner(body))
			}
		}
	}
	fmt.Fprintf(bw, "\n/*!40014 SET FOREIGN_KEY_CHECKS=1 */;\n/*!40014 SET UNIQUE_CHECKS=1 */;\n\n%s %s UTC\n", dumpDoneMarker, time.Now().UTC().Format("2006-01-02 15:04:05"))
	return bw.Flush()
}

// columnByName reads one column of the first row (SHOW CREATE … results).
func columnByName(rows *sql.Rows, name string) string {
	cols, err := rows.Columns()
	if err != nil || !rows.Next() {
		return ""
	}
	vals := make([]sql.NullString, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if rows.Scan(ptrs...) != nil {
		return ""
	}
	for i, c := range cols {
		if strings.EqualFold(c, name) {
			return vals[i].String
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// WordPress: database settings from wp-config.php
// ---------------------------------------------------------------------------

var wpDefineRe = regexp.MustCompile(`(?m)^\s*define\s*\(\s*['"](DB_NAME|DB_USER|DB_PASSWORD|DB_HOST)['"]\s*,\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")\s*\)`)

type wpConfig struct {
	Name, User, Password, Host string
	Port                       int
}

func parseWPConfig(src string) (wpConfig, bool) {
	var c wpConfig
	for _, m := range wpDefineRe.FindAllStringSubmatch(src, -1) {
		v := m[2]
		if m[3] != "" || (m[2] == "" && strings.Contains(m[0], `"`)) {
			v = m[3]
		}
		v = strings.NewReplacer(`\'`, `'`, `\"`, `"`, `\\`, `\`).Replace(v)
		switch m[1] {
		case "DB_NAME":
			c.Name = v
		case "DB_USER":
			c.User = v
		case "DB_PASSWORD":
			c.Password = v
		case "DB_HOST":
			c.Host = v
		}
	}
	if h, p, err := net.SplitHostPort(c.Host); err == nil {
		c.Host = h
		c.Port, _ = strconv.Atoi(p)
	}
	return c, c.Name != "" && c.User != ""
}
