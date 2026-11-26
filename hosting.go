package main

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

// Hosting is a web hosting account (cPanel, Plesk, DirectAdmin, ...) that is
// backed up without a shell: files are read over FTP(S)/SFTP and zipped on
// the NAS, databases are streamed through a temporary PHP helper, a direct
// MySQL connection or mysqldump over SSH. Nothing is archived on the hosting.
type Hosting struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // ftpes | ftps | ftp | sftp
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
	RootDir  string `json:"rootDir"`           // top folder of the file backup ("" = login folder, relative = under it)
	TLSPin   string `json:"tlsPin,omitempty"`  // FTPS: trusted certificate (SHA-256) when it isn't publicly valid
	HostKey  string `json:"hostKey,omitempty"` // SFTP: host key, trusted on first use

	DBMethod     string      `json:"dbMethod"` // "" | php | remote | ssh
	SiteURL      string      `json:"siteUrl"`  // php: address the helper is called at
	WebRoot      string      `json:"webRoot"`  // php: FTP folder served at SiteURL (e.g. /public_html)
	SitePin      string      `json:"sitePin,omitempty"`
	FTPOnlyFiles bool        `json:"ftpOnlyFiles,omitempty"` // never use the PHP helper for files
	DBHost       string      `json:"dbHost"`                 // php/ssh: as seen from the hosting (localhost); remote: from the NAS
	DBPort       int         `json:"dbPort"`
	Databases    []HostingDB `json:"databases"`
	Notes        string      `json:"notes,omitempty"`
}

type HostingDB struct {
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
}

func (h Hosting) clone() Hosting {
	c := h
	c.Databases = append([]HostingDB(nil), h.Databases...)
	return c
}

// asServer gives the fields run records and notifications show.
func (h Hosting) asServer() Server {
	return Server{ID: h.ID, Name: h.Name, Host: h.Host, Port: h.Port, User: h.User, AuthType: "password", Password: h.Password, HostKey: h.HostKey}
}

var (
	hostingPorts  = map[string]int{"ftpes": 21, "ftps": 990, "ftp": 21, "sftp": 22}
	dbNameRe      = regexp.MustCompile(`^[A-Za-z0-9_$.\-]{1,64}$`)
	printableUser = regexp.MustCompile(`^[^\s\x00-\x1f\x7f]{1,128}$`)
)

func protocolName(p string) string {
	switch p {
	case "ftpes":
		return "FTP + TLS"
	case "ftps":
		return "FTPS (990)"
	case "ftp":
		return "FTP (şifresiz)"
	case "sftp":
		return "SFTP"
	}
	return p
}

// cleanRemotePath normalizes a configured hosting path but keeps it empty
// (login folder) or relative (resolved against the login folder at run time).
func cleanRemotePath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" || p == "." || p == "~" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		p = strings.TrimPrefix(p, "~/")
	}
	return path.Clean(p)
}

func cleanRemoteDir(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

func (s *Store) Hostings() []Hosting {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Hosting, len(s.cfg.Hostings))
	for i, h := range s.cfg.Hostings {
		out[i] = h.clone()
	}
	return out
}

func (s *Store) Hosting(id string) (Hosting, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, h := range s.cfg.Hostings {
		if h.ID == id {
			return h.clone(), true
		}
	}
	return Hosting{}, false
}

// normalizeHosting validates a hosting (secrets may still be empty: they are
// filled from the stored record by UpsertHosting).
func normalizeHosting(in *Hosting) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Host = strings.TrimSpace(in.Host)
	in.User = strings.TrimSpace(in.User)
	in.Notes = strings.TrimSpace(in.Notes)
	in.SiteURL = strings.TrimRight(strings.TrimSpace(in.SiteURL), "/")
	in.DBHost = strings.TrimSpace(in.DBHost)
	in.RootDir = cleanRemotePath(in.RootDir)
	if strings.ContainsAny(in.RootDir, "\r\n\x00") || strings.ContainsAny(in.WebRoot, "\r\n\x00") {
		return verr("Klasör yolu geçersiz")
	}
	if in.Name == "" {
		return verr("Hosting adı boş olamaz")
	}
	if len([]rune(in.Name)) > 60 {
		return verr("Hosting adı en fazla 60 karakter olabilir")
	}
	def, ok := hostingPorts[in.Protocol]
	if !ok {
		return verr("Bağlantı türü geçersiz")
	}
	if in.Port == 0 {
		in.Port = def
	}
	if in.Port < 1 || in.Port > 65535 {
		return verr("Port 1-65535 arasında olmalı")
	}
	if in.Host == "" || !hostRe.MatchString(in.Host) {
		return verr("Geçerli bir hosting adresi girin (örn. ftp.alanadiniz.com)")
	}
	if !printableUser.MatchString(in.User) {
		return verr("Geçerli bir FTP kullanıcı adı girin")
	}
	if strings.ContainsAny(in.Password, "\r\n\x00") {
		return verr("Parola geçersiz karakter içeriyor")
	}
	switch in.DBMethod {
	case "":
		in.Databases = nil
	case "php":
		u, err := url.Parse(in.SiteURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			return verr("Site adresini tam yazın (örn. https://alanadiniz.com)")
		}
		in.WebRoot = cleanRemotePath(in.WebRoot)
	case "remote":
		if in.DBHost == "" || !hostRe.MatchString(in.DBHost) {
			return verr("Uzak MySQL için veritabanı sunucusunun adresini girin")
		}
	case "ssh":
		if in.Protocol != "sftp" {
			return verr("SSH ile veritabanı yedeği için bağlantı türü SFTP olmalı")
		}
	default:
		return verr("Veritabanı yöntemi geçersiz")
	}
	if in.DBMethod != "php" {
		// The site address is optional then: it enables the fast file mode.
		if in.SiteURL == "" {
			in.WebRoot, in.SitePin = "", ""
		} else {
			u, err := url.Parse(in.SiteURL)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
				return verr("Site adresini tam yazın (örn. https://alanadiniz.com) ya da boş bırakın")
			}
			in.WebRoot = cleanRemotePath(in.WebRoot)
		}
	}
	if in.DBMethod != "" {
		if in.DBHost == "" {
			in.DBHost = "localhost"
		}
		if !hostRe.MatchString(in.DBHost) {
			return verr("Veritabanı sunucusu adresi geçersiz")
		}
		if in.DBPort == 0 {
			in.DBPort = 3306
		}
		if in.DBPort < 1 || in.DBPort > 65535 {
			return verr("Veritabanı portu 1-65535 arasında olmalı")
		}
		if len(in.Databases) == 0 {
			return verr("En az bir veritabanı ekleyin ya da veritabanı yöntemini \"Yok\" yapın")
		}
		seen := map[string]bool{}
		for i := range in.Databases {
			d := &in.Databases[i]
			d.Name = strings.TrimSpace(d.Name)
			d.User = strings.TrimSpace(d.User)
			if !dbNameRe.MatchString(d.Name) {
				return verr("Veritabanı adı geçersiz: %q", d.Name)
			}
			if seen[strings.ToLower(d.Name)] {
				return verr("Veritabanı iki kez eklenmiş: %s", d.Name)
			}
			seen[strings.ToLower(d.Name)] = true
			if !printableUser.MatchString(d.User) {
				return verr("%s için veritabanı kullanıcısını girin", d.Name)
			}
			if strings.ContainsAny(d.Password, "\x00") {
				return verr("%s parolası geçersiz", d.Name)
			}
		}
	} else {
		in.DBHost, in.DBPort = "", 0
	}
	return nil
}

func (s *Store) UpsertHosting(in Hosting) (Hosting, error) {
	if err := normalizeHosting(&in); err != nil {
		return in, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	if in.ID != "" {
		for i, h := range s.cfg.Hostings {
			if h.ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return in, errNotFound
		}
	}
	for _, h := range s.cfg.Hostings {
		if h.ID != in.ID && strings.EqualFold(h.Name, in.Name) {
			return in, verr("Bu isimde bir hosting zaten var")
		}
	}
	if idx >= 0 {
		old := s.cfg.Hostings[idx]
		if in.Password == "" {
			in.Password = old.Password
		}
		sameAddr := old.Host == in.Host && old.Port == in.Port && old.Protocol == in.Protocol
		if in.TLSPin == "" && sameAddr {
			in.TLSPin = old.TLSPin
		}
		if in.HostKey == "" && sameAddr {
			in.HostKey = old.HostKey
		}
		if in.SitePin == "" && in.SiteURL != "" && siteHost(old.SiteURL) == siteHost(in.SiteURL) {
			in.SitePin = old.SitePin
		}
		oldPw := map[string]string{}
		for _, d := range old.Databases {
			oldPw[strings.ToLower(d.Name)] = d.Password
		}
		for i := range in.Databases {
			if in.Databases[i].Password == "" {
				in.Databases[i].Password = oldPw[strings.ToLower(in.Databases[i].Name)]
			}
		}
	} else {
		in.ID = newID()
	}
	if in.Password == "" {
		return in, verr("FTP parolası boş olamaz")
	}
	for _, d := range in.Databases {
		if d.Password == "" {
			return in, verr("%s veritabanının parolasını girin", d.Name)
		}
	}
	if in.Protocol != "sftp" {
		in.HostKey = ""
	}
	if in.Protocol != "ftpes" && in.Protocol != "ftps" {
		in.TLSPin = ""
	}
	if idx >= 0 {
		s.cfg.Hostings[idx] = in.clone()
	} else {
		s.cfg.Hostings = append(s.cfg.Hostings, in.clone())
	}
	if err := s.saveLocked(); err != nil {
		return in, err
	}
	go s.notifyChange()
	return in, nil
}

func (s *Store) DeleteHosting(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.cfg.Jobs {
		if j.Kind == "hosting" && j.HostingID == id {
			return verr("Bu hostingi kullanan görevler var (%s). Önce görevi silin.", j.Name)
		}
	}
	for i, h := range s.cfg.Hostings {
		if h.ID == id {
			s.cfg.Hostings = append(s.cfg.Hostings[:i], s.cfg.Hostings[i+1:]...)
			if err := s.saveLocked(); err != nil {
				return err
			}
			go s.notifyChange()
			return nil
		}
	}
	return errNotFound
}

// SetHostingTrust stores a host key / certificate trusted on first use.
func (s *Store) SetHostingTrust(id, field, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.cfg.Hostings {
		h := &s.cfg.Hostings[i]
		if h.ID != id {
			continue
		}
		switch field {
		case "hostKey":
			h.HostKey = value
		case "tlsPin":
			h.TLSPin = value
		case "sitePin":
			h.SitePin = value
		default:
			return errNotFound
		}
		return s.saveLocked()
	}
	return errNotFound
}

func siteHost(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return strings.ToLower(p.Host)
}
