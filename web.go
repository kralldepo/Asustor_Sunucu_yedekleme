package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

//go:embed ui
var uiFS embed.FS

const (
	sessionCookie = "rr_session"
	sessionTTL    = 12 * time.Hour
	csrfHeader    = "X-Requested-With"
	csrfValue     = "remoterunner"
)

type Web struct {
	store   *Store
	hist    *History
	engine  *Engine
	health  *Health
	notify  *Notifier
	appKey  *AppKey
	roots   []string
	dataDir string
	version string
	uiDir   string // development: serve UI files from disk
	log     *log.Logger

	smu       sync.Mutex
	sessSaved time.Time
	sessions  map[string]time.Time
	fails     map[string]*loginFail
}

type loginFail struct {
	count        int
	first        time.Time
	blockedUntil time.Time
}

func (w *Web) Handler() http.Handler {
	if w.sessions == nil {
		w.sessions = map[string]time.Time{}
		w.loadSessions()
	}
	if w.fails == nil {
		w.fails = map[string]*loginFail{}
	}
	mux := http.NewServeMux()
	var sub fs.FS
	if w.uiDir != "" {
		sub = os.DirFS(w.uiDir)
	} else {
		sub, _ = fs.Sub(uiFS, "ui")
	}
	static := http.FileServer(http.FS(sub))
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.Error(rw, "index.html yok", 500)
			return
		}
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		rw.Header().Set("Cache-Control", "no-cache")
		rw.Write(b)
	})
	uiFiles := http.StripPrefix("/ui/", static)
	mux.HandleFunc("GET /ui/", func(rw http.ResponseWriter, r *http.Request) {
		// Revalidate on every load: after an upgrade the browser must not
		// keep running the previous version's app.js / app.css.
		rw.Header().Set("Cache-Control", "no-cache")
		uiFiles.ServeHTTP(rw, r)
	})
	mux.HandleFunc("GET /favicon.ico", func(rw http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(sub, "icon.png")
		if err != nil {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", "image/png")
		rw.Write(b)
	})

	api := func(pattern string, h func(http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, w.requireAuth(h))
	}
	mux.HandleFunc("GET /api/status", w.handleStatus)
	mux.HandleFunc("POST /api/setup", w.csrf(w.handleSetup))
	mux.HandleFunc("POST /api/login", w.csrf(w.handleLogin))
	api("POST /api/logout", w.handleLogout)
	api("POST /api/password", w.handlePassword)

	api("GET /api/dashboard", w.handleDashboard)
	api("GET /api/defaults", w.handleDefaults)

	api("GET /api/servers", w.handleServers)
	api("POST /api/servers", w.handleServerSave)
	api("PUT /api/servers/{id}", w.handleServerSave)
	api("DELETE /api/servers/{id}", w.handleServerDelete)
	api("POST /api/servers/test", w.handleServerTest)
	api("GET /api/hostings", w.handleHostings)
	api("POST /api/hostings", w.handleHostingSave)
	api("PUT /api/hostings/{id}", w.handleHostingSave)
	api("DELETE /api/hostings/{id}", w.handleHostingDelete)
	api("POST /api/hostings/test", w.handleHostingTest)
	api("POST /api/hostings/wpconfig", w.handleHostingWP)
	api("POST /api/servers/{id}/install-key", w.handleInstallKey)
	api("POST /api/servers/{id}/reset-hostkey", w.handleResetHostKey)
	api("POST /api/servers/{id}/check", w.handleServerCheck)
	api("GET /api/appkey", w.handleAppKey)

	api("GET /api/jobs", w.handleJobs)
	api("GET /api/jobs/{id}", w.handleJobGet)
	api("POST /api/jobs", w.handleJobSave)
	api("PUT /api/jobs/{id}", w.handleJobSave)
	api("DELETE /api/jobs/{id}", w.handleJobDelete)
	api("POST /api/jobs/{id}/run", w.handleJobRun)
	api("POST /api/jobs/{id}/enabled", w.handleJobEnabled)

	api("GET /api/runs", w.handleRuns)
	api("GET /api/runs/{id}", w.handleRunGet)
	api("GET /api/runs/{id}/log", w.handleRunLog)
	api("GET /api/runs/{id}/log/download", w.handleRunLogDownload)
	api("POST /api/runs/{id}/cancel", w.handleRunCancel)

	api("GET /api/settings", w.handleSettingsGet)
	api("PUT /api/settings", w.handleSettingsPut)
	api("POST /api/notify/test", w.handleNotifyTest)
	api("POST /api/notify/telegram/chats", w.handleTelegramChats)

	api("GET /api/fs/dirs", w.handleDirs)
	api("POST /api/fs/mkdir", w.handleMkdir)
	api("POST /api/schedule/preview", w.handleSchedulePreview)

	return w.secure(mux)
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

func (w *Web) secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		h := rw.Header()
		host := r.Host
		if hh, _, err := net.SplitHostPort(r.Host); err == nil {
			host = hh
		}
		frame := "'self'"
		if host != "" && !strings.ContainsAny(host, " ;'\"") {
			if strings.Contains(host, ":") {
				host = "[" + host + "]"
			}
			frame += " https://" + host + ":* http://" + host + ":*"
		}
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors "+frame)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(rw, r)
	})
}

// csrf requires a custom header (not settable cross-site without CORS) and a
// matching Origin when one is sent.
func (w *Web) csrf(next http.HandlerFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get(csrfHeader) != csrfValue {
				jsonErr(rw, http.StatusForbidden, "geçersiz istek")
				return
			}
			if o := r.Header.Get("Origin"); o != "" {
				u, err := url.Parse(o)
				if err != nil || u.Host != r.Host {
					jsonErr(rw, http.StatusForbidden, "geçersiz kaynak")
					return
				}
			}
		}
		next(rw, r)
	}
}

func (w *Web) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return w.csrf(func(rw http.ResponseWriter, r *http.Request) {
		if !w.authed(r) {
			jsonErr(rw, http.StatusUnauthorized, "oturum gerekli")
			return
		}
		next(rw, r)
	})
}

func (w *Web) authed(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	key := sessKey(c.Value)
	w.smu.Lock()
	defer w.smu.Unlock()
	exp, ok := w.sessions[key]
	if !ok || time.Now().After(exp) {
		if ok {
			delete(w.sessions, key)
			w.saveSessionsLocked()
		}
		return false
	}
	w.sessions[key] = time.Now().Add(sessionTTL) // sliding expiry
	if time.Since(w.sessSaved) > 10*time.Minute {
		w.saveSessionsLocked()
	}
	return true
}

// Sessions are stored as SHA-256 hashes of the cookie token so they survive
// restarts (e.g. app upgrades) without keeping usable tokens on disk.
func sessKey(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func (w *Web) sessionsPath() string { return filepath.Join(w.dataDir, "sessions.json") }

func (w *Web) loadSessions() {
	b, err := os.ReadFile(w.sessionsPath())
	if err != nil {
		return
	}
	var m map[string]int64
	if json.Unmarshal(b, &m) != nil {
		return
	}
	now := time.Now()
	for k, v := range m {
		if t := time.Unix(v, 0); t.After(now) && len(k) == 64 {
			w.sessions[k] = t
		}
	}
}

func (w *Web) saveSessionsLocked() {
	if w.dataDir == "" {
		return
	}
	m := make(map[string]int64, len(w.sessions))
	now := time.Now()
	for k, t := range w.sessions {
		if t.After(now) {
			m[k] = t.Unix()
		}
	}
	b, _ := json.Marshal(m)
	_ = writeFileAtomic(w.sessionsPath(), b, 0o600, false)
	w.sessSaved = now
}

func (w *Web) startSession(rw http.ResponseWriter, r *http.Request) {
	tok := randomToken(32)
	w.smu.Lock()
	now := time.Now()
	for k, exp := range w.sessions {
		if now.After(exp) {
			delete(w.sessions, k)
		}
	}
	w.sessions[sessKey(tok)] = now.Add(sessionTTL)
	w.saveSessionsLocked()
	w.smu.Unlock()
	http.SetCookie(rw, &http.Cookie{
		Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func jsonOK(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(rw).Encode(v)
}

func jsonErr(rw http.ResponseWriter, code int, msg string) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(code)
	_ = json.NewEncoder(rw).Encode(map[string]string{"error": msg})
}

func (w *Web) fail(rw http.ResponseWriter, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		jsonErr(rw, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, errNotFound):
		jsonErr(rw, http.StatusNotFound, "Kayıt bulunamadı")
	case errors.Is(err, errAlreadyRunning):
		jsonErr(rw, http.StatusConflict, "Görev zaten çalışıyor")
	case errors.Is(err, errClosing):
		jsonErr(rw, http.StatusServiceUnavailable, "Uygulama kapanıyor")
	default:
		w.log.Printf("API hatası: %v", err)
		jsonErr(rw, http.StatusInternalServerError, err.Error())
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	if err := dec.Decode(v); err != nil {
		return verr("İstek okunamadı: %v", err)
	}
	return nil
}

func (w *Web) loc() *time.Location { return w.store.Settings().Location() }

// ---------------------------------------------------------------------------
// Auth handlers
// ---------------------------------------------------------------------------

func (w *Web) handleStatus(rw http.ResponseWriter, r *http.Request) {
	host, _ := os.Hostname()
	jsonOK(rw, map[string]any{
		"setupRequired": w.store.PasswordHash() == "",
		"authenticated": w.authed(r),
		"version":       w.version,
		"hostname":      host,
		"now":           time.Now().In(w.loc()),
	})
}

func validatePassword(p string) error {
	if len([]rune(p)) < 8 {
		return verr("Parola en az 8 karakter olmalı")
	}
	if len(p) > 72 {
		return verr("Parola en fazla 72 bayt olabilir")
	}
	return nil
}

func (w *Web) handleSetup(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	if w.store.PasswordHash() != "" {
		jsonErr(rw, http.StatusConflict, "Parola zaten belirlenmiş")
		return
	}
	if err := validatePassword(in.Password); err != nil {
		w.fail(rw, err)
		return
	}
	h, err := bcrypt.GenerateFromPassword([]byte(in.Password), 11)
	if err != nil {
		w.fail(rw, err)
		return
	}
	if err := w.store.SetPasswordHash(string(h)); err != nil {
		w.fail(rw, err)
		return
	}
	w.log.Printf("yönetici parolası belirlendi (%s)", clientIP(r))
	w.startSession(rw, r)
	jsonOK(rw, map[string]bool{"ok": true})
}

func (w *Web) handleLogin(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	ip := clientIP(r)
	now := time.Now()
	w.smu.Lock()
	f := w.fails[ip]
	if f != nil && now.Before(f.blockedUntil) {
		wait := time.Until(f.blockedUntil).Round(time.Second)
		w.smu.Unlock()
		jsonErr(rw, http.StatusTooManyRequests, fmt.Sprintf("Çok fazla hatalı deneme. %s sonra tekrar deneyin.", humanDuration(wait)))
		return
	}
	w.smu.Unlock()

	hash := w.store.PasswordHash()
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		w.smu.Lock()
		f = w.fails[ip]
		if f == nil || now.Sub(f.first) > 15*time.Minute {
			f = &loginFail{first: now}
			w.fails[ip] = f
		}
		f.count++
		if f.count >= 5 {
			f.blockedUntil = now.Add(10 * time.Minute)
			f.count = 0
			f.first = now
		}
		w.smu.Unlock()
		w.log.Printf("hatalı giriş denemesi (%s)", ip)
		time.Sleep(700 * time.Millisecond)
		jsonErr(rw, http.StatusUnauthorized, "Parola hatalı")
		return
	}
	w.smu.Lock()
	delete(w.fails, ip)
	w.smu.Unlock()
	w.startSession(rw, r)
	jsonOK(rw, map[string]bool{"ok": true})
}

func (w *Web) handleLogout(rw http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		w.smu.Lock()
		delete(w.sessions, sessKey(c.Value))
		w.saveSessionsLocked()
		w.smu.Unlock()
	}
	http.SetCookie(rw, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	jsonOK(rw, map[string]bool{"ok": true})
}

func (w *Web) handlePassword(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(w.store.PasswordHash()), []byte(in.Current)) != nil {
		jsonErr(rw, http.StatusBadRequest, "Mevcut parola hatalı")
		return
	}
	if err := validatePassword(in.Password); err != nil {
		w.fail(rw, err)
		return
	}
	h, err := bcrypt.GenerateFromPassword([]byte(in.Password), 11)
	if err != nil {
		w.fail(rw, err)
		return
	}
	if err := w.store.SetPasswordHash(string(h)); err != nil {
		w.fail(rw, err)
		return
	}
	// Invalidate all other sessions.
	cur, _ := r.Cookie(sessionCookie)
	w.smu.Lock()
	for k := range w.sessions {
		if cur == nil || k != sessKey(cur.Value) {
			delete(w.sessions, k)
		}
	}
	w.saveSessionsLocked()
	w.smu.Unlock()
	jsonOK(rw, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type serverDTO struct {
	Server
	HasPassword   bool         `json:"hasPassword"`
	HasPrivateKey bool         `json:"hasPrivateKey"`
	HasPassphrase bool         `json:"hasPassphrase"`
	HostKeyFP     string       `json:"hostKeyFingerprint,omitempty"`
	Health        ServerHealth `json:"health"`
	JobCount      int          `json:"jobCount"`
}

func (w *Web) serverDTO(s Server, jobs []Job, loc *time.Location) serverDTO {
	d := serverDTO{Server: s, HasPassword: s.Password != "", HasPrivateKey: s.PrivateKey != "", HasPassphrase: s.Passphrase != ""}
	d.Password, d.PrivateKey, d.Passphrase = "", "", ""
	if s.HostKey != "" {
		d.HostKeyFP = hostKeyFingerprint(s.HostKey)
	}
	d.HostKey = ""
	d.Health = w.health.Get(s.ID)
	if !d.Health.Checked.IsZero() {
		d.Health.Checked = d.Health.Checked.In(loc)
	}
	if !d.Health.Since.IsZero() {
		d.Health.Since = d.Health.Since.In(loc)
	}
	for _, j := range jobs {
		if j.ServerID == s.ID {
			d.JobCount++
		}
	}
	return d
}

type jobDTO struct {
	Job
	ScheduleText []string     `json:"scheduleText"`
	NextRun      *time.Time   `json:"nextRun,omitempty"`
	LastRun      *RunRecord   `json:"lastRun,omitempty"`
	RunningID    string       `json:"runningId,omitempty"`
	Running      *RunningInfo `json:"running,omitempty"`
	ServerName   string       `json:"serverName"`
}

func localizeRun(r RunRecord, loc *time.Location) RunRecord {
	r.Start = r.Start.In(loc)
	if r.End != nil {
		t := r.End.In(loc)
		r.End = &t
	}
	return r
}

func (w *Web) jobDTOs(full bool) []jobDTO {
	loc := w.loc()
	now := time.Now()
	last := w.hist.LastByJob()
	running := w.engine.RunningByJob()
	servers := map[string]string{}
	for _, s := range w.store.Servers() {
		servers[s.ID] = s.Name
	}
	hostings := map[string]string{}
	for _, h := range w.store.Hostings() {
		hostings[h.ID] = h.Name
	}
	var out []jobDTO
	for _, j := range w.store.Jobs() {
		d := jobDTO{Job: j, ServerName: servers[j.ServerID]}
		if j.Kind == "hosting" {
			d.ServerName = hostings[j.HostingID]
		}
		if ri, ok := running[j.ID]; ok {
			ri.Start = ri.Start.In(loc)
			d.RunningID = ri.ID
			d.Running = &ri
		}
		if !full {
			d.ScriptBody = ""
		}
		d.ScheduleText = []string{}
		for _, s := range j.Schedules {
			d.ScheduleText = append(d.ScheduleText, s.Describe())
		}
		if j.Enabled {
			if n := NextRuns(j.Schedules, loc, now, 1); len(n) > 0 {
				t := n[0].In(loc)
				d.NextRun = &t
			}
		}
		if lr, ok := last[j.ID]; ok {
			lr = localizeRun(lr, loc)
			lr.Files = nil
			d.LastRun = &lr
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	if out == nil {
		out = []jobDTO{}
	}
	return out
}

type volumeInfo struct {
	Path  string `json:"path"`
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

func (w *Web) volumes() []volumeInfo {
	var out []volumeInfo
	for _, r := range w.roots {
		free, err1 := freeBytes(r)
		total, err2 := totalBytes(r)
		if err1 == nil && err2 == nil {
			out = append(out, volumeInfo{Path: r, Free: free, Total: total})
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Dashboard & defaults
// ---------------------------------------------------------------------------

func (w *Web) handleDashboard(rw http.ResponseWriter, r *http.Request) {
	loc := w.loc()
	jobs := w.store.Jobs()
	var servers []serverDTO
	for _, s := range w.store.Servers() {
		servers = append(servers, w.serverDTO(s, jobs, loc))
	}
	if servers == nil {
		servers = []serverDTO{}
	}
	active := w.engine.Active()
	for i := range active {
		active[i].Run = localizeRun(active[i].Run, loc)
	}
	recent := w.hist.Recent(12)
	for i := range recent {
		recent[i] = localizeRun(recent[i], loc)
		recent[i].Files = nil
	}
	if recent == nil {
		recent = []RunRecord{}
	}
	ok, failn := w.hist.Stats(time.Now().Add(-24 * time.Hour))
	days, jobDays := w.hist.Daily(14, loc, time.Now())
	enabled := 0
	for _, j := range jobs {
		if j.Enabled {
			enabled++
		}
	}
	jsonOK(rw, map[string]any{
		"jobs":     w.jobDTOs(false),
		"servers":  servers,
		"active":   active,
		"recent":   recent,
		"days":     days,
		"jobDays":  jobDays,
		"stats":    map[string]int{"ok24": ok, "fail24": failn, "jobsEnabled": enabled, "jobsTotal": len(jobs), "running": len(active)},
		"volumes":  w.volumes(),
		"timezone": timezoneName(w.store.Settings()),
		"now":      time.Now().In(loc),
		"version":  w.version,
	})
}

func timezoneName(s Settings) string {
	if s.Timezone != "" {
		return s.Timezone
	}
	if tz := os.Getenv("TZ"); tz != "" {
		return tz + " (sistem)"
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(target, "zoneinfo/"); i >= 0 {
			return target[i+len("zoneinfo/"):] + " (sistem)"
		}
	}
	name, off := time.Now().Zone()
	return fmt.Sprintf("Sistem (%s, UTC%+d)", name, off/3600)
}

func (w *Web) defaultDestBase() string {
	for _, r := range w.roots {
		p := filepath.Join(r, "RemoteRunner")
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	if len(w.roots) > 0 {
		return filepath.Join(w.roots[0], "RemoteRunner")
	}
	return ""
}

func (w *Web) handleDefaults(rw http.ResponseWriter, r *http.Request) {
	jsonOK(rw, map[string]any{"destBase": w.defaultDestBase(), "roots": w.roots})
}

// ---------------------------------------------------------------------------
// Servers
// ---------------------------------------------------------------------------

func (w *Web) handleServers(rw http.ResponseWriter, r *http.Request) {
	loc := w.loc()
	jobs := w.store.Jobs()
	out := []serverDTO{}
	for _, s := range w.store.Servers() {
		out = append(out, w.serverDTO(s, jobs, loc))
	}
	sort.SliceStable(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	jsonOK(rw, out)
}

func (w *Web) handleServerSave(rw http.ResponseWriter, r *http.Request) {
	var in Server
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	in.ID = r.PathValue("id")
	in.HostKey = ""
	saved, err := w.store.UpsertServer(in)
	if err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, w.serverDTO(saved, w.store.Jobs(), w.loc()))
}

func (w *Web) handleServerDelete(rw http.ResponseWriter, r *http.Request) {
	if err := w.store.DeleteServer(r.PathValue("id")); err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, map[string]bool{"ok": true})
}

// mergeServerSecrets fills empty secret fields from the stored server.
func (w *Web) mergeServerSecrets(in Server) Server {
	if in.ID == "" {
		return in
	}
	if old, ok := w.store.Server(in.ID); ok {
		if in.Password == "" {
			in.Password = old.Password
		}
		if in.PrivateKey == "" {
			in.PrivateKey = old.PrivateKey
		}
		if in.Passphrase == "" {
			in.Passphrase = old.Passphrase
		}
		if old.Host == in.Host && old.Port == in.Port {
			in.HostKey = old.HostKey
		}
	}
	return in
}

func (w *Web) handleServerTest(rw http.ResponseWriter, r *http.Request) {
	var in Server
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	in.HostKey = ""
	in = w.mergeServerSecrets(in)
	if in.Port == 0 {
		in.Port = 22
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res := map[string]any{"ok": false}
	client, hk, err := dialSSH(ctx, DialOptions{Server: in, AppKey: w.appKey})
	if hk != nil && hk.Fingerprint != "" {
		res["fingerprint"] = hk.Fingerprint
		res["newHostKey"] = hk.New
	}
	if err != nil {
		res["error"] = friendlyError(err)
		var mm *HostKeyMismatchError
		res["hostKeyMismatch"] = errors.As(err, &mm)
		jsonOK(rw, res)
		return
	}
	defer client.Close()
	if hk != nil && hk.New && in.ID != "" {
		if _, ok := w.store.Server(in.ID); ok {
			_ = w.store.SetHostKey(in.ID, hk.Line)
			res["hostKeySaved"] = true
		}
	}
	res["serverVersion"] = string(client.ServerVersion())
	out, _, _, rerr := runShort(ctx, client, "sh -c "+shQuote("hostname; uname -srm; id -un; command -v perl >/dev/null && echo perl; command -v zip >/dev/null && echo zip; true"), nil, 20*time.Second)
	if rerr == nil {
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if len(lines) >= 3 {
			res["hostname"], res["system"], res["remoteUser"] = lines[0], lines[1], lines[2]
		}
	}
	// SFTP availability
	sftpOK, sftpErr := checkSFTP(client)
	res["sftp"] = sftpOK
	if sftpErr != "" {
		res["sftpError"] = sftpErr
	}
	res["ok"] = true
	jsonOK(rw, res)
}

func (w *Web) handleInstallKey(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	srv, ok := w.store.Server(r.PathValue("id"))
	if !ok {
		w.fail(rw, errNotFound)
		return
	}
	if in.Password == "" {
		jsonErr(rw, http.StatusBadRequest, "Sunucu parolasını girin")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	client, hk, err := dialSSH(ctx, DialOptions{Server: srv, AppKey: w.appKey, Password: in.Password})
	if err != nil {
		jsonErr(rw, http.StatusBadRequest, "Bağlanılamadı: "+friendlyError(err))
		return
	}
	defer client.Close()
	if hk != nil && hk.New {
		_ = w.store.SetHostKey(srv.ID, hk.Line)
	}
	key := w.appKey.PublicLine
	script := `umask 077
mkdir -p "$HOME/.ssh" || exit 1
touch "$HOME/.ssh/authorized_keys" || exit 1
k=` + shQuote(key) + `
grep -qxF "$k" "$HOME/.ssh/authorized_keys" || printf '%s\n' "$k" >> "$HOME/.ssh/authorized_keys" || exit 1
chmod 700 "$HOME/.ssh" && chmod 600 "$HOME/.ssh/authorized_keys"`
	_, stderr, code, err := runShort(ctx, client, "sh -c "+shQuote(script), nil, 30*time.Second)
	if err != nil || code != 0 {
		jsonErr(rw, http.StatusBadRequest, fmt.Sprintf("Anahtar eklenemedi: %v %s", err, strings.TrimSpace(stderr)))
		return
	}
	// Verify key login works.
	srv.AuthType = "appkey"
	srv.Password = ""
	if c2, _, err := dialSSH(ctx, DialOptions{Server: w.serverWithStoredHostKey(srv), AppKey: w.appKey}); err == nil {
		c2.Close()
		jsonOK(rw, map[string]any{"ok": true, "verified": true})
		return
	} else {
		jsonOK(rw, map[string]any{"ok": true, "verified": false, "warning": "Anahtar eklendi ancak anahtarla giriş doğrulanamadı: " + friendlyError(err)})
	}
}

func (w *Web) serverWithStoredHostKey(s Server) Server {
	if cur, ok := w.store.Server(s.ID); ok {
		s.HostKey = cur.HostKey
	}
	return s
}

func (w *Web) handleResetHostKey(rw http.ResponseWriter, r *http.Request) {
	if err := w.store.SetHostKey(r.PathValue("id"), ""); err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, map[string]bool{"ok": true})
}

func (w *Web) handleServerCheck(rw http.ResponseWriter, r *http.Request) {
	srv, ok := w.store.Server(r.PathValue("id"))
	if !ok {
		w.fail(rw, errNotFound)
		return
	}
	h := w.health.Check(r.Context(), srv)
	loc := w.loc()
	h.Checked = h.Checked.In(loc)
	jsonOK(rw, h)
}

func (w *Web) handleAppKey(rw http.ResponseWriter, r *http.Request) {
	key := w.appKey.PublicLine
	cmd := "mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo " + shQuote(key) + " >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys"
	jsonOK(rw, map[string]string{"publicKey": key, "fingerprint": w.appKey.Fingerprint, "installCommand": cmd})
}

// ---------------------------------------------------------------------------
// Jobs
// ---------------------------------------------------------------------------

func (w *Web) handleJobs(rw http.ResponseWriter, r *http.Request) {
	jsonOK(rw, w.jobDTOs(false))
}

func (w *Web) handleJobGet(rw http.ResponseWriter, r *http.Request) {
	j, ok := w.store.Job(r.PathValue("id"))
	if !ok {
		w.fail(rw, errNotFound)
		return
	}
	jsonOK(rw, j)
}

func (w *Web) handleJobSave(rw http.ResponseWriter, r *http.Request) {
	var in Job
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	in.ID = r.PathValue("id")
	saved, err := w.store.UpsertJob(in, w.roots)
	if err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, saved)
}

func (w *Web) handleJobDelete(rw http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, busy := w.engine.RunningJobs()[id]; busy {
		jsonErr(rw, http.StatusConflict, "Görev çalışıyor; önce durdurun")
		return
	}
	if err := w.store.DeleteJob(id); err != nil {
		w.fail(rw, err)
		return
	}
	removeIndex(w.dataDir, id)
	jsonOK(rw, map[string]bool{"ok": true})
}

func (w *Web) handleJobRun(rw http.ResponseWriter, r *http.Request) {
	id, err := w.engine.Trigger(r.PathValue("id"), "manual")
	if err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, map[string]string{"runId": id})
}

func (w *Web) handleJobEnabled(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	if err := w.store.SetJobEnabled(r.PathValue("id"), in.Enabled); err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// Runs
// ---------------------------------------------------------------------------

func (w *Web) handleRuns(rw http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	f := HistoryFilter{JobID: q.Get("job"), Status: q.Get("status"), Limit: limit, Offset: offset}
	loc := w.loc()
	items, total := w.hist.List(f)
	for i := range items {
		items[i] = localizeRun(items[i], loc)
		items[i].Files = nil
	}
	var active []ActiveInfo
	if offset == 0 && (f.Status == "" || f.Status == "running" || f.Status == "queued") {
		for _, a := range w.engine.Active() {
			if f.JobID != "" && a.Run.JobID != f.JobID {
				continue
			}
			a.Run = localizeRun(a.Run, loc)
			active = append(active, a)
		}
	}
	if items == nil {
		items = []RunRecord{}
	}
	if active == nil {
		active = []ActiveInfo{}
	}
	jsonOK(rw, map[string]any{"items": items, "total": total, "active": active})
}

func (w *Web) handleRunGet(rw http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	loc := w.loc()
	if rec, p, ok := w.engine.ActiveRun(id); ok {
		jsonOK(rw, map[string]any{"run": localizeRun(rec, loc), "progress": p, "active": true})
		return
	}
	rec, ok := w.hist.Get(id)
	if !ok {
		w.fail(rw, errNotFound)
		return
	}
	jsonOK(rw, map[string]any{"run": localizeRun(rec, loc), "active": false})
}

func (w *Web) handleRunLog(rw http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, _, active := w.engine.ActiveRun(id)
	if !active {
		if _, ok := w.hist.Get(id); !ok {
			w.fail(rw, errNotFound)
			return
		}
	}
	offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	f, err := os.Open(w.hist.LogPath(id))
	if err != nil {
		jsonOK(rw, map[string]any{"text": "", "offset": 0, "done": !active})
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	size := st.Size()
	const maxChunk = 1 << 20
	truncated := false
	if offset < 0 || offset > size {
		offset = 0
	}
	if offset == 0 && size > maxChunk {
		offset = size - maxChunk
		truncated = true
	}
	n := size - offset
	if n > maxChunk {
		n = maxChunk
	}
	buf := make([]byte, n)
	if _, err := f.ReadAt(buf, offset); err != nil && err != io.EOF {
		w.fail(rw, err)
		return
	}
	text := string(buf)
	if truncated {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}
	jsonOK(rw, map[string]any{"text": strings.ToValidUTF8(text, "�"), "offset": offset + n, "done": !active, "truncated": truncated})
}

func (w *Web) handleRunLogDownload(rw http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, _, active := w.engine.ActiveRun(id)
	rec, ok := w.hist.Get(id)
	if !ok && !active {
		w.fail(rw, errNotFound)
		return
	}
	f, err := os.Open(w.hist.LogPath(id))
	if err != nil {
		w.fail(rw, errNotFound)
		return
	}
	defer f.Close()
	name := safeID(id)
	if ok {
		name = safeFileName(rec.JobName) + "_" + name
	}
	rw.Header().Set("Content-Type", "text/plain; charset=utf-8")
	rw.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".log"))
	_, _ = io.Copy(rw, f)
}

func safeFileName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "gorev"
	}
	return b.String()
}

func (w *Web) handleRunCancel(rw http.ResponseWriter, r *http.Request) {
	if err := w.engine.Cancel(r.PathValue("id")); err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// Settings & notifications
// ---------------------------------------------------------------------------

type settingsDTO struct {
	Settings
	HasEmailPassword bool   `json:"hasEmailPassword"`
	HasBotToken      bool   `json:"hasBotToken"`
	TimezoneName     string `json:"timezoneName"`
	DataDir          string `json:"dataDir"`
	AppKeyFP         string `json:"appKeyFingerprint"`
	Version          string `json:"version"`
	// LastDelivery is the last notification attempt per channel (email, telegram).
	LastDelivery map[string]DeliveryStatus `json:"lastDelivery"`
}

func (w *Web) handleSettingsGet(rw http.ResponseWriter, r *http.Request) {
	s := w.store.Settings()
	d := settingsDTO{Settings: s, HasEmailPassword: s.Email.Password != "", HasBotToken: s.Telegram.BotToken != "",
		TimezoneName: timezoneName(s), DataDir: w.dataDir, AppKeyFP: w.appKey.Fingerprint, Version: w.version}
	d.Email.Password = ""
	d.Telegram.BotToken = ""
	d.LastDelivery = w.notify.LastDelivery()
	for k, v := range d.LastDelivery {
		v.At = v.At.In(s.Location())
		d.LastDelivery[k] = v
	}
	jsonOK(rw, d)
}

func (w *Web) handleSettingsPut(rw http.ResponseWriter, r *http.Request) {
	var in Settings
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	if err := w.store.UpdateSettings(in); err != nil {
		w.fail(rw, err)
		return
	}
	w.health.Kick()
	w.handleSettingsGet(rw, r)
}

func (w *Web) handleNotifyTest(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Channel  string   `json:"channel"`
		Settings Settings `json:"settings"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	if err := w.notify.SendTest(in.Channel, in.Settings); err != nil {
		jsonErr(rw, http.StatusBadRequest, err.Error())
		return
	}
	jsonOK(rw, map[string]bool{"ok": true})
}

// handleTelegramChats lists the chats that wrote to the bot, to pick the
// chat ID from (token from the form, or the stored one when empty).
func (w *Web) handleTelegramChats(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		BotToken string `json:"botToken"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	bot, err := w.notify.FindTelegramChats(in.BotToken)
	if err != nil {
		jsonErr(rw, http.StatusBadRequest, err.Error())
		return
	}
	jsonOK(rw, bot)
}

// ---------------------------------------------------------------------------
// Folder picker & schedule preview
// ---------------------------------------------------------------------------

type dirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func hiddenName(n string) bool {
	return strings.HasPrefix(n, ".") || strings.HasPrefix(n, "@") || strings.HasPrefix(n, "#") || n == "lost+found"
}

func (w *Web) handleDirs(rw http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	if p == "" || p == "/" {
		var dirs []dirEntry
		for _, root := range w.roots {
			if st, err := os.Stat(root); err == nil && st.IsDir() {
				dirs = append(dirs, dirEntry{Name: root, Path: root})
			}
		}
		if dirs == nil {
			dirs = []dirEntry{}
		}
		jsonOK(rw, map[string]any{"path": "", "parent": "", "dirs": dirs})
		return
	}
	p = filepath.Clean(p)
	root, rel, ok := splitRoot(p, w.roots)
	if !ok {
		jsonErr(rw, http.StatusBadRequest, "Bu klasöre erişim yok")
		return
	}
	for _, part := range strings.Split(rel, "/") {
		if part != "" && hiddenName(part) {
			jsonErr(rw, http.StatusBadRequest, "Bu klasöre erişim yok")
			return
		}
	}
	entries, err := os.ReadDir(p)
	missing := ""
	if errors.Is(err, os.ErrNotExist) {
		// A suggested destination that doesn't exist yet (it is created at
		// the first run): open the nearest existing folder above it instead.
		q := p
		for q != root {
			q = filepath.Dir(q)
			if st, serr := os.Stat(q); serr == nil && st.IsDir() {
				break
			}
		}
		missing, p = p, q
		entries, err = os.ReadDir(p)
	}
	if err != nil {
		jsonErr(rw, http.StatusBadRequest, "Klasör okunamadı: "+err.Error())
		return
	}
	dirs := []dirEntry{}
	for _, e := range entries {
		if hiddenName(e.Name()) {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			continue
		}
		if isDir {
			dirs = append(dirs, dirEntry{Name: e.Name(), Path: filepath.Join(p, e.Name())})
		}
		if len(dirs) >= 2000 {
			break
		}
	}
	sort.Slice(dirs, func(a, b int) bool { return strings.ToLower(dirs[a].Name) < strings.ToLower(dirs[b].Name) })
	parent := ""
	if p != root {
		parent = filepath.Dir(p)
	}
	out := map[string]any{"path": p, "parent": parent, "root": root, "dirs": dirs}
	if missing != "" {
		out["missing"] = missing
	}
	jsonOK(rw, out)
}

func (w *Web) handleMkdir(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
		Path   string `json:"path"` // whole path to create (the picker's "Oluştur ve seç")
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	if in.Path != "" {
		target := filepath.Clean(strings.TrimSpace(in.Path))
		if err := validateDestDir(target, w.roots); err != nil {
			w.fail(rw, err)
			return
		}
		_, rel, _ := splitRoot(target, w.roots)
		for _, part := range strings.Split(rel, "/") {
			if hiddenName(part) || strings.ContainsAny(part, "\\\x00") || len(part) > 200 {
				jsonErr(rw, http.StatusBadRequest, "Klasör adı geçersiz: "+part)
				return
			}
		}
		if err := mkdirAllOwned(target, ownerFor(target, w.roots)); err != nil {
			jsonErr(rw, http.StatusBadRequest, "Klasör oluşturulamadı: "+err.Error())
			return
		}
		jsonOK(rw, map[string]string{"path": target})
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || strings.ContainsAny(name, "/\\\x00") || name == "." || name == ".." || hiddenName(name) || len(name) > 200 {
		jsonErr(rw, http.StatusBadRequest, "Klasör adı geçersiz")
		return
	}
	parent := filepath.Clean(in.Parent)
	if err := validateDestDir(parent, w.roots); err != nil {
		w.fail(rw, err)
		return
	}
	target := filepath.Join(parent, name)
	owner := ownerFor(target, w.roots)
	if err := mkdirAllOwned(target, owner); err != nil {
		jsonErr(rw, http.StatusBadRequest, "Klasör oluşturulamadı: "+err.Error())
		return
	}
	jsonOK(rw, map[string]string{"path": target})
}

func (w *Web) handleSchedulePreview(rw http.ResponseWriter, r *http.Request) {
	var in struct {
		Schedules []Schedule `json:"schedules"`
	}
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	loc := w.loc()
	type item struct {
		Text  string `json:"text,omitempty"`
		Spec  string `json:"spec,omitempty"`
		Error string `json:"error,omitempty"`
	}
	items := []item{}
	var valid []Schedule
	for _, s := range in.Schedules {
		sc := s
		spec, err := sc.Normalize(loc)
		if err != nil {
			items = append(items, item{Error: err.Error()})
			continue
		}
		items = append(items, item{Text: sc.Describe(), Spec: spec})
		valid = append(valid, sc)
	}
	next := NextRuns(valid, loc, time.Now(), 5)
	for i := range next {
		next[i] = next[i].In(loc)
	}
	if next == nil {
		next = []time.Time{}
	}
	jsonOK(rw, map[string]any{"items": items, "next": next, "timezone": timezoneName(w.store.Settings())})
}
