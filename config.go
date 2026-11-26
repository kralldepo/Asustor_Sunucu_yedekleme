package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Data model
// ---------------------------------------------------------------------------

type Config struct {
	Version  int        `json:"version"`
	Auth     AuthConfig `json:"auth"`
	Settings Settings   `json:"settings"`
	Servers  []Server   `json:"servers"`
	Hostings []Hosting  `json:"hostings"`
	Jobs     []Job      `json:"jobs"`
}

type AuthConfig struct {
	PasswordHash string `json:"passwordHash,omitempty"`
}

type Settings struct {
	Timezone          string           `json:"timezone"`
	MaxConcurrent     int              `json:"maxConcurrent"`
	MinFreeGB         float64          `json:"minFreeGB"`
	HistoryDays       int              `json:"historyDays"`
	HealthIntervalMin int              `json:"healthIntervalMin"`
	NotifyHealth      bool             `json:"notifyHealth"`
	Email             EmailSettings    `json:"email"`
	Telegram          TelegramSettings `json:"telegram"`
}

type EmailSettings struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"` // starttls | tls | none
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"`
}

type TelegramSettings struct {
	Enabled  bool   `json:"enabled"`
	BotToken string `json:"botToken,omitempty"`
	ChatID   string `json:"chatId"`
}

type Server struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	AuthType   string `json:"authType"` // appkey | password | key
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
	HostKey    string `json:"hostKey,omitempty"`
	Notes      string `json:"notes,omitempty"`
}

type Job struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	ServerID string `json:"serverId"`

	// Kind "hosting" backs up a Hosting (files + databases, zipped on the
	// NAS); "" is a script job on an SSH server.
	Kind           string   `json:"kind,omitempty"`
	HostingID      string   `json:"hostingId,omitempty"`
	HostingFiles   bool     `json:"hostingFiles,omitempty"`
	HostingPaths   []string `json:"hostingPaths,omitempty"`   // folders under the hosting root ("/" = all)
	HostingExclude []string `json:"hostingExclude,omitempty"` // name / path patterns to leave out
	HostingDBs     []string `json:"hostingDbs,omitempty"`     // database names, "*" = all
	ZipLevel       string   `json:"zipLevel,omitempty"`       // fast | normal | store
	HostingNoReuse bool     `json:"hostingNoReuse,omitempty"` // always download every file (no copying from the previous zip)

	ScriptMode  string `json:"scriptMode"`  // command | inline | none
	Command     string `json:"command"`     // scriptMode=command
	ScriptBody  string `json:"scriptBody"`  // scriptMode=inline
	Interpreter string `json:"interpreter"` // scriptMode=inline: bash | sh | perl | python3 | direct
	Args        string `json:"args"`        // scriptMode=inline
	WorkDir     string `json:"workDir"`
	RemoteTmp   string `json:"remoteTmp"` // base for the private temp dir on the server ("" = $TMPDIR or /tmp)
	TimeoutMin  int    `json:"timeoutMin"`

	Schedules []Schedule `json:"schedules"`

	CollectOutputDir bool     `json:"collectOutputDir"`
	Patterns         []string `json:"patterns"`
	FileFilter       string   `json:"fileFilter"` // all | run | hours
	FilterHours      int      `json:"filterHours"`
	SkipDownloaded   bool     `json:"skipDownloaded"`
	UseMarkers       bool     `json:"useMarkers"`
	DeleteRemote     bool     `json:"deleteRemote"`
	DownloadOnFail   bool     `json:"downloadOnFail"`

	DestDir     string `json:"destDir"`
	DatedFolder bool   `json:"datedFolder"`
	KeepRuns    int    `json:"keepRuns"`

	NotifyOnFail    bool `json:"notifyOnFail"`
	NotifyOnSuccess bool `json:"notifyOnSuccess"`
	Retries         int  `json:"retries"`
}

func (j Job) clone() Job {
	c := j
	c.Schedules = append([]Schedule(nil), j.Schedules...)
	for i := range c.Schedules {
		c.Schedules[i].Days = append([]int(nil), j.Schedules[i].Days...)
	}
	c.Patterns = append([]string(nil), j.Patterns...)
	c.HostingPaths = append([]string(nil), j.HostingPaths...)
	c.HostingExclude = append([]string(nil), j.HostingExclude...)
	c.HostingDBs = append([]string(nil), j.HostingDBs...)
	return c
}

func defaultSettings() Settings {
	return Settings{
		MaxConcurrent:     2,
		MinFreeGB:         2,
		HistoryDays:       90,
		HealthIntervalMin: 15,
		NotifyHealth:      true,
		Email:             EmailSettings{Port: 587, Security: "starttls"},
	}
}

func (s *Settings) applyDefaults() {
	if s.MaxConcurrent <= 0 {
		s.MaxConcurrent = 2
	}
	if s.MaxConcurrent > 8 {
		s.MaxConcurrent = 8
	}
	if s.MinFreeGB < 0 {
		s.MinFreeGB = 0
	}
	if s.HistoryDays <= 0 {
		s.HistoryDays = 90
	}
	if s.HealthIntervalMin < 0 {
		s.HealthIntervalMin = 0
	}
	if s.Email.Security == "" {
		s.Email.Security = "starttls"
	}
	if s.Email.Port == 0 {
		s.Email.Port = 587
	}
}

// Location returns the configured time zone (falls back to system local).
func (s Settings) Location() *time.Location {
	if s.Timezone != "" {
		if loc, err := time.LoadLocation(s.Timezone); err == nil {
			return loc
		}
	}
	return time.Local
}

// ---------------------------------------------------------------------------
// Store: config.json persistence (atomic writes, deep copies, validation)
// ---------------------------------------------------------------------------

type Store struct {
	mu       sync.RWMutex
	path     string
	cfg      Config
	onChange []func()
}

var (
	errNotFound = errors.New("kayıt bulunamadı")
)

type ValidationError struct{ Msg string }

func (v *ValidationError) Error() string { return v.Msg }

func verr(format string, a ...any) error { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.cfg = Config{Version: 1, Settings: defaultSettings()}
		return s, s.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.cfg); err != nil {
		return nil, fmt.Errorf("%s okunamadı: %w", path, err)
	}
	s.cfg.Settings.applyDefaults()
	if s.cfg.Version == 0 {
		s.cfg.Version = 1
	}
	return s, nil
}

func (s *Store) OnChange(fn func()) {
	s.mu.Lock()
	s.onChange = append(s.onChange, fn)
	s.mu.Unlock()
}

func (s *Store) notifyChange() {
	s.mu.RLock()
	fns := append([]func(){}, s.onChange...)
	s.mu.RUnlock()
	for _, fn := range fns {
		fn()
	}
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, b, 0o600, true)
}

// writeFileAtomic writes data to a temp file and renames it into place.
func writeFileAtomic(path string, data []byte, perm os.FileMode, keepBackup bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if keepBackup {
		if _, err := os.Stat(path); err == nil {
			_ = copyFile(path, path+".bak", perm)
		}
	}
	return os.Rename(tmpName, path)
}

func copyFile(src, dst string, perm os.FileMode) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, perm)
}

// ----- getters (always return copies) -----

func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Settings
}

func (s *Store) PasswordHash() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Auth.PasswordHash
}

func (s *Store) SetPasswordHash(h string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Auth.PasswordHash = h
	return s.saveLocked()
}

func (s *Store) Servers() []Server {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Server(nil), s.cfg.Servers...)
}

func (s *Store) Server(id string) (Server, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sv := range s.cfg.Servers {
		if sv.ID == id {
			return sv, true
		}
	}
	return Server{}, false
}

func (s *Store) Jobs() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Job, len(s.cfg.Jobs))
	for i, j := range s.cfg.Jobs {
		out[i] = j.clone()
	}
	return out
}

func (s *Store) Job(id string) (Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, j := range s.cfg.Jobs {
		if j.ID == id {
			return j.clone(), true
		}
	}
	return Job{}, false
}

// ----- servers -----

var hostRe = regexp.MustCompile(`^[A-Za-z0-9._:\-\[\]%]+$`)
var userRe = regexp.MustCompile(`^[A-Za-z0-9._@\-\\]+$`)

func (s *Store) UpsertServer(in Server) (Server, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Port == 0 {
		in.Port = 22
	}
	if in.Name == "" {
		return in, verr("Sunucu adı boş olamaz")
	}
	if in.Host == "" || !hostRe.MatchString(in.Host) {
		return in, verr("Geçerli bir sunucu adresi (IP veya alan adı) girin")
	}
	if in.Port < 1 || in.Port > 65535 {
		return in, verr("Port 1-65535 arasında olmalı")
	}
	if in.User == "" || !userRe.MatchString(in.User) {
		return in, verr("Geçerli bir kullanıcı adı girin")
	}
	switch in.AuthType {
	case "appkey", "password", "key":
	default:
		return in, verr("Kimlik doğrulama türü geçersiz")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	if in.ID != "" {
		for i, sv := range s.cfg.Servers {
			if sv.ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return in, errNotFound
		}
	}
	for _, sv := range s.cfg.Servers {
		if sv.ID != in.ID && strings.EqualFold(sv.Name, in.Name) {
			return in, verr("Bu isimde bir sunucu zaten var")
		}
	}
	if idx >= 0 {
		old := s.cfg.Servers[idx]
		// Keep stored secrets when the form leaves them empty.
		if in.Password == "" {
			in.Password = old.Password
		}
		if in.PrivateKey == "" {
			in.PrivateKey = old.PrivateKey
		}
		if in.Passphrase == "" {
			in.Passphrase = old.Passphrase
		}
		// Host key is managed by the app (TOFU); reset it when the address changes.
		if old.Host == in.Host && old.Port == in.Port {
			in.HostKey = old.HostKey
		} else {
			in.HostKey = ""
		}
	} else {
		in.ID = newID()
		in.HostKey = ""
	}
	// Drop secrets that the chosen auth type doesn't use.
	switch in.AuthType {
	case "appkey":
		in.Password, in.PrivateKey, in.Passphrase = "", "", ""
	case "password":
		in.PrivateKey, in.Passphrase = "", ""
		if in.Password == "" {
			return in, verr("Parola boş olamaz")
		}
	case "key":
		in.Password = ""
		if strings.TrimSpace(in.PrivateKey) == "" {
			return in, verr("Özel anahtar boş olamaz")
		}
		if _, err := parsePrivateKey(in.PrivateKey, in.Passphrase); err != nil {
			return in, verr("Özel anahtar okunamadı: %v", err)
		}
	}
	if idx >= 0 {
		s.cfg.Servers[idx] = in
	} else {
		s.cfg.Servers = append(s.cfg.Servers, in)
	}
	if err := s.saveLocked(); err != nil {
		return in, err
	}
	go s.notifyChange()
	return in, nil
}

func (s *Store) DeleteServer(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.cfg.Jobs {
		if j.ServerID == id {
			return verr("Bu sunucuyu kullanan görevler var (%s). Önce görevleri silin veya başka sunucuya taşıyın.", j.Name)
		}
	}
	for i, sv := range s.cfg.Servers {
		if sv.ID == id {
			s.cfg.Servers = append(s.cfg.Servers[:i], s.cfg.Servers[i+1:]...)
			if err := s.saveLocked(); err != nil {
				return err
			}
			go s.notifyChange()
			return nil
		}
	}
	return errNotFound
}

func (s *Store) SetHostKey(id, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, sv := range s.cfg.Servers {
		if sv.ID == id {
			s.cfg.Servers[i].HostKey = key
			return s.saveLocked()
		}
	}
	return errNotFound
}

// ----- jobs -----

var interpreters = map[string]string{
	"bash":    "bash",
	"sh":      "sh",
	"perl":    "perl",
	"python3": "python3",
	"direct":  "",
}

func (s *Store) UpsertJob(in Job, roots []string) (Job, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Command = strings.TrimSpace(in.Command)
	in.WorkDir = strings.TrimSpace(in.WorkDir)
	in.RemoteTmp = strings.TrimRight(strings.TrimSpace(in.RemoteTmp), "/")
	in.DestDir = filepath.Clean(strings.TrimSpace(in.DestDir))
	in.ScriptBody = strings.ReplaceAll(in.ScriptBody, "\r\n", "\n")
	in.Args = strings.TrimSpace(in.Args)
	var pats []string
	for _, p := range in.Patterns {
		p = strings.TrimSpace(p)
		if p != "" {
			pats = append(pats, p)
		}
	}
	in.Patterns = pats

	if in.Name == "" {
		return in, verr("Görev adı boş olamaz")
	}
	if len([]rune(in.Name)) > 80 {
		return in, verr("Görev adı en fazla 80 karakter olabilir")
	}
	if in.Kind == "hosting" {
		if err := s.normalizeHostingJob(&in); err != nil {
			return in, err
		}
	} else if err := s.normalizeScriptJob(&in); err != nil {
		return in, err
	}
	if in.TimeoutMin < 0 || in.TimeoutMin > 7*24*60 {
		return in, verr("Zaman aşımı 0-10080 dakika arasında olmalı")
	}
	if in.Retries < 0 || in.Retries > 5 {
		return in, verr("Tekrar deneme sayısı 0-5 arasında olmalı")
	}
	if in.Kind == "hosting" || in.CollectOutputDir || len(in.Patterns) > 0 || in.UseMarkers {
		if err := validateDestDir(in.DestDir, roots); err != nil {
			return in, err
		}
	} else if in.DestDir == "." {
		in.DestDir = ""
	}
	if in.KeepRuns < 0 || in.KeepRuns > 10000 {
		return in, verr("Saklanacak klasör sayısı 0-10000 arasında olmalı")
	}
	loc := s.Settings().Location()
	for i := range in.Schedules {
		if _, err := in.Schedules[i].Normalize(loc); err != nil {
			return in, verr("Zamanlama %d: %v", i+1, err)
		}
	}
	return s.saveJob(in)
}

func (s *Store) normalizeScriptJob(in *Job) error {
	in.Kind = ""
	in.HostingID, in.HostingFiles, in.HostingPaths, in.HostingExclude, in.HostingDBs, in.ZipLevel = "", false, nil, nil, nil, ""
	if _, ok := s.Server(in.ServerID); !ok {
		return verr("Bir sunucu seçin")
	}
	switch in.ScriptMode {
	case "command":
		if in.Command == "" {
			return verr("Çalıştırılacak komutu girin (örn. /root/yedek.sh)")
		}
	case "inline":
		if strings.TrimSpace(in.ScriptBody) == "" {
			return verr("Script içeriği boş olamaz")
		}
		if len(in.ScriptBody) > 1<<20 {
			return verr("Script en fazla 1 MB olabilir")
		}
		if _, ok := interpreters[in.Interpreter]; !ok {
			in.Interpreter = "bash"
		}
	case "none":
		in.CollectOutputDir = false
		in.UseMarkers = false
	default:
		return verr("Script türü geçersiz")
	}
	if in.ScriptMode != "inline" {
		in.ScriptBody = ""
		in.Args = ""
	}
	if in.ScriptMode != "command" {
		in.Command = ""
	}
	if in.RemoteTmp != "" && (!strings.HasPrefix(in.RemoteTmp, "/") || strings.ContainsAny(in.RemoteTmp, "\n\r\x00")) {
		return verr("Sunucu geçici klasörü tam yol olmalı (örn. /var/tmp)")
	}
	if strings.ContainsAny(in.WorkDir, "\n\r\x00") {
		return verr("Çalışma dizini geçersiz")
	}
	for _, p := range in.Patterns {
		if strings.ContainsAny(p, "\n\r\x00") {
			return verr("Dosya deseni geçersiz: %q", p)
		}
	}
	switch in.FileFilter {
	case "all", "run":
	case "hours":
		if in.FilterHours < 1 || in.FilterHours > 24*365 {
			return verr("Saat filtresi 1 ile 8760 arasında olmalı")
		}
	case "":
		in.FileFilter = "all"
	default:
		return verr("Dosya filtresi geçersiz")
	}
	if in.ScriptMode == "none" && in.FileFilter == "run" {
		in.FileFilter = "all"
	}
	if !in.CollectOutputDir && len(in.Patterns) == 0 && !in.UseMarkers && in.ScriptMode == "none" {
		return verr("Görev hiçbir şey yapmıyor: bir script veya indirilecek dosya deseni tanımlayın")
	}
	return nil
}

// normalizeHostingJob validates a hosting backup job; script fields are cleared.
func (s *Store) normalizeHostingJob(in *Job) error {
	h, ok := s.Hosting(in.HostingID)
	if !ok {
		return verr("Bir hosting seçin")
	}
	in.ServerID = ""
	in.ScriptMode, in.Command, in.ScriptBody, in.Interpreter, in.Args, in.WorkDir, in.RemoteTmp = "none", "", "", "", "", "", ""
	in.CollectOutputDir, in.Patterns, in.UseMarkers, in.DeleteRemote, in.DownloadOnFail, in.SkipDownloaded = false, nil, false, false, false, false
	in.FileFilter, in.FilterHours = "all", 0

	var paths []string
	for _, p := range in.HostingPaths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if strings.ContainsAny(p, "\r\n\x00") || strings.Contains("/"+strings.ReplaceAll(p, "\\", "/")+"/", "/../") {
			return verr("Klasör geçersiz: %q", p)
		}
		paths = append(paths, cleanRemoteDir(p))
	}
	if len(paths) == 0 {
		paths = []string{"/"}
	}
	in.HostingPaths = paths
	var ex []string
	for _, p := range in.HostingExclude {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.ContainsAny(p, "\r\n\x00") || len(p) > 300 {
			return verr("Hariç tutma deseni geçersiz: %q", p)
		}
		ex = append(ex, p)
	}
	in.HostingExclude = ex

	var dbs []string
	known := map[string]string{}
	for _, d := range h.Databases {
		known[strings.ToLower(d.Name)] = d.Name
	}
	for _, d := range in.HostingDBs {
		d = strings.TrimSpace(d)
		switch {
		case d == "":
		case d == "*":
			dbs = []string{"*"}
		case known[strings.ToLower(d)] != "":
			if len(dbs) == 0 || dbs[0] != "*" {
				dbs = append(dbs, known[strings.ToLower(d)])
			}
		default:
			return verr("%s veritabanı bu hostingde tanımlı değil", d)
		}
	}
	if h.DBMethod == "" {
		dbs = nil
	}
	in.HostingDBs = dbs
	if !in.HostingFiles && len(dbs) == 0 {
		return verr("Yedeklenecek bir şey seçin: dosyalar ve/veya veritabanları")
	}
	switch in.ZipLevel {
	case "fast", "normal", "store":
	default:
		in.ZipLevel = "fast"
	}
	return nil
}

func (s *Store) saveJob(in Job) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	if in.ID != "" {
		for i, j := range s.cfg.Jobs {
			if j.ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return in, errNotFound
		}
	}
	for _, j := range s.cfg.Jobs {
		if j.ID != in.ID && strings.EqualFold(j.Name, in.Name) {
			return in, verr("Bu isimde bir görev zaten var")
		}
	}
	if idx >= 0 {
		s.cfg.Jobs[idx] = in.clone()
	} else {
		in.ID = newID()
		s.cfg.Jobs = append(s.cfg.Jobs, in.clone())
	}
	if err := s.saveLocked(); err != nil {
		return in, err
	}
	go s.notifyChange()
	return in, nil
}

func (s *Store) SetJobEnabled(id string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Jobs {
		if s.cfg.Jobs[i].ID == id {
			s.cfg.Jobs[i].Enabled = enabled
			if err := s.saveLocked(); err != nil {
				return err
			}
			go s.notifyChange()
			return nil
		}
	}
	return errNotFound
}

func (s *Store) DeleteJob(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, j := range s.cfg.Jobs {
		if j.ID == id {
			s.cfg.Jobs = append(s.cfg.Jobs[:i], s.cfg.Jobs[i+1:]...)
			if err := s.saveLocked(); err != nil {
				return err
			}
			go s.notifyChange()
			return nil
		}
	}
	return errNotFound
}

// ----- settings -----

func (s *Store) UpdateSettings(in Settings) error {
	in.Timezone = strings.TrimSpace(in.Timezone)
	if in.Timezone != "" {
		if _, err := time.LoadLocation(in.Timezone); err != nil {
			return verr("Saat dilimi tanınmadı: %s", in.Timezone)
		}
	}
	if in.MaxConcurrent < 1 || in.MaxConcurrent > 8 {
		return verr("Aynı anda çalışacak görev sayısı 1-8 arasında olmalı")
	}
	if in.MinFreeGB < 0 || in.MinFreeGB > 100000 {
		return verr("Minimum boş alan geçersiz")
	}
	if in.HistoryDays < 1 || in.HistoryDays > 3650 {
		return verr("Geçmiş saklama süresi 1-3650 gün arasında olmalı")
	}
	if in.HealthIntervalMin < 0 || in.HealthIntervalMin > 1440 {
		return verr("Sunucu kontrol aralığı 0-1440 dakika arasında olmalı")
	}
	e := &in.Email
	e.Host = strings.TrimSpace(e.Host)
	e.From = strings.TrimSpace(e.From)
	e.To = strings.TrimSpace(e.To)
	e.Username = strings.TrimSpace(e.Username)
	switch e.Security {
	case "starttls", "tls", "none":
	default:
		e.Security = "starttls"
	}
	if e.Port == 0 {
		e.Port = 587
	}
	if e.Enabled {
		if e.Host == "" || !hostRe.MatchString(e.Host) {
			return verr("SMTP sunucu adresi geçersiz")
		}
		if e.Port < 1 || e.Port > 65535 {
			return verr("SMTP portu geçersiz")
		}
		if _, err := parseAddressList(e.To); err != nil {
			return verr("Alıcı e-posta adresleri geçersiz: %v", err)
		}
		if e.From == "" {
			e.From = e.Username
		}
		if _, err := parseAddressList(e.From); err != nil {
			return verr("Gönderen e-posta adresi geçersiz")
		}
	}
	t := &in.Telegram
	t.ChatID = strings.TrimSpace(t.ChatID)
	t.BotToken = strings.TrimSpace(t.BotToken)

	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Password == "" {
		e.Password = s.cfg.Settings.Email.Password
	}
	if t.BotToken == "" {
		t.BotToken = s.cfg.Settings.Telegram.BotToken
	}
	if t.Enabled {
		if err := checkTelegram(*t, true); err != nil {
			return err
		}
	}
	s.cfg.Settings = in
	if err := s.saveLocked(); err != nil {
		return err
	}
	go s.notifyChange()
	return nil
}

// MigrateTelegramChat stores the new chat ID Telegram reports when a group
// became a supergroup. It does nothing if the user changed the ID meanwhile.
func (s *Store) MigrateTelegramChat(oldID, newID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.Settings.Telegram.ChatID != oldID || oldID == newID {
		return false
	}
	s.cfg.Settings.Telegram.ChatID = newID
	if err := s.saveLocked(); err != nil {
		s.cfg.Settings.Telegram.ChatID = oldID
		return false
	}
	go s.notifyChange()
	return true
}

// ---------------------------------------------------------------------------
// Destination path validation
// ---------------------------------------------------------------------------

// validateDestDir makes sure downloads go below an existing shared folder of an
// allowed root (e.g. /volume1/<Share>/...).
func validateDestDir(dest string, roots []string) error {
	if dest == "" || dest == "." {
		return verr("NAS hedef klasörünü seçin")
	}
	if !filepath.IsAbs(dest) {
		return verr("Hedef klasör tam yol olmalı (örn. /volume1/RemoteRunner/Yedek)")
	}
	clean := filepath.Clean(dest)
	if clean != dest {
		return verr("Hedef klasör yolu geçersiz")
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return verr("Hedef klasör yolu geçersiz")
		}
	}
	root, rel, ok := splitRoot(clean, roots)
	if !ok {
		return verr("Hedef klasör veri birimlerinin altında olmalı (%s)", strings.Join(roots, ", "))
	}
	if rel == "" {
		return verr("Hedef klasör bir paylaşım klasörünün içinde olmalı (örn. %s/RemoteRunner)", root)
	}
	share := strings.SplitN(rel, "/", 2)[0]
	if strings.HasPrefix(share, ".") || strings.HasPrefix(share, "@") {
		return verr("Sistem klasörleri hedef olarak seçilemez")
	}
	st, err := os.Stat(filepath.Join(root, share))
	if err != nil || !st.IsDir() {
		return verr("Paylaşım klasörü bulunamadı: %s. Önce ADM'de bu paylaşım klasörünü oluşturun.", filepath.Join(root, share))
	}
	return nil
}

// splitRoot returns the matching root and the remaining relative path.
func splitRoot(p string, roots []string) (root, rel string, ok bool) {
	for _, r := range roots {
		r = filepath.Clean(r)
		if p == r {
			return r, "", true
		}
		if strings.HasPrefix(p, r+"/") {
			return r, strings.TrimPrefix(p, r+"/"), true
		}
	}
	return "", "", false
}

// shareRoot returns /volumeN/<Share> for a destination path.
func shareRoot(p string, roots []string) string {
	root, rel, ok := splitRoot(p, roots)
	if !ok || rel == "" {
		return ""
	}
	return filepath.Join(root, strings.SplitN(rel, "/", 2)[0])
}

func parseAddressList(s string) ([]string, error) {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		at := strings.LastIndex(part, "@")
		if at < 1 || at == len(part)-1 || strings.ContainsAny(part, "<>\r\n\"") {
			return nil, fmt.Errorf("%q", part)
		}
		domain := part[at+1:]
		if net.ParseIP(domain) == nil && !strings.Contains(domain, ".") && domain != "localhost" {
			return nil, fmt.Errorf("%q", part)
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return nil, errors.New("adres yok")
	}
	return out, nil
}
