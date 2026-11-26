package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Hostings API
// ---------------------------------------------------------------------------

type hostingDBDTO struct {
	Name        string `json:"name"`
	User        string `json:"user"`
	HasPassword bool   `json:"hasPassword"`
}

type hostingDTO struct {
	Hosting
	Databases   []hostingDBDTO `json:"databases"`
	HasPassword bool           `json:"hasPassword"`
	HostKeyFP   string         `json:"hostKeyFingerprint,omitempty"`
	JobIDs      []string       `json:"jobIds"`
	LastRun     *RunRecord     `json:"lastRun,omitempty"`
}

func (w *Web) hostingDTO(h Hosting, jobs []Job, last map[string]RunRecord, loc *time.Location) hostingDTO {
	d := hostingDTO{Hosting: h, HasPassword: h.Password != "", JobIDs: []string{}, Databases: []hostingDBDTO{}}
	d.Password = ""
	if h.HostKey != "" {
		d.HostKeyFP = hostKeyFingerprint(h.HostKey)
	}
	d.HostKey = ""
	for _, db := range h.Databases {
		d.Databases = append(d.Databases, hostingDBDTO{Name: db.Name, User: db.User, HasPassword: db.Password != ""})
	}
	for _, j := range jobs {
		if j.Kind == "hosting" && j.HostingID == h.ID {
			d.JobIDs = append(d.JobIDs, j.ID)
			if lr, ok := last[j.ID]; ok && (d.LastRun == nil || lr.Start.After(d.LastRun.Start)) {
				lr = localizeRun(lr, loc)
				lr.Files = nil
				d.LastRun = &lr
			}
		}
	}
	return d
}

func (w *Web) handleHostings(rw http.ResponseWriter, r *http.Request) {
	loc := w.loc()
	jobs := w.store.Jobs()
	last := w.hist.LastByJob()
	out := []hostingDTO{}
	for _, h := range w.store.Hostings() {
		out = append(out, w.hostingDTO(h, jobs, last, loc))
	}
	sort.SliceStable(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	jsonOK(rw, out)
}

func (w *Web) handleHostingSave(rw http.ResponseWriter, r *http.Request) {
	var in Hosting
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	in.ID = r.PathValue("id")
	saved, err := w.store.UpsertHosting(in)
	if err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, w.hostingDTO(saved, w.store.Jobs(), w.hist.LastByJob(), w.loc()))
}

func (w *Web) handleHostingDelete(rw http.ResponseWriter, r *http.Request) {
	if err := w.store.DeleteHosting(r.PathValue("id")); err != nil {
		w.fail(rw, err)
		return
	}
	jsonOK(rw, map[string]bool{"ok": true})
}

// mergeHostingSecrets fills what the form leaves empty from the saved record.
func (w *Web) mergeHostingSecrets(in Hosting) Hosting {
	if in.ID == "" {
		return in
	}
	old, ok := w.store.Hosting(in.ID)
	if !ok {
		return in
	}
	if in.Password == "" {
		in.Password = old.Password
	}
	same := old.Host == in.Host && old.Port == in.Port && old.Protocol == in.Protocol
	if in.TLSPin == "" && same {
		in.TLSPin = old.TLSPin
	}
	if in.HostKey == "" && same {
		in.HostKey = old.HostKey
	}
	if in.SitePin == "" && siteHost(old.SiteURL) == siteHost(in.SiteURL) {
		in.SitePin = old.SitePin
	}
	pw := map[string]string{}
	for _, d := range old.Databases {
		pw[strings.ToLower(d.Name)] = d.Password
	}
	for i := range in.Databases {
		if in.Databases[i].Password == "" {
			in.Databases[i].Password = pw[strings.ToLower(in.Databases[i].Name)]
		}
	}
	return in
}

type hostingTestIn struct {
	Hosting
	TrustCert string `json:"trustCert"` // FTPS certificate fingerprint the user accepted
	TrustSite string `json:"trustSite"` // site certificate fingerprint the user accepted
	SkipDB    bool   `json:"skipDb"`
}

type testStep struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// webRootCandidates are the usual document roots of hosting panels.
var webRootCandidates = []string{"public_html", "httpdocs", "htdocs", "www", "web", "html", "wwwroot"}

func suggestWebRoots(fs hostFS, root string, ents []hostEntry) []string {
	var out []string
	names := map[string]bool{}
	for _, e := range ents {
		if e.Dir || e.Link {
			names[e.Name] = true
		}
	}
	for _, c := range webRootCandidates {
		if names[c] {
			out = append(out, path.Join(root, c))
		}
	}
	if names["domains"] { // DirectAdmin: domains/<domain>/public_html
		if sub, err := fs.List(path.Join(root, "domains")); err == nil {
			for _, d := range sub {
				if d.Dir && len(out) < 8 {
					out = append(out, path.Join(root, "domains", d.Name, "public_html"))
				}
			}
		}
	}
	if len(out) == 0 {
		out = append(out, root)
	}
	return out
}

func (w *Web) handleHostingTest(rw http.ResponseWriter, r *http.Request) {
	var in hostingTestIn
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	h := w.mergeHostingSecrets(in.Hosting)
	if in.TrustCert != "" {
		h.TLSPin = in.TrustCert
	}
	if in.TrustSite != "" {
		h.SitePin = in.TrustSite
	}
	res := map[string]any{"ok": false}
	noDBs := len(h.Databases) == 0
	if noDBs {
		// Test the file connection first; databases can be filled in later
		// (e.g. with "WordPress'ten bul", which needs this connection).
		h.DBMethod = ""
	}
	if err := normalizeHosting(&h); err != nil {
		res["error"] = err.Error()
		jsonOK(rw, res)
		return
	}
	if h.Password == "" {
		res["error"] = "FTP parolasını girin"
		jsonOK(rw, res)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	var steps []testStep
	fs, err := openHostFS(ctx, h)
	if err != nil {
		var ue *UntrustedCertError
		if errors.As(err, &ue) {
			res["cert"] = ue.Info
			res["certUntrusted"] = true
		}
		var mm *HostKeyMismatchError
		res["hostKeyMismatch"] = errors.As(err, &mm)
		res["error"] = hostingError(err)
		jsonOK(rw, res)
		return
	}
	defer fs.Close()
	switch f := fs.(type) {
	case *ftpFS:
		if f.cert.Fingerprint != "" {
			res["cert"] = f.cert
			if in.TrustCert != "" {
				res["tlsPin"] = in.TrustCert
			}
		}
		detail := "Giriş başarılı"
		if f.forceHidden {
			detail += " (sunucu MLSD desteklemiyor, LIST -a kullanılıyor)"
		}
		steps = append(steps, testStep{protocolName(h.Protocol) + " bağlantısı", true, detail})
	case *sftpFS:
		if f.newHostKey != nil {
			res["hostKey"] = f.newHostKey.Line
			res["hostKeyFingerprint"] = f.newHostKey.Fingerprint
			if h.ID != "" {
				if _, ok := w.store.Hosting(h.ID); ok && w.store.SetHostingTrust(h.ID, "hostKey", f.newHostKey.Line) == nil {
					res["hostKeySaved"] = true
				}
			}
		}
		steps = append(steps, testStep{"SFTP bağlantısı", true, "Giriş başarılı"})
	}
	root := resolveRemote(fs.Home(), h.RootDir)
	res["home"] = fs.Home()
	res["root"] = root
	ents, err := fs.List(root)
	if err != nil {
		steps = append(steps, testStep{"Kök klasör " + root, false, hostingError(err)})
	} else {
		dirs, files := 0, 0
		for _, e := range ents {
			if e.Dir {
				dirs++
			} else {
				files++
			}
		}
		steps = append(steps, testStep{"Kök klasör " + root, true, strconv.Itoa(dirs) + " klasör, " + strconv.Itoa(files) + " dosya"})
		res["webRoots"] = suggestWebRoots(fs, root, ents)
		var top []string
		for _, e := range ents {
			if e.Dir && len(top) < 40 {
				top = append(top, e.Name)
			}
		}
		res["folders"] = top
	}
	// The PHP helper: needed for the PHP database method and for the fast
	// file mode (enabled by a site address).
	fastFiles := h.SiteURL != "" && !h.FTPOnlyFiles
	needHelper := fastFiles || (h.DBMethod == "php" && len(h.Databases) > 0 && !in.SkipDB)
	var helper *phpDumper
	if needHelper {
		hp, err := newPHPDumper(ctx, h, fs, version, nil)
		if err != nil {
			steps = append(steps, testStep{"PHP yardımcısı", false, err.Error()})
			var sce *siteCertError
			if errors.As(err, &sce) {
				res["siteCert"] = sce.Info
				res["siteCertUntrusted"] = true
			}
		} else {
			helper = hp
			defer helper.Close()
			if in.TrustSite != "" {
				res["sitePin"] = in.TrustSite
			}
			detail := "Yüklendi ve " + h.SiteURL + " üzerinden çalıştı (test sonunda silindi)"
			if fastFiles {
				if err := hp.CheckFiles(ctx); err != nil {
					steps = append(steps, testStep{"Hızlı dosya yedeği", false, err.Error() + " — dosyalar FTP ile alınacak"})
				} else {
					detail += "; dosyalar hızlı modda (PHP ile) alınacak"
				}
			}
			steps = append(steps, testStep{"PHP yardımcısı", true, detail})
		}
	}
	if h.DBMethod != "" && len(h.Databases) > 0 && !in.SkipDB {
		var dumper dbDumper
		var err error
		switch {
		case h.DBMethod == "php" && helper == nil:
			err = errors.New("PHP yardımcısı çalışmadığı için denenemedi")
		case h.DBMethod == "php":
			dumper = helper
		default:
			dumper, err = w.newTestDumper(ctx, h, fs)
		}
		if err != nil {
			steps = append(steps, testStep{"Veritabanı (" + dbMethodName(h.DBMethod) + ")", false, err.Error()})
		} else {
			for _, db := range h.Databases {
				if db.Password == "" {
					steps = append(steps, testStep{"Veritabanı " + db.Name, false, "Parola girilmedi"})
					continue
				}
				sum, err := dumper.Test(ctx, db)
				if err != nil {
					steps = append(steps, testStep{"Veritabanı " + db.Name, false, err.Error()})
				} else {
					steps = append(steps, testStep{"Veritabanı " + db.Name, true, sum})
				}
			}
			if h.DBMethod != "php" {
				dumper.Close()
			}
		}
	}
	ok := true
	for _, s := range steps {
		ok = ok && s.OK
	}
	if noDBs && in.Hosting.DBMethod != "" {
		res["noDatabases"] = true
	}
	res["ok"] = ok
	res["steps"] = steps
	jsonOK(rw, res)
}

// siteCertError: the site's HTTPS certificate isn't publicly valid.
type siteCertError struct{ Info CertInfo }

func (e *siteCertError) Error() string {
	return "site sertifikası doğrulanamadı: " + e.Info.Reason + ". Testte sertifikayı inceleyip güvenebilirsiniz."
}

func (w *Web) newTestDumper(ctx context.Context, h Hosting, fs hostFS) (dbDumper, error) {
	if h.DBMethod != "php" {
		return newDumper(ctx, h, fs, version, nil)
	}
	return newPHPDumper(ctx, h, fs, version, nil)
}

// handleHostingWP reads the database settings of a WordPress site from its
// wp-config.php (in the web root or one folder above, as WordPress allows).
func (w *Web) handleHostingWP(rw http.ResponseWriter, r *http.Request) {
	var in hostingTestIn
	if err := decode(r, &in); err != nil {
		w.fail(rw, err)
		return
	}
	h := w.mergeHostingSecrets(in.Hosting)
	if in.TrustCert != "" {
		h.TLSPin = in.TrustCert
	}
	h.DBMethod, h.Databases = "", nil // only the connection is needed here
	if err := normalizeHosting(&h); err != nil {
		jsonErr(rw, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	fs, err := openHostFS(ctx, h)
	if err != nil {
		jsonErr(rw, http.StatusBadRequest, hostingError(err))
		return
	}
	defer fs.Close()
	root := resolveRemote(fs.Home(), h.RootDir)
	webRoot := resolveRemote(fs.Home(), in.WebRoot)
	if strings.TrimSpace(in.WebRoot) == "" {
		webRoot = root
	}
	cands := []string{path.Join(webRoot, "wp-config.php"), path.Join(path.Dir(webRoot), "wp-config.php")}
	if strings.TrimSpace(in.WebRoot) == "" {
		for _, c := range webRootCandidates {
			cands = append(cands, path.Join(root, c, "wp-config.php"))
		}
	}
	for _, p := range cands {
		rc, err := fs.Open(ctx, p)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(rc, 512<<10))
		rc.Close()
		cfg, ok := parseWPConfig(string(b))
		if !ok {
			continue
		}
		host := cfg.Host
		if host == "" {
			host = "localhost"
		}
		jsonOK(rw, map[string]any{"found": true, "path": p, "webRoot": path.Dir(p), "name": cfg.Name, "user": cfg.User,
			"password": cfg.Password, "host": host, "port": cfg.Port})
		return
	}
	jsonOK(rw, map[string]any{"found": false, "searched": cands})
}
