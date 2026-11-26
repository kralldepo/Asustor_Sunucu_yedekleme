package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

type Notifier struct {
	store *Store
	log   *log.Logger
	http  *http.Client
	// retryDelays are the waits between attempts of a background Telegram
	// notification (network errors, Telegram 5xx, rate limit).
	retryDelays []time.Duration

	mu   sync.Mutex
	last map[string]DeliveryStatus // channel -> last attempt
}

// DeliveryStatus is the outcome of the last message sent on a channel.
type DeliveryStatus struct {
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Subject string    `json:"subject"`
	Error   string    `json:"error,omitempty"`
}

// ChannelResult is the outcome of one message on one channel.
type ChannelResult struct {
	Channel string
	Err     error
}

func NewNotifier(store *Store, lg *log.Logger) *Notifier {
	return &Notifier{store: store, log: lg, http: &http.Client{Timeout: 20 * time.Second},
		retryDelays: []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute},
		last:        map[string]DeliveryStatus{}}
}

func channelName(ch string) string {
	if ch == "email" {
		return "E-posta"
	}
	return "Telegram"
}

func (n *Notifier) record(ch, subject string, err error) {
	st := DeliveryStatus{At: time.Now(), OK: err == nil, Subject: subject}
	if err != nil {
		st.Error = err.Error()
		n.log.Printf("%s bildirimi gönderilemedi: %v", channelName(ch), err)
	}
	n.mu.Lock()
	n.last[ch] = st
	n.mu.Unlock()
}

// LastDelivery returns the last delivery attempt per channel.
func (n *Notifier) LastDelivery() map[string]DeliveryStatus {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make(map[string]DeliveryStatus, len(n.last))
	for k, v := range n.last {
		out[k] = v
	}
	return out
}

func (n *Notifier) hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		h = "NAS"
	}
	return h
}

// Send delivers a message to all enabled channels and reports the outcome
// per channel. Telegram retries transient failures (see retryDelays).
func (n *Notifier) Send(subject, body string) []ChannelResult {
	s := n.store.Settings()
	var res []ChannelResult
	if s.Email.Enabled {
		err := sendEmail(s.Email, subject, body)
		n.record("email", subject, err)
		res = append(res, ChannelResult{"email", err})
	}
	if s.Telegram.Enabled {
		err := n.deliverTelegram(s.Telegram, subject+"\n\n"+body)
		n.record("telegram", subject, err)
		res = append(res, ChannelResult{"telegram", err})
	}
	return res
}

// SendTest sends a test message to one channel using the given settings
// (falling back to stored secrets when fields are empty).
func (n *Notifier) SendTest(channel string, in Settings) error {
	stored := n.store.Settings()
	subject := "[Remote Runner] Test bildirimi"
	body := fmt.Sprintf("Bu bir test mesajıdır.\nNAS: %s\nZaman: %s\n\nBu mesajı aldıysanız bildirim ayarları çalışıyor.",
		n.hostname(), time.Now().In(stored.Location()).Format("2006-01-02 15:04:05"))
	switch channel {
	case "email":
		cfg := in.Email
		if cfg.Password == "" {
			cfg.Password = stored.Email.Password
		}
		if cfg.Host == "" {
			return errors.New("SMTP sunucusu girilmedi")
		}
		if cfg.From == "" {
			cfg.From = cfg.Username
		}
		err := sendEmail(cfg, subject, body)
		n.record("email", subject, err)
		return err
	case "telegram":
		cfg := in.Telegram
		cfg.BotToken = strings.TrimSpace(cfg.BotToken)
		cfg.ChatID = strings.TrimSpace(cfg.ChatID)
		if cfg.BotToken == "" {
			cfg.BotToken = stored.Telegram.BotToken
		}
		if err := checkTelegram(cfg, true); err != nil {
			return err
		}
		err := n.sendTelegram(cfg, subject+"\n\n"+body)
		n.record("telegram", subject, err)
		return err
	}
	return errors.New("bilinmeyen kanal")
}

func (n *Notifier) SendRun(rec RunRecord, srv Server, tail []string) []ChannelResult {
	loc := n.store.Settings().Location()
	icon := "✅"
	if rec.Status != "success" {
		icon = "❌"
	}
	subject := fmt.Sprintf("[Remote Runner] %s %s: %s (%s)", icon, statusText(rec.Status), rec.JobName, srv.Name)
	var b strings.Builder
	fmt.Fprintf(&b, "Görev: %s\n", rec.JobName)
	fmt.Fprintf(&b, "Sunucu: %s (%s@%s)\n", srv.Name, srv.User, srv.Host)
	fmt.Fprintf(&b, "Durum: %s", statusText(rec.Status))
	if rec.ExitCode != nil {
		fmt.Fprintf(&b, " (çıkış kodu %d)", *rec.ExitCode)
	}
	b.WriteString("\n")
	fmt.Fprintf(&b, "Başlangıç: %s\n", rec.Start.In(loc).Format("2006-01-02 15:04:05"))
	if rec.End != nil {
		fmt.Fprintf(&b, "Süre: %s\n", humanDuration(rec.End.Sub(rec.Start)))
	}
	if len(rec.Files) > 0 {
		fmt.Fprintf(&b, "Dosyalar: %d dosya, %s → %s\n", len(rec.Files), humanBytes(rec.Bytes), rec.DestPath)
		for i, f := range rec.Files {
			if i >= 10 {
				fmt.Fprintf(&b, "  … ve %d dosya daha\n", len(rec.Files)-10)
				break
			}
			name := f.Local
			if rec.DestPath != "" && strings.HasPrefix(name, rec.DestPath+"/") {
				name = name[len(rec.DestPath)+1:]
			}
			fmt.Fprintf(&b, "  • %s (%s)\n", name, humanBytes(f.Size))
		}
	}
	if rec.Error != "" {
		label := "Hata"
		if rec.Status == "success" {
			label = "Not"
		}
		fmt.Fprintf(&b, "%s: %s\n", label, rec.Error)
	}
	if len(tail) > 0 && rec.Status != "success" {
		// Keep the message well under Telegram's limit so the footer survives.
		b.WriteString("\nSon log satırları:\n")
		for _, l := range tail[max(0, len(tail)-15):] {
			if r := []rune(l); len(r) > 300 {
				l = string(r[:300]) + "…"
			}
			b.WriteString(l + "\n")
		}
	}
	fmt.Fprintf(&b, "\nNAS: %s", n.hostname())
	return n.Send(subject, b.String())
}

// ---------------------------------------------------------------------------
// E-mail (SMTP with STARTTLS / implicit TLS, PLAIN or LOGIN auth)
// ---------------------------------------------------------------------------

func sendEmail(cfg EmailSettings, subject, body string) error {
	to, err := parseAddressList(cfg.To)
	if err != nil {
		return fmt.Errorf("alıcı adresleri geçersiz: %v", err)
	}
	from := cfg.From
	if from == "" {
		from = cfg.Username
	}
	if _, err := parseAddressList(from); err != nil {
		return fmt.Errorf("gönderen adresi geçersiz")
	}
	host := strings.Trim(cfg.Host, "[]")
	addr := net.JoinHostPort(host, strconv.Itoa(cfg.Port))
	tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 20 * time.Second}

	var conn net.Conn
	if cfg.Security == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("SMTP sunucusuna bağlanılamadı: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("SMTP hatası: %w", err)
	}
	defer c.Close()
	h, _ := os.Hostname()
	if h == "" || !strings.Contains(h, ".") {
		h = "remoterunner.local"
	}
	if err := c.Hello(h); err != nil {
		return fmt.Errorf("SMTP HELO hatası: %w", err)
	}
	if cfg.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("sunucu STARTTLS desteklemiyor (güvenlik ayarını SSL/TLS veya Yok yapın)")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS başarısız: %w", err)
		}
	}
	if cfg.Username != "" {
		_, isTLS := c.TLSConnectionState()
		if !isTLS && cfg.Security == "none" && !isLocalHost(host) {
			return errors.New("şifresiz bağlantıda parola gönderilmez; güvenliği STARTTLS veya SSL/TLS yapın")
		}
		var auth smtp.Auth
		_, mechs := c.Extension("AUTH")
		mechs = strings.ToUpper(mechs)
		switch {
		case strings.Contains(mechs, "PLAIN"):
			auth = &plainAuth{user: cfg.Username, pass: cfg.Password}
		case strings.Contains(mechs, "LOGIN"):
			auth = &loginAuth{user: cfg.Username, pass: cfg.Password}
		default:
			auth = &plainAuth{user: cfg.Username, pass: cfg.Password}
		}
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("SMTP kimlik doğrulama başarısız: %w", err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("gönderen reddedildi: %w", err)
	}
	for _, r := range to {
		if err := c.Rcpt(r); err != nil {
			return fmt.Errorf("alıcı reddedildi (%s): %w", r, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(buildMessage(from, to, subject, body)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mesaj gönderilemedi: %w", err)
	}
	return c.Quit()
}

func isLocalHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func buildMessage(from string, to []string, subject, body string) []byte {
	var b bytes.Buffer
	b.WriteString("From: Remote Runner <" + from + ">\r\n")
	b.WriteString("To: " + strings.Join(to, ", ") + "\r\n")
	b.WriteString("Subject: " + mime.BEncoding.Encode("utf-8", subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + randomToken(12) + "@remoterunner>\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return b.Bytes()
}

// plainAuth is like smtp.PlainAuth but the TLS check is done by the caller.
type plainAuth struct{ user, pass string }

func (a *plainAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
}

func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("beklenmeyen sunucu yanıtı")
	}
	return nil, nil
}

type loginAuth struct{ user, pass string }

func (a *loginAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	q := strings.ToLower(strings.TrimSpace(string(fromServer)))
	switch {
	case strings.Contains(q, "user"):
		return []byte(a.user), nil
	case strings.Contains(q, "pass"):
		return []byte(a.pass), nil
	}
	return nil, fmt.Errorf("beklenmeyen LOGIN sorusu: %q", fromServer)
}

// ---------------------------------------------------------------------------
// Telegram (Bot API)
// ---------------------------------------------------------------------------

// telegramAPI is the Bot API base URL. RR_TELEGRAM_API overrides it (a
// self-hosted Bot API server, or a mock in tests).
var telegramAPI = func() string {
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("RR_TELEGRAM_API")), "/"); v != "" {
		return v
	}
	return "https://api.telegram.org"
}()

const tgMaxText = 4096 // sendMessage limit, in UTF-16 code units

var (
	tgTokenRe  = regexp.MustCompile(`^\d{3,20}:[A-Za-z0-9_-]{20,}$`)
	tgChatIDRe = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z][A-Za-z0-9_]{3,31})$`)
	tgBotPath  = regexp.MustCompile(`/bot[^/\s"']+`)
)

// checkTelegram validates the bot token (and the chat ID when needChat). It
// catches the common mistake of entering the bot's own ID — the number before
// ':' in the token — as chat ID, which Telegram rejects with "Forbidden: the
// bot can't send messages to the bot".
func checkTelegram(t TelegramSettings, needChat bool) error {
	if t.BotToken == "" {
		return verr("Telegram bot token girilmedi")
	}
	if !tgTokenRe.MatchString(t.BotToken) {
		return verr("Bot token biçimi geçersiz: @BotFather'ın verdiği token'ın tamamını yapıştırın (örnek 123456789:AAH…)")
	}
	if !needChat {
		return nil
	}
	if t.ChatID == "" {
		return verr("Telegram chat ID girilmedi")
	}
	if !tgChatIDRe.MatchString(t.ChatID) {
		return verr("Chat ID geçersiz: kişi için 123456789, grup için -100… biçiminde bir sayı ya da @kanaladi olmalı")
	}
	if botID, _, _ := strings.Cut(t.BotToken, ":"); t.ChatID == botID {
		return verr("Chat ID botun kendi ID'si (%s, token'ın başındaki sayı). Bildirimin gideceği kişinin veya grubun ID'sini girin; \"Chat ID'yi bul\" düğmesini kullanabilirsiniz.", botID)
	}
	return nil
}

// tgAPIError is an error answer of the Bot API.
type tgAPIError struct {
	Code        int
	Description string
	RetryAfter  int
	MigrateTo   int64
}

func (e *tgAPIError) Error() string {
	msg := "Telegram hatası: " + e.Description
	if h := e.hint(); h != "" {
		msg += " — " + h
	}
	return msg
}

// hint explains the common Bot API errors in Turkish.
func (e *tgAPIError) hint() string {
	d := strings.ToLower(e.Description)
	switch {
	case e.MigrateTo != 0:
		return fmt.Sprintf("grup süper gruba dönüştürülmüş, yeni chat ID: %d", e.MigrateTo)
	case e.Code == 401 || strings.Contains(d, "unauthorized"):
		return "bot token geçersiz; @BotFather'daki token'ı kontrol edin (token yenilendiyse yenisini girin)"
	case strings.Contains(d, "send messages to the bot"), strings.Contains(d, "bots can't send messages to bots"):
		return "chat ID bir bota ait (çoğunlukla token'ın başındaki sayı); kendi kullanıcı ID'nizi veya grup ID'sini girin"
	case strings.Contains(d, "chat not found"):
		return "bu chat ID'ye ulaşılamıyor; Telegram'da botunuzu açıp Başlat'a (/start) basın, grup ise botu gruba ekleyin, sonra \"Chat ID'yi bul\" ile seçin"
	case strings.Contains(d, "blocked by the user"):
		return "bot engellenmiş; Telegram'da botun sohbetini açıp engeli kaldırın"
	case strings.Contains(d, "initiate conversation"):
		return "bot size ilk mesajı atamaz; Telegram'da botunuzu açıp Başlat'a (/start) basın"
	case strings.Contains(d, "not a member"), strings.Contains(d, "kicked"), strings.Contains(d, "chat was deleted"):
		return "bot bu grupta veya kanalda değil; botu ekleyin (kanalda yönetici yapın)"
	case strings.Contains(d, "not enough rights"), strings.Contains(d, "administrator rights"):
		return "botun bu sohbete yazma izni yok (kanalda botu yönetici yapın)"
	case e.Code == 429:
		return fmt.Sprintf("çok sık mesaj gönderildi, %d sn sonra tekrar deneyin", e.RetryAfter)
	case e.Code == 409:
		return "botta webhook tanımlı ya da bot başka bir programda kullanılıyor; chat ID'yi elle girin"
	case e.Code == 404:
		return "Telegram API adresi bulunamadı; bot token'ı kontrol edin"
	}
	return ""
}

// tgNetError is a connection failure (DNS, TLS, timeout, no internet).
type tgNetError struct{ msg string }

func (e *tgNetError) Error() string { return "Telegram'a bağlanılamadı: " + e.msg }

// tgTransient reports whether trying again later may succeed.
func tgTransient(err error) bool {
	var ae *tgAPIError
	if errors.As(err, &ae) {
		return ae.Code == 429 || ae.Code >= 500
	}
	var ne *tgNetError
	return errors.As(err, &ne)
}

// redactToken removes the bot token from error texts: Go's HTTP errors
// include the request URL, and the token is part of it.
func redactToken(s, token string) string {
	if token != "" {
		s = strings.ReplaceAll(s, token, "***")
		s = strings.ReplaceAll(s, url.PathEscape(token), "***")
	}
	return tgBotPath.ReplaceAllString(s, "/bot***")
}

// tgTruncate shortens s to max UTF-16 code units (how Telegram counts).
func tgTruncate(s string, max int) string {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	if n <= max {
		return s
	}
	n = 0
	for i, r := range s {
		w := utf16.RuneLen(r)
		if n+w > max-1 {
			return s[:i] + "…"
		}
		n += w
	}
	return s
}

// tgCall performs one Bot API method call and decodes its result into out.
func (n *Notifier) tgCall(ctx context.Context, token, method string, params url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, telegramAPI+"/bot"+url.PathEscape(token)+"/"+method,
		strings.NewReader(params.Encode()))
	if err != nil {
		return errors.New(redactToken(err.Error(), token))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := n.http.Do(req)
	if err != nil {
		return &tgNetError{msg: redactToken(err.Error(), token)}
	}
	defer resp.Body.Close()
	var r struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter      int   `json:"retry_after"`
			MigrateToChatID int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&r); err != nil || (!r.OK && r.Description == "" && r.ErrorCode == 0) {
		// Not a Bot API answer (proxy, outage page).
		return &tgAPIError{Code: resp.StatusCode, Description: "beklenmeyen yanıt (HTTP " + resp.Status + ")"}
	}
	if !r.OK {
		code := r.ErrorCode
		if code == 0 {
			code = resp.StatusCode
		}
		return &tgAPIError{Code: code, Description: r.Description, RetryAfter: r.Parameters.RetryAfter, MigrateTo: r.Parameters.MigrateToChatID}
	}
	if out != nil && len(r.Result) > 0 {
		if err := json.Unmarshal(r.Result, out); err != nil {
			return fmt.Errorf("Telegram yanıtı okunamadı: %v", err)
		}
	}
	return nil
}

// sendTelegram sends one message (single attempt).
func (n *Notifier) sendTelegram(cfg TelegramSettings, text string) error {
	form := url.Values{}
	form.Set("chat_id", cfg.ChatID)
	form.Set("text", tgTruncate(text, tgMaxText))
	form.Set("link_preview_options", `{"is_disabled":true}`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return n.tgCall(ctx, cfg.BotToken, "sendMessage", form, nil)
}

// deliverTelegram sends a notification and retries transient failures, so a
// short internet or Telegram outage at night doesn't lose it. A group that
// became a supergroup is followed to its new chat ID, which is also saved.
func (n *Notifier) deliverTelegram(cfg TelegramSettings, text string) error {
	migrated := false
	for attempt := 0; ; attempt++ {
		err := n.sendTelegram(cfg, text)
		if err == nil {
			return nil
		}
		var ae *tgAPIError
		isAPI := errors.As(err, &ae)
		if isAPI && ae.MigrateTo != 0 && !migrated {
			migrated = true
			newID := strconv.FormatInt(ae.MigrateTo, 10)
			if n.store.MigrateTelegramChat(cfg.ChatID, newID) {
				n.log.Printf("telegram: grup süper gruba dönüştü, chat ID %s → %s olarak kaydedildi", cfg.ChatID, newID)
			}
			cfg.ChatID = newID
			continue
		}
		if attempt >= len(n.retryDelays) || !tgTransient(err) {
			return err
		}
		wait := n.retryDelays[attempt]
		if isAPI && ae.RetryAfter > 0 {
			wait = min(time.Duration(ae.RetryAfter+1)*time.Second, 10*time.Minute)
		}
		n.log.Printf("telegram bildirimi gönderilemedi, %s sonra tekrar denenecek: %v", wait, err)
		time.Sleep(wait)
	}
}

// TelegramChat is a chat that recently wrote to the bot.
type TelegramChat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"` // private | group | supergroup | channel
	Title string `json:"title"`
}

// TelegramBot describes the bot of a token and the chats it has seen.
type TelegramBot struct {
	ID       int64          `json:"id"`
	Username string         `json:"username"`
	Name     string         `json:"name"`
	Chats    []TelegramChat `json:"chats"`
}

type tgChat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type tgChatHolder struct {
	Chat tgChat `json:"chat"`
}

// FindTelegramChats checks the token (getMe) and lists the chats that wrote
// to the bot recently (getUpdates; nothing is marked as read), so the user
// can pick the chat ID instead of copying it by hand.
func (n *Notifier) FindTelegramChats(token string) (*TelegramBot, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		token = n.store.Settings().Telegram.BotToken
	}
	if err := checkTelegram(TelegramSettings{BotToken: token}, false); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var me struct {
		ID        int64  `json:"id"`
		FirstName string `json:"first_name"`
		Username  string `json:"username"`
	}
	if err := n.tgCall(ctx, token, "getMe", url.Values{}, &me); err != nil {
		return nil, err
	}
	var updates []struct {
		Message       *tgChatHolder `json:"message"`
		EditedMessage *tgChatHolder `json:"edited_message"`
		ChannelPost   *tgChatHolder `json:"channel_post"`
		MyChatMember  *tgChatHolder `json:"my_chat_member"`
		ChatMember    *tgChatHolder `json:"chat_member"`
	}
	if err := n.tgCall(ctx, token, "getUpdates", url.Values{"limit": {"100"}, "timeout": {"0"}}, &updates); err != nil {
		return nil, err
	}
	bot := &TelegramBot{ID: me.ID, Username: me.Username, Name: me.FirstName, Chats: []TelegramChat{}}
	seen := map[int64]bool{}
	for i := len(updates) - 1; i >= 0; i-- { // newest first
		u := updates[i]
		for _, h := range []*tgChatHolder{u.Message, u.EditedMessage, u.ChannelPost, u.MyChatMember, u.ChatMember} {
			if h == nil || h.Chat.ID == 0 || h.Chat.ID == me.ID || seen[h.Chat.ID] {
				continue
			}
			seen[h.Chat.ID] = true
			c := h.Chat
			title := c.Title
			if title == "" {
				title = strings.TrimSpace(c.FirstName + " " + c.LastName)
			}
			if c.Username != "" {
				if title == "" {
					title = "@" + c.Username
				} else {
					title += " (@" + c.Username + ")"
				}
			}
			bot.Chats = append(bot.Chats, TelegramChat{ID: c.ID, Type: c.Type, Title: title})
		}
	}
	return bot, nil
}
