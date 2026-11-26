package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlaffaye/ftp"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// hostFS reads (and briefly writes, for the PHP helper) a hosting's files.
// Implementations: FTP / FTP+TLS / FTPS and SFTP.
type hostFS interface {
	List(dir string) ([]hostEntry, error)
	Open(ctx context.Context, p string) (io.ReadCloser, error)
	Put(p string, data []byte) error
	Remove(p string) error
	// Clone returns another session for parallel transfers (FTP allows one
	// transfer per connection; SFTP multiplexes one connection).
	Clone(ctx context.Context) (hostFS, error)
	Close() error
	SSH() *ssh.Client // SFTP only
	Describe() string
	// Home is the folder the account starts in (relative paths resolve here).
	Home() string
	// PreciseTimes: listings carry modification times to the second (needed
	// to recognise unchanged files).
	PreciseTimes() bool
}

type hostEntry struct {
	Name  string
	Path  string
	Size  int64
	MTime time.Time
	Dir   bool
	Link  bool
}

// ---------------------------------------------------------------------------
// TLS trust: a publicly valid certificate for the host name, or the pinned
// one the user trusted (shared hosting often presents the server's own name).
// ---------------------------------------------------------------------------

type CertInfo struct {
	Fingerprint string    `json:"fingerprint"`
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	NotAfter    time.Time `json:"notAfter"`
	Reason      string    `json:"reason,omitempty"`
}

type UntrustedCertError struct{ Info CertInfo }

func (e *UntrustedCertError) Error() string {
	return "sertifika doğrulanamadı: " + e.Info.Reason
}

func certSummary(c *x509.Certificate) CertInfo {
	sum := sha256.Sum256(c.Raw)
	subj := c.Subject.CommonName
	if len(c.DNSNames) > 0 {
		subj = strings.Join(c.DNSNames[:min(len(c.DNSNames), 4)], ", ")
	}
	return CertInfo{Fingerprint: hex.EncodeToString(sum[:]), Subject: subj, Issuer: c.Issuer.CommonName, NotAfter: c.NotAfter}
}

func certReason(err error) string {
	var he x509.HostnameError
	var ua x509.UnknownAuthorityError
	var ci x509.CertificateInvalidError
	switch {
	case errors.As(err, &he):
		return "sertifika başka bir ada ait (" + certNames(he.Certificate) + ")"
	case errors.As(err, &ua):
		return "sertifika güvenilir bir kuruluşça imzalanmamış (kendinden imzalı olabilir)"
	case errors.As(err, &ci) && ci.Reason == x509.Expired:
		return "sertifikanın süresi dolmuş"
	}
	// macOS / Windows verifiers report these as plain text
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "not standards compliant"), strings.Contains(low, "not trusted"), strings.Contains(low, "self signed"),
		strings.Contains(low, "self-signed"), strings.Contains(low, "unknown authority"):
		return "sertifika güvenilir bir kuruluşça imzalanmamış (kendinden imzalı olabilir)"
	case strings.Contains(low, "expired"):
		return "sertifikanın süresi dolmuş"
	case strings.Contains(low, "valid for") || strings.Contains(low, "not valid for"):
		return "sertifika başka bir ada ait"
	}
	return err.Error()
}

func certNames(c *x509.Certificate) string {
	if c == nil {
		return "?"
	}
	if len(c.DNSNames) > 0 {
		return strings.Join(c.DNSNames[:min(len(c.DNSNames), 3)], ", ")
	}
	return c.Subject.CommonName
}

// trustTLSConfig verifies like a browser, but also accepts the certificate
// whose SHA-256 the user pinned. seen receives what the server presented.
func trustTLSConfig(serverName, pin string, seen *CertInfo) *tls.Config {
	var mu sync.Mutex
	return &tls.Config{
		ServerName:         serverName,
		MinVersion:         tls.VersionTLS12,
		ClientSessionCache: tls.NewLRUClientSessionCache(32), // FTP data channels resume the control session
		InsecureSkipVerify: true,                             // verified below: public chain or pinned certificate
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("sunucu sertifika göndermedi")
			}
			leaf := cs.PeerCertificates[0]
			info := certSummary(leaf)
			defer func() {
				if seen != nil {
					mu.Lock()
					*seen = info
					mu.Unlock()
				}
			}()
			if pin != "" && strings.EqualFold(pin, info.Fingerprint) {
				return nil
			}
			opts := x509.VerifyOptions{DNSName: serverName, Intermediates: x509.NewCertPool()}
			for _, c := range cs.PeerCertificates[1:] {
				opts.Intermediates.AddCert(c)
			}
			if _, err := leaf.Verify(opts); err != nil {
				info.Reason = certReason(err)
				if pin != "" {
					info.Reason = "sertifika değişmiş (" + info.Reason + ")"
				}
				return &UntrustedCertError{Info: info}
			}
			return nil
		},
	}
}

// ---------------------------------------------------------------------------
// FTP
// ---------------------------------------------------------------------------

// ftpIdle: a command or transfer that sends nothing for this long is treated
// as dead. Without it a server that stops answering (or a connection dropped
// by a NAT box) would block a backup forever.
var ftpIdle = 2 * time.Minute

var errFTPAborted = errors.New("bağlantı kesildi (görev durduruldu)")

// ftpStallError: the server stopped answering in the middle of a command.
type ftpStallError struct {
	what string
	err  error
}

func (e *ftpStallError) Error() string {
	return fmt.Sprintf("%s sırasında sunucu %s boyunca yanıt vermedi", e.what, humanDuration(ftpIdle))
}
func (e *ftpStallError) Unwrap() error { return e.err }

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// timedConn gives every read and write a fresh deadline; abort ends pending
// and later operations at once (job stopped).
type timedConn struct {
	net.Conn
	owner   *ftpFS
	aborted atomic.Bool
}

func (c *timedConn) Read(b []byte) (int, error) {
	if c.aborted.Load() {
		return 0, errFTPAborted
	}
	_ = c.Conn.SetReadDeadline(time.Now().Add(ftpIdle))
	n, err := c.Conn.Read(b)
	if err != nil && c.aborted.Load() {
		err = errFTPAborted
	}
	return n, err
}

func (c *timedConn) Write(b []byte) (int, error) {
	if c.aborted.Load() {
		return 0, errFTPAborted
	}
	_ = c.Conn.SetWriteDeadline(time.Now().Add(ftpIdle))
	n, err := c.Conn.Write(b)
	if err != nil && c.aborted.Load() {
		err = errFTPAborted
	}
	return n, err
}

func (c *timedConn) Close() error {
	c.owner.forget(c)
	return c.Conn.Close()
}

func (c *timedConn) abort() {
	c.aborted.Store(true)
	_ = c.Conn.SetDeadline(time.Unix(1, 0))
}

type ftpFS struct {
	h           Hosting
	c           *ftp.ServerConn
	mu          sync.Mutex // a ServerConn runs one command at a time
	forceHidden bool       // server has no MLSD: use "LIST -a" so .htaccess etc. are seen
	cert        CertInfo
	home        string

	cmu       sync.Mutex // guards conns (not mu: abort must work while a command blocks)
	conns     map[*timedConn]struct{}
	stopWatch func() bool
}

func (f *ftpFS) track(c *timedConn) {
	f.cmu.Lock()
	if f.conns == nil {
		f.conns = map[*timedConn]struct{}{}
	}
	f.conns[c] = struct{}{}
	f.cmu.Unlock()
}

func (f *ftpFS) forget(c *timedConn) {
	f.cmu.Lock()
	delete(f.conns, c)
	f.cmu.Unlock()
}

// abortAll unblocks everything this session is waiting on.
func (f *ftpFS) abortAll() {
	f.cmu.Lock()
	defer f.cmu.Unlock()
	for c := range f.conns {
		c.abort()
	}
}

func dialFTP(ctx context.Context, h Hosting) (*ftpFS, error) {
	f := &ftpFS{h: h}
	if err := f.connect(ctx); err != nil {
		return nil, err
	}
	if !f.c.IsTimePreciseInList() { // no MLSD → LIST hides dot files unless asked
		_ = f.c.Quit()
		f.forceHidden = true
		if err := f.connect(ctx); err != nil {
			return nil, err
		}
	}
	f.stopWatch = context.AfterFunc(ctx, f.abortAll)
	return f, nil
}

func (f *ftpFS) connect(ctx context.Context) error {
	h := f.h
	host := strings.Trim(h.Host, "[]")
	addr := net.JoinHostPort(host, strconv.Itoa(h.Port))
	var tlsCfg *tls.Config
	if h.Protocol == "ftpes" || h.Protocol == "ftps" {
		tlsCfg = trustTLSConfig(host, h.TLSPin, &f.cert)
	}
	// All connections (control and data) are dialed here so that each gets
	// idle timeouts and can be aborted. The first one is the control
	// connection: plain for explicit TLS (the library upgrades it after AUTH
	// TLS), TLS for implicit FTPS. Data connections are TLS when the session
	// is (PROT P); the handshake starts lazily, after the server's 150 reply.
	var once sync.Once
	dial := func(network, address string) (net.Conn, error) {
		control := false
		once.Do(func() { control = true })
		d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		raw, err := d.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		tc := &timedConn{Conn: raw, owner: f}
		f.track(tc)
		if tlsCfg != nil && (!control || h.Protocol == "ftps") {
			return tls.Client(tc, tlsCfg), nil
		}
		return tc, nil
	}
	opts := []ftp.DialOption{ftp.DialWithDialFunc(dial), ftp.DialWithShutTimeout(60 * time.Second), ftp.DialWithForceListHidden(f.forceHidden)}
	switch h.Protocol {
	case "ftpes":
		opts = append(opts, ftp.DialWithExplicitTLS(tlsCfg))
	case "ftps":
		opts = append(opts, ftp.DialWithTLS(tlsCfg))
	}
	c, err := ftp.Dial(addr, opts...)
	if err != nil {
		return f.wrapErr(err)
	}
	if err := c.Login(h.User, h.Password); err != nil {
		_ = c.Quit()
		return f.wrapErr(err)
	}
	f.c = c
	f.home = "/"
	if wd, err := c.CurrentDir(); err == nil && strings.HasPrefix(wd, "/") {
		f.home = path.Clean(wd)
	}
	return nil
}

func (f *ftpFS) wrapErr(err error) error {
	var ue *UntrustedCertError
	if errors.As(err, &ue) {
		return ue
	}
	if f.cert.Reason != "" {
		return &UntrustedCertError{Info: f.cert}
	}
	if isTimeout(err) {
		return &ftpStallError{what: "bağlantı", err: err}
	}
	return err
}

func (f *ftpFS) Describe() string   { return protocolName(f.h.Protocol) }
func (f *ftpFS) Home() string       { return f.home }
func (f *ftpFS) PreciseTimes() bool { return !f.forceHidden } // MLSD gives exact times; LIST does not
func (f *ftpFS) SSH() *ssh.Client   { return nil }

func (f *ftpFS) List(dir string) ([]hostEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ents, err := f.c.List(dir)
	if err != nil {
		if isTimeout(err) {
			return nil, &ftpStallError{what: dir + " listelenirken", err: err}
		}
		return nil, err
	}
	out := make([]hostEntry, 0, len(ents))
	for _, e := range ents {
		name := e.Name
		if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
			continue
		}
		out = append(out, hostEntry{Name: name, Path: path.Join(dir, name), Size: int64(e.Size), MTime: e.Time,
			Dir: e.Type == ftp.EntryTypeFolder, Link: e.Type == ftp.EntryTypeLink})
	}
	return out, nil
}

// ftpReader aborts a stalled or cancelled transfer through the data
// connection's deadline. The connection stays locked until Close.
type ftpReader struct {
	r    *ftp.Response
	f    *ftpFS
	stop func() bool
	once sync.Once
}

const transferIdle = 3 * time.Minute

func (r *ftpReader) Read(p []byte) (int, error) {
	_ = r.r.SetDeadline(time.Now().Add(transferIdle))
	return r.r.Read(p)
}

func (r *ftpReader) Close() error {
	var err error
	r.once.Do(func() {
		r.stop()
		err = r.r.Close()
		r.f.mu.Unlock()
	})
	return err
}

func (f *ftpFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	f.mu.Lock()
	resp, err := f.c.Retr(p)
	if err != nil {
		f.mu.Unlock()
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = resp.SetDeadline(time.Unix(1, 0)) })
	return &ftpReader{r: resp, f: f, stop: stop}, nil
}

func (f *ftpFS) Put(p string, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.c.Stor(p, bytes.NewReader(data))
}

func (f *ftpFS) Remove(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.c.Delete(p)
}

func (f *ftpFS) Clone(ctx context.Context) (hostFS, error) {
	n := &ftpFS{h: f.h, forceHidden: f.forceHidden}
	if err := n.connect(ctx); err != nil {
		return nil, err
	}
	n.stopWatch = context.AfterFunc(ctx, n.abortAll)
	return n, nil
}

func (f *ftpFS) Close() error {
	if f.stopWatch != nil {
		f.stopWatch()
	}
	if f.c == nil {
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- f.c.Quit() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second): // a server that doesn't answer QUIT
		f.abortAll()
		return nil
	}
}

// ---------------------------------------------------------------------------
// SFTP
// ---------------------------------------------------------------------------

type sftpFS struct {
	h      Hosting
	client *ssh.Client
	sc     *sftp.Client
	shared bool // a clone: Close leaves the connection open
	stopKA func()
	home   string
	// newHostKey is set when the host key was seen for the first time.
	newHostKey *HostKeyInfo
}

func dialSFTP(ctx context.Context, h Hosting) (*sftpFS, error) {
	client, hk, err := dialSSH(ctx, DialOptions{Server: h.asServer()})
	if err != nil {
		return nil, err
	}
	sc, err := sftp.NewClient(client, sftp.MaxConcurrentRequestsPerFile(64))
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("SFTP başlatılamadı: %w", err)
	}
	f := &sftpFS{h: h, client: client, sc: sc, stopKA: startKeepalive(client, 30*time.Second), home: "/"}
	if wd, err := sc.Getwd(); err == nil && strings.HasPrefix(wd, "/") {
		f.home = path.Clean(wd)
	}
	if hk != nil && hk.New {
		f.newHostKey = hk
	}
	return f, nil
}

func (f *sftpFS) Describe() string   { return "SFTP" }
func (f *sftpFS) Home() string       { return f.home }
func (f *sftpFS) PreciseTimes() bool { return true }
func (f *sftpFS) SSH() *ssh.Client   { return f.client }

func (f *sftpFS) List(dir string) ([]hostEntry, error) {
	infos, err := f.sc.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]hostEntry, 0, len(infos))
	for _, fi := range infos {
		name := fi.Name()
		if name == "." || name == ".." {
			continue
		}
		mode := fi.Mode()
		if !mode.IsDir() && !mode.IsRegular() && mode&os.ModeSymlink == 0 {
			continue // devices, sockets, pipes
		}
		out = append(out, hostEntry{Name: name, Path: path.Join(dir, name), Size: fi.Size(), MTime: fi.ModTime(),
			Dir: fi.IsDir(), Link: fi.Mode()&os.ModeSymlink != 0})
	}
	return out, nil
}

type sftpReader struct {
	f    *sftp.File
	stop func() bool
}

func (r *sftpReader) Read(p []byte) (int, error)         { return r.f.Read(p) }
func (r *sftpReader) WriteTo(w io.Writer) (int64, error) { return r.f.WriteTo(w) } // concurrent requests
func (r *sftpReader) Close() error                       { r.stop(); return r.f.Close() }

func (f *sftpFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	fh, err := f.sc.Open(p)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = fh.Close() })
	return &sftpReader{f: fh, stop: stop}, nil
}

func (f *sftpFS) Put(p string, data []byte) error {
	fh, err := f.sc.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := fh.Write(data); err != nil {
		fh.Close()
		return err
	}
	if err := fh.Close(); err != nil {
		return err
	}
	_ = f.sc.Chmod(p, 0o644)
	return nil
}

func (f *sftpFS) Remove(p string) error { return f.sc.Remove(p) }

func (f *sftpFS) Clone(context.Context) (hostFS, error) {
	c := *f
	c.shared = true
	return &c, nil
}

func (f *sftpFS) Close() error {
	if f.shared {
		return nil
	}
	f.stopKA()
	f.sc.Close()
	return f.client.Close()
}

// ---------------------------------------------------------------------------

// openHostFS connects with the hosting's protocol.
func openHostFS(ctx context.Context, h Hosting) (hostFS, error) {
	if h.Protocol == "sftp" {
		return dialSFTP(ctx, h)
	}
	return dialFTP(ctx, h)
}

// hostingError explains FTP/SFTP failures in Turkish.
func hostingError(err error) string {
	if err == nil {
		return ""
	}
	var ue *UntrustedCertError
	if errors.As(err, &ue) {
		return "TLS sertifikası doğrulanamadı: " + ue.Info.Reason + ". Bağlantı testinde sertifikayı inceleyip güvenebilirsiniz."
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.HasPrefix(msg, "530") || strings.Contains(low, "login incorrect") || strings.Contains(low, "authentication failed"):
		return "Giriş başarısız: FTP kullanıcı adı veya parola hatalı. (" + msg + ")"
	case strings.Contains(low, "534") || strings.Contains(low, "auth tls") || strings.Contains(low, "tls not available") || strings.Contains(low, "502 auth"):
		return "Sunucu TLS desteklemiyor: bağlantı türünü \"FTP (şifresiz)\" yapmayı deneyin. (" + msg + ")"
	case strings.Contains(low, "550"):
		return "Dosya veya klasöre erişilemedi (yok ya da izin yok). (" + msg + ")"
	case strings.Contains(low, "421") && strings.Contains(low, "too many"):
		return "Sunucu aynı anda bu kadar bağlantıya izin vermiyor. (" + msg + ")"
	case strings.Contains(low, "425") || strings.Contains(low, "data connection"):
		return "Veri bağlantısı açılamadı (pasif mod / güvenlik duvarı). (" + msg + ")"
	case strings.Contains(low, "certificate") || strings.Contains(low, "x509"):
		return "TLS hatası: " + msg
	}
	return friendlyError(err)
}

// resolveRemote turns a configured path into an absolute one: empty means
// the login folder, a relative path is relative to it (like FTP clients).
func resolveRemote(home, p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" || p == "." || p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		p = strings.TrimPrefix(p, "~/")
	}
	if strings.HasPrefix(p, "/") {
		return path.Clean(p)
	}
	return path.Join(home, p)
}
