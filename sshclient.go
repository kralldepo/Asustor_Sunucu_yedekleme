package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// ---------------------------------------------------------------------------
// App key (ed25519) used for "appkey" authentication.
// ---------------------------------------------------------------------------

type AppKey struct {
	Signer      ssh.Signer
	PublicLine  string // authorized_keys line
	Fingerprint string
}

func loadOrCreateAppKey(dataDir string) (*AppKey, error) {
	dir := filepath.Join(dataDir, "ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dir, "id_ed25519")
	b, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		_, priv, gerr := ed25519.GenerateKey(rand.Reader)
		if gerr != nil {
			return nil, gerr
		}
		host, _ := os.Hostname()
		if host == "" {
			host = "nas"
		}
		block, merr := ssh.MarshalPrivateKey(priv, "remoterunner@"+host)
		if merr != nil {
			return nil, merr
		}
		b = pem.EncodeToMemory(block)
		if werr := writeFileAtomic(keyPath, b, 0o600, false); werr != nil {
			return nil, werr
		}
	} else if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey(b)
	if err != nil {
		return nil, fmt.Errorf("uygulama anahtarı okunamadı: %w", err)
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "nas"
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " remoterunner@" + host
	_ = os.WriteFile(keyPath+".pub", []byte(line+"\n"), 0o644)
	return &AppKey{Signer: signer, PublicLine: line, Fingerprint: ssh.FingerprintSHA256(signer.PublicKey())}, nil
}

func parsePrivateKey(pemText, passphrase string) (ssh.Signer, error) {
	data := []byte(strings.TrimSpace(strings.ReplaceAll(pemText, "\r\n", "\n")) + "\n")
	if passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase(data, []byte(passphrase))
	}
	s, err := ssh.ParsePrivateKey(data)
	var missing *ssh.PassphraseMissingError
	if errors.As(err, &missing) {
		return nil, errors.New("anahtar parola korumalı, parolasını girin")
	}
	return s, err
}

// ---------------------------------------------------------------------------
// Dialing with TOFU host key verification
// ---------------------------------------------------------------------------

type HostKeyMismatchError struct {
	Expected string
	Got      string
}

func (e *HostKeyMismatchError) Error() string {
	return fmt.Sprintf("sunucu anahtarı değişmiş! Kayıtlı: %s, gelen: %s", e.Expected, e.Got)
}

type HostKeyInfo struct {
	Key         ssh.PublicKey
	Line        string
	Fingerprint string
	New         bool
}

func hostKeyAlgos(keyType string) []string {
	if keyType == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
	}
	return []string{keyType}
}

type DialOptions struct {
	Server   Server
	AppKey   *AppKey
	Password string // overrides server password (used for key installation)
	Timeout  time.Duration
}

// dialSSH connects to a server. When the server has no stored host key, the
// presented key is accepted and returned with New=true (trust on first use).
func dialSSH(ctx context.Context, o DialOptions) (*ssh.Client, *HostKeyInfo, error) {
	srv := o.Server
	if o.Timeout == 0 {
		o.Timeout = 25 * time.Second
	}
	var auths []ssh.AuthMethod
	switch {
	case o.Password != "":
		pw := o.Password
		auths = append(auths, ssh.Password(pw), ssh.KeyboardInteractive(kbdAnswer(pw)))
	case srv.AuthType == "appkey":
		if o.AppKey == nil {
			return nil, nil, errors.New("uygulama anahtarı yok")
		}
		auths = append(auths, ssh.PublicKeys(o.AppKey.Signer))
	case srv.AuthType == "key":
		signer, err := parsePrivateKey(srv.PrivateKey, srv.Passphrase)
		if err != nil {
			return nil, nil, fmt.Errorf("özel anahtar okunamadı: %w", err)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	case srv.AuthType == "password":
		auths = append(auths, ssh.Password(srv.Password), ssh.KeyboardInteractive(kbdAnswer(srv.Password)))
	default:
		return nil, nil, errors.New("kimlik doğrulama türü geçersiz")
	}

	var stored ssh.PublicKey
	if strings.TrimSpace(srv.HostKey) != "" {
		k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(srv.HostKey))
		if err != nil {
			return nil, nil, fmt.Errorf("kayıtlı sunucu anahtarı bozuk, sıfırlayın: %w", err)
		}
		stored = k
	}
	hk := &HostKeyInfo{}
	cfg := &ssh.ClientConfig{
		User:          srv.User,
		Auth:          auths,
		ClientVersion: "SSH-2.0-RemoteRunner",
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			hk.Key = key
			hk.Fingerprint = ssh.FingerprintSHA256(key)
			hk.Line = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
			if stored == nil {
				hk.New = true
				return nil
			}
			if bytes.Equal(stored.Marshal(), key.Marshal()) {
				return nil
			}
			return &HostKeyMismatchError{Expected: ssh.FingerprintSHA256(stored), Got: hk.Fingerprint}
		},
	}
	if stored != nil {
		cfg.HostKeyAlgorithms = hostKeyAlgos(stored.Type())
	}
	port := srv.Port
	if port == 0 {
		port = 22
	}
	addr := net.JoinHostPort(strings.Trim(srv.Host, "[]"), strconv.Itoa(port))
	d := net.Dialer{Timeout: o.Timeout, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, hk, err
	}
	_ = conn.SetDeadline(time.Now().Add(o.Timeout + 10*time.Second))
	// Abort the handshake if the context is cancelled.
	hsDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-hsDone:
		}
	}()
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	close(hsDone)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, hk, ctx.Err()
		}
		var mm *HostKeyMismatchError
		if errors.As(err, &mm) {
			return nil, hk, mm
		}
		return nil, hk, err
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), hk, nil
}

func kbdAnswer(pw string) ssh.KeyboardInteractiveChallenge {
	return func(user, instruction string, questions []string, echos []bool) ([]string, error) {
		answers := make([]string, len(questions))
		for i := range questions {
			answers[i] = pw
		}
		return answers, nil
	}
}

// startKeepalive pings the server and closes the client when it stops answering.
func startKeepalive(client *ssh.Client, interval time.Duration) (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				res := make(chan error, 1)
				go func() {
					_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
					res <- err
				}()
				select {
				case err := <-res:
					if err != nil {
						client.Close()
						return
					}
				case <-time.After(3 * interval):
					client.Close()
					return
				case <-done:
					return
				}
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

// runShort runs a short command and returns its output.
func runShort(ctx context.Context, client *ssh.Client, cmd string, stdin io.Reader, timeout time.Duration) (string, string, int, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", "", -1, err
	}
	defer sess.Close()
	var out, errb limitedBuffer
	out.max, errb.max = 1<<20, 64<<10
	sess.Stdout = &out
	sess.Stderr = &errb
	if stdin != nil {
		sess.Stdin = stdin
	}
	if err := sess.Start(cmd); err != nil {
		return "", "", -1, err
	}
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()
	var timer <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timer = t.C
	}
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = sess.Signal(ssh.SIGKILL)
		sess.Close()
		return out.String(), errb.String(), -1, ctx.Err()
	case <-timer:
		_ = sess.Signal(ssh.SIGKILL)
		sess.Close()
		return out.String(), errb.String(), -1, errors.New("komut zaman aşımına uğradı")
	}
	code := 0
	if err != nil {
		var ee *ssh.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitStatus()
			err = nil
		} else {
			code = -1
		}
	}
	return out.String(), errb.String(), code, err
}

type limitedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if room := l.max - l.buf.Len(); room > 0 {
		if len(p) > room {
			l.buf.Write(p[:room])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func hostKeyFingerprint(line string) string {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return "?"
	}
	return ssh.FingerprintSHA256(k)
}

// checkSFTP reports whether the SFTP subsystem can be opened.
func checkSFTP(client *ssh.Client) (bool, string) {
	sess, err := client.NewSession()
	if err != nil {
		return false, err.Error()
	}
	defer sess.Close()
	if err := sess.RequestSubsystem("sftp"); err != nil {
		return false, "SFTP alt sistemi açılamadı (sshd_config içinde 'Subsystem sftp' satırını kontrol edin)"
	}
	return true, ""
}

// shQuote quotes a string for POSIX sh.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// friendlyError turns common SSH/network errors into Turkish explanations.
func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	var mm *HostKeyMismatchError
	if errors.As(err, &mm) {
		return "Sunucunun SSH anahtarı değişmiş! Sunucu yeniden kurulduysa Sunucular sayfasından anahtarı sıfırlayın; aksi halde bağlantı güvenli olmayabilir. (" + mm.Error() + ")"
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case errors.Is(err, context.Canceled):
		return "İşlem iptal edildi"
	case strings.Contains(low, "unable to authenticate") || strings.Contains(low, "no supported methods remain") ||
		strings.Contains(low, "unexpected message type 51"):
		return "Kimlik doğrulama başarısız: kullanıcı adı, parola veya anahtarı kontrol edin. Uygulama anahtarı kullanılıyorsa sunucunun authorized_keys dosyasına eklendiğinden emin olun. (" + msg + ")"
	case strings.Contains(low, "connection refused"):
		return "Bağlantı reddedildi: SSH portu kapalı veya SSH servisi çalışmıyor. (" + msg + ")"
	case strings.Contains(low, "i/o timeout") || strings.Contains(low, "deadline exceeded") || strings.Contains(low, "timed out"):
		return "Zaman aşımı: sunucuya ulaşılamıyor (adres, port veya güvenlik duvarını kontrol edin). (" + msg + ")"
	case strings.Contains(low, "no such host"):
		return "Sunucu adı çözümlenemedi (DNS). (" + msg + ")"
	case strings.Contains(low, "network is unreachable") || strings.Contains(low, "no route to host"):
		return "Ağ erişilemez: NAS sunucuya ulaşamıyor. (" + msg + ")"
	case strings.Contains(low, "subsystem request failed") || strings.Contains(low, "sftp"):
		return "SFTP kullanılamıyor: sunucuda SFTP alt sistemi kapalı olabilir (sshd_config: Subsystem sftp). (" + msg + ")"
	case strings.Contains(low, "connection reset") || strings.Contains(low, "eof"):
		return "Bağlantı sunucu tarafından kapatıldı. (" + msg + ")"
	}
	return msg
}

func isPermanentDialError(err error) bool {
	var mm *HostKeyMismatchError
	if errors.As(err, &mm) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "unable to authenticate") || strings.Contains(low, "unexpected message type 51") || strings.Contains(low, "özel anahtar") ||
		strings.Contains(low, "sunucu anahtarı") || errors.Is(err, context.Canceled)
}
