package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

const (
	testBotID = "5550001111"
	testToken = testBotID + ":AAFakeTokenForLocalTests_abcdefghijk"
)

// fakeBotAPI is a minimal Telegram Bot API stand-in that records requests.
type fakeBotAPI struct {
	mu     sync.Mutex
	calls  []fakeCall
	answer func(n int, c fakeCall) (int, string) // n = index of this call
}

type fakeCall struct {
	Token, Method string
	Form          map[string]string
}

func (f *fakeBotAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rest, ok := strings.CutPrefix(r.URL.Path, "/bot")
	tok, method, ok2 := strings.Cut(rest, "/")
	if !ok || !ok2 {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	c := fakeCall{Token: tok, Method: method, Form: map[string]string{}}
	for k := range r.PostForm {
		c.Form[k] = r.PostForm.Get(k)
	}
	f.mu.Lock()
	n := len(f.calls)
	f.calls = append(f.calls, c)
	answer := f.answer
	f.mu.Unlock()
	code, body := 200, `{"ok":true,"result":{}}`
	if tok != testToken {
		code, body = 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`
	} else if answer != nil {
		code, body = answer(n, c)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	io.WriteString(w, body)
}

func (f *fakeBotAPI) sent() []fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeCall
	for _, c := range f.calls {
		if c.Method == "sendMessage" {
			out = append(out, c)
		}
	}
	return out
}

// newTelegramTest starts a fake Bot API and a notifier pointing at it, with
// Telegram enabled for chatID.
func newTelegramTest(t *testing.T, chatID string) (*Notifier, *Store, *fakeBotAPI) {
	t.Helper()
	fake := &fakeBotAPI{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	old := telegramAPI
	telegramAPI = srv.URL
	t.Cleanup(func() { telegramAPI = old })

	store, err := OpenStore(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Telegram = TelegramSettings{Enabled: true, BotToken: testToken, ChatID: chatID}
	if err := store.UpdateSettings(s); err != nil {
		t.Fatalf("ayarlar: %v", err)
	}
	n := NewNotifier(store, log.New(io.Discard, "", 0))
	n.retryDelays = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond}
	return n, store, fake
}

func TestCheckTelegram(t *testing.T) {
	ok := []TelegramSettings{
		{BotToken: testToken, ChatID: "7949186991"},
		{BotToken: testToken, ChatID: "-1001234567890"},
		{BotToken: testToken, ChatID: "@yedek_kanali"},
	}
	for _, c := range ok {
		if err := checkTelegram(c, true); err != nil {
			t.Errorf("%q geçerli olmalı: %v", c.ChatID, err)
		}
	}
	bad := map[string]TelegramSettings{
		"botun kendi": {BotToken: testToken, ChatID: testBotID},
		"geçersiz":    {BotToken: testToken, ChatID: "abc 123"},
		"girilmedi":   {BotToken: testToken, ChatID: ""},
		"biçimi":      {BotToken: "12345", ChatID: "7949186991"},
	}
	for want, c := range bad {
		err := checkTelegram(c, true)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %q içeren hata bekleniyordu, gelen: %v", c, want, err)
		}
	}
	// Saving settings must reject the bot's own ID too.
	store, _ := OpenStore(filepath.Join(t.TempDir(), "config.json"))
	s := store.Settings()
	s.Telegram = TelegramSettings{Enabled: true, BotToken: testToken, ChatID: testBotID}
	if err := store.UpdateSettings(s); err == nil || !strings.Contains(err.Error(), "botun kendi") {
		t.Errorf("kayıt botun ID'sini kabul etmemeli: %v", err)
	}
}

func TestTelegramErrorHints(t *testing.T) {
	n, _, fake := newTelegramTest(t, "7949186991")
	fake.answer = func(_ int, c fakeCall) (int, string) {
		switch c.Form["chat_id"] {
		case "111":
			return 403, `{"ok":false,"error_code":403,"description":"Forbidden: the bot can't send messages to the bot"}`
		case "222":
			return 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
		case "333":
			return 403, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`
		}
		return 200, `{"ok":true,"result":{}}`
	}
	cases := map[string]string{"111": "bir bota ait", "222": "Başlat", "333": "engellenmiş"}
	for chat, want := range cases {
		err := n.sendTelegram(TelegramSettings{BotToken: testToken, ChatID: chat}, "x")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("chat %s: %q içeren hata bekleniyordu: %v", chat, want, err)
		}
	}
	err := n.sendTelegram(TelegramSettings{BotToken: testBotID + ":AAWrongTokenWrongTokenWrong", ChatID: "1"}, "x")
	if err == nil || !strings.Contains(err.Error(), "token geçersiz") {
		t.Errorf("yanlış token: %v", err)
	}
}

func TestTelegramRetriesTransientErrors(t *testing.T) {
	n, _, fake := newTelegramTest(t, "7949186991")
	fake.answer = func(i int, _ fakeCall) (int, string) {
		switch i {
		case 0:
			return 502, `<html>Bad Gateway</html>`
		case 1:
			return 429, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 1","parameters":{"retry_after":1}}`
		}
		return 200, `{"ok":true,"result":{}}`
	}
	start := time.Now()
	res := n.Send("[Remote Runner] deneme", "gövde")
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("tekrar denemeyle iletilmeliydi: %+v", res)
	}
	if got := len(fake.sent()); got != 3 {
		t.Errorf("3 deneme bekleniyordu, %d", got)
	}
	if time.Since(start) < time.Second {
		t.Errorf("retry_after beklenmedi")
	}
	if st := n.LastDelivery()["telegram"]; !st.OK || st.Subject != "[Remote Runner] deneme" {
		t.Errorf("son gönderim durumu: %+v", st)
	}

	// Configuration errors are not retried.
	fake.mu.Lock()
	fake.calls = nil
	fake.answer = func(int, fakeCall) (int, string) {
		return 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
	}
	fake.mu.Unlock()
	res = n.Send("s", "b")
	if len(res) != 1 || res[0].Err == nil || len(fake.sent()) != 1 {
		t.Errorf("400 tekrar denenmemeli: %+v, %d istek", res, len(fake.sent()))
	}
	if st := n.LastDelivery()["telegram"]; st.OK || !strings.Contains(st.Error, "chat not found") {
		t.Errorf("hata durumu kaydedilmedi: %+v", st)
	}
}

func TestTelegramRedactsTokenInNetworkErrors(t *testing.T) {
	n, _, _ := newTelegramTest(t, "7949186991")
	telegramAPI = "http://127.0.0.1:1" // nothing listens here
	n.retryDelays = nil
	err := n.deliverTelegram(TelegramSettings{BotToken: testToken, ChatID: "1"}, "x")
	if err == nil {
		t.Fatal("hata bekleniyordu")
	}
	if strings.Contains(err.Error(), "AAFakeToken") || !strings.Contains(err.Error(), "bağlanılamadı") {
		t.Errorf("token sızdı ya da mesaj anlaşılmaz: %v", err)
	}
	if !tgTransient(err) {
		t.Error("bağlantı hatası tekrar denenebilir olmalı")
	}
}

func TestTelegramMigratesSupergroup(t *testing.T) {
	n, store, fake := newTelegramTest(t, "-4001")
	fake.answer = func(_ int, c fakeCall) (int, string) {
		if c.Form["chat_id"] == "-4001" {
			return 400, `{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":-1009998887776}}`
		}
		return 200, `{"ok":true,"result":{}}`
	}
	if res := n.Send("s", "b"); len(res) != 1 || res[0].Err != nil {
		t.Fatalf("yeni gruba iletilmeliydi: %+v", res)
	}
	sent := fake.sent()
	if len(sent) != 2 || sent[1].Form["chat_id"] != "-1009998887776" {
		t.Errorf("istekler: %+v", sent)
	}
	if got := store.Settings().Telegram.ChatID; got != "-1009998887776" {
		t.Errorf("yeni chat ID kaydedilmedi: %s", got)
	}
}

func TestTelegramTruncate(t *testing.T) {
	s := strings.Repeat("😀", 3000) // 2 UTF-16 units each
	out := tgTruncate(s, tgMaxText)
	if n := len(utf16.Encode([]rune(out))); n > tgMaxText {
		t.Errorf("çok uzun: %d", n)
	}
	if !strings.HasSuffix(out, "…") {
		t.Error("kesilen metin … ile bitmeli")
	}
	if tgTruncate("kısa", tgMaxText) != "kısa" {
		t.Error("kısa metin değişmemeli")
	}
}

func TestFindTelegramChats(t *testing.T) {
	n, _, fake := newTelegramTest(t, "7949186991")
	fake.answer = func(_ int, c fakeCall) (int, string) {
		switch c.Method {
		case "getMe":
			return 200, `{"ok":true,"result":{"id":5550001111,"is_bot":true,"first_name":"NAS Bildirim","username":"nas_bildirim_bot"}}`
		case "getUpdates":
			return 200, `{"ok":true,"result":[
				{"update_id":1,"message":{"message_id":1,"chat":{"id":123456789,"type":"private","first_name":"Ali","last_name":"Veli","username":"aliveli"},"text":"/start"}},
				{"update_id":2,"my_chat_member":{"chat":{"id":-1001234567890,"type":"supergroup","title":"Yedek Bildirimleri"}}},
				{"update_id":3,"message":{"message_id":2,"chat":{"id":123456789,"type":"private","first_name":"Ali"},"text":"merhaba"}}
			]}`
		}
		return 400, `{"ok":false,"error_code":400,"description":"Bad Request"}`
	}
	bot, err := n.FindTelegramChats("") // empty = stored token
	if err != nil {
		t.Fatal(err)
	}
	if bot.Username != "nas_bildirim_bot" || len(bot.Chats) != 2 {
		t.Fatalf("bot: %+v", bot)
	}
	if bot.Chats[0].ID != 123456789 || bot.Chats[0].Title != "Ali" || bot.Chats[1].Title != "Yedek Bildirimleri" {
		t.Errorf("sohbetler (en yeni önce, tekrarsız): %+v", bot.Chats)
	}
	if _, err := n.FindTelegramChats("bozuk"); err == nil {
		t.Error("geçersiz token reddedilmeli")
	}
}

// The whole path: a failed run → notification → message at the Bot API →
// outcome written into the run's log.
func TestFinalizeSendsTelegramAndLogsOutcome(t *testing.T) {
	n, store, fake := newTelegramTest(t, "7949186991")
	dir := t.TempDir()
	hist, err := OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	eng := NewEngine(store, hist, n, nil, dir, nil, log.New(io.Discard, "", 0))
	job := Job{ID: "j1", Name: "VICIdial yedek <test>", NotifyOnFail: true}
	srv := Server{ID: "s1", Name: "VICI", Host: "10.0.0.5", User: "root"}

	run := func(chat string) string {
		s := store.Settings()
		s.Telegram.ChatID = chat
		if err := store.UpdateSettings(s); err != nil {
			t.Fatal(err)
		}
		_, cancel := context.WithCancelCause(context.Background())
		ar := &activeRun{rec: RunRecord{ID: newRunID(), JobID: job.ID, JobName: job.Name, ServerName: srv.Name, Status: "running", Start: time.Now()}, cancel: cancel}
		lw, err := newRunLog(hist.LogPath(ar.rec.ID), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		ar.log = lw
		lw.Error("mysqldump: Access denied")
		code := 2
		eng.finalize(ar, job, srv, runOutcome{status: "failed", err: "Script hata verdi (çıkış kodu 2)", exitCode: &code})
		lw.Close() // what execute does when it returns
		eng.wg.Wait()
		b, _ := os.ReadFile(hist.LogPath(ar.rec.ID))
		return string(b)
	}

	logText := run("7949186991")
	sent := fake.sent()
	if len(sent) != 1 {
		t.Fatalf("1 mesaj bekleniyordu: %d", len(sent))
	}
	text := sent[0].Form["text"]
	for _, want := range []string{"Başarısız", "VICIdial yedek <test>", "çıkış kodu 2", "Access denied", "NAS: "} {
		if !strings.Contains(text, want) {
			t.Errorf("mesajda %q yok:\n%s", want, text)
		}
	}
	if !strings.Contains(logText, "Telegram bildirimi gönderildi") {
		t.Errorf("log'da gönderim sonucu yok:\n%s", logText)
	}

	fake.mu.Lock()
	fake.answer = func(int, fakeCall) (int, string) {
		return 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`
	}
	fake.mu.Unlock()
	logText = run("123")
	if !strings.Contains(logText, "Telegram bildirimi gönderilemedi") || !strings.Contains(logText, "Başlat") {
		t.Errorf("başarısız gönderim log'a yazılmadı:\n%s", logText)
	}
}

func TestSettingsDTOHidesToken(t *testing.T) {
	// The last delivery status is served with settings; make sure it can't
	// carry the token (errors are redacted before they are stored).
	n, _, _ := newTelegramTest(t, "7949186991")
	telegramAPI = "http://127.0.0.1:1"
	n.retryDelays = nil
	n.Send("s", "b")
	b, _ := json.Marshal(n.LastDelivery())
	if strings.Contains(string(b), "AAFakeToken") {
		t.Errorf("token durum bilgisinde: %s", b)
	}
}
