package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// Fast mode: the PHP helper lists the folders on the hosting's own disk (one
// request instead of one FTP data connection per folder) and sends files in
// batches (one HTTPS stream instead of one data connection per file). Nothing
// is written on the hosting; files the helper can't read fall back to FTP.
// ---------------------------------------------------------------------------

// homeRel turns an absolute FTP path into a path relative to the login folder.
func homeRel(home, p string) (string, bool) {
	home, p = path.Clean(home), path.Clean(p)
	if p == home {
		return "", true
	}
	prefix := strings.TrimSuffix(home, "/") + "/"
	if strings.HasPrefix(p, prefix) {
		return strings.TrimPrefix(p, prefix), true
	}
	return "", false
}

func (p *phpDumper) webRel() (string, error) {
	r, ok := homeRel(p.fs.Home(), p.webRoot)
	if !ok {
		return "", fmt.Errorf("web kök klasörü (%s) giriş klasörünün (%s) altında değil", p.webRoot, p.fs.Home())
	}
	return r, nil
}

// CheckFiles asks the helper where the FTP login folder is on its disk: the
// fast mode needs the web root to map onto the FTP paths.
func (p *phpDumper) CheckFiles(ctx context.Context) error {
	webRel, err := p.webRel()
	if err != nil {
		return err
	}
	var r struct {
		Home string `json:"home"`
	}
	return p.postJSON(ctx, url.Values{"action": {"where"}, "webrel": {webRel}}, &r)
}

// readLine reads one protocol line (bounded, without the newline).
func readLine(r *bufio.Reader) (string, error) {
	var b []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		b = append(b, chunk...)
		if len(b) > 1<<20 {
			return "", errors.New("protokol satırı çok uzun")
		}
		if !isPrefix {
			return string(b), nil
		}
	}
}

// ListFiles lists the selected folders (relative to root) on the hosting.
// Folders PHP can't read are reported in failedDirs (absolute FTP paths) so
// the caller can list them over FTP.
func (p *phpDumper) ListFiles(ctx context.Context, root string, paths []string, ex excluder, report func(listProgress)) (files []hostFile, st listStats, failedDirs []string, err error) {
	home := p.fs.Home()
	webRel, err := p.webRel()
	if err != nil {
		return nil, st, nil, err
	}
	rootRel, ok := homeRel(home, root)
	if !ok {
		return nil, st, nil, fmt.Errorf("yedek kökü (%s) giriş klasörünün altında değil", root)
	}
	var dirs []string
	for _, q := range paths {
		r, ok := homeRel(home, path.Join(root, q))
		if !ok {
			return nil, st, nil, fmt.Errorf("%s giriş klasörünün altında değil", q)
		}
		dirs = append(dirs, r)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := p.post(ctx, url.Values{"action": {"list"}, "webrel": {webRel}, "dirs": {strings.Join(dirs, "\n")}})
	if err != nil {
		return nil, st, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-RR-Encoding") == "" {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, st, nil, helperHTTPError(resp, body, p)
	}
	idle := 5 * time.Minute
	timer := time.AfterFunc(idle, func() { cancel(errors.New("hostingden 5 dakikadır liste gelmiyor")) })
	defer timer.Stop()
	var src io.Reader = &idleReader{r: resp.Body, timer: timer, idle: idle}
	if resp.Header.Get("X-RR-Encoding") == "gzip" {
		zr, err := gzip.NewReader(src)
		if err != nil {
			return nil, st, nil, fmt.Errorf("liste okunamadı: %w", err)
		}
		defer zr.Close()
		src = zr
	}
	br := bufio.NewReaderSize(src, 256<<10)
	// toRoot: home-relative → name inside the zip (relative to the backup root)
	toRoot := func(rel string) string {
		if rootRel == "" {
			return rel
		}
		return strings.TrimPrefix(rel, rootRel+"/")
	}
	excluded := map[string]bool{} // home-relative folders left out
	underExcluded := func(rel string) bool {
		for d := path.Dir(rel); d != "." && d != "/" && d != ""; d = path.Dir(d) {
			if excluded[d] {
				return true
			}
		}
		return false
	}
	var total int64
	dirCount := 0
	last := time.Now()
	done := false
	for !done {
		line, err := readLine(br)
		if err != nil {
			if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
				return nil, st, nil, cause
			}
			return nil, st, nil, fmt.Errorf("liste yarıda kesildi: %w", err)
		}
		f := strings.SplitN(line, " ", 4)
		switch f[0] {
		case "END":
			done = true
		case "D", "L", "U":
			if len(f) < 2 {
				continue
			}
			rel, _ := url.PathUnescape(f[1])
			if underExcluded(rel) {
				if f[0] == "D" {
					excluded[rel] = true
				}
				continue
			}
			switch f[0] {
			case "D":
				dirCount++
				if ex.match(toRoot(rel), true) {
					excluded[rel] = true
					st.excluded++
				}
			case "L":
				if !ex.match(toRoot(rel), false) {
					st.links++
				}
			case "U": // PHP may run as another user: FTP can often still read it
				if !ex.match(toRoot(rel), false) {
					files = append(files, hostFile{Path: path.Join(home, rel), Rel: toRoot(rel), Size: -1})
				}
			}
		case "F":
			if len(f) < 4 {
				continue
			}
			rel, _ := url.PathUnescape(f[3])
			if underExcluded(rel) {
				continue
			}
			if ex.match(toRoot(rel), false) {
				st.excluded++
				continue
			}
			size, _ := strconv.ParseInt(f[1], 10, 64)
			mt, _ := strconv.ParseInt(f[2], 10, 64)
			files = append(files, hostFile{Path: path.Join(home, rel), Rel: toRoot(rel), Size: size, MTime: time.Unix(mt, 0)})
			total += size
		case "E":
			if len(f) < 2 {
				continue
			}
			rel, _ := url.PathUnescape(f[1])
			if underExcluded(rel) || excluded[rel] {
				continue
			}
			failedDirs = append(failedDirs, path.Join(home, rel))
		}
		if report != nil && time.Since(last) > time.Second {
			last = time.Now()
			report(listProgress{Dirs: dirCount, Files: len(files), Bytes: total})
		}
	}
	if report != nil {
		report(listProgress{Dirs: dirCount, Files: len(files), Bytes: total})
	}
	sort.Slice(files, func(a, b int) bool { return files[a].Rel < files[b].Rel })
	return files, st, failedDirs, nil
}

const (
	packMaxFiles = 1500
	packMaxBytes = 48 << 20  // per request: stays well within PHP time limits
	packMaxFile  = 256 << 20 // larger files go over FTP (resumable, no PHP time limit)
)

// PackFiles downloads files in batches through the helper into the sink.
// It returns the files that must still be fetched over FTP (too large,
// unreadable for PHP, or a batch that was cut off).
func (p *phpDumper) PackFiles(ctx context.Context, files []hostFile, sink *zipSink, workers int, onBytes func(int64, hostFile, int), lg *runLog) (zipResult, []hostFile, error) {
	var res zipResult
	var fallback []hostFile
	home := p.fs.Home()
	webRel, err := p.webRel()
	if err != nil {
		return res, files, err
	}
	// batches
	var batches [][]hostFile
	var cur []hostFile
	var curBytes int64
	for _, f := range files {
		if f.Size < 0 || f.Size > packMaxFile {
			fallback = append(fallback, f)
			continue
		}
		if len(cur) > 0 && (len(cur) >= packMaxFiles || curBytes+f.Size > packMaxBytes) {
			batches = append(batches, cur)
			cur, curBytes = nil, 0
		}
		cur = append(cur, f)
		curBytes += f.Size
	}
	if len(cur) > 0 {
		batches = append(batches, cur)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var mu sync.Mutex
	var done atomic.Int64
	var next atomic.Int64
	next.Store(-1)
	var fatal error
	work := func() {
		buf := new(bytes.Buffer)
		for {
			i := int(next.Add(1))
			if i >= len(batches) || ctx.Err() != nil {
				return
			}
			got, failed, err := p.packBatch(ctx, home, webRel, batches[i], sink, buf, func(n int64, f hostFile) { onBytes(n, f, int(done.Load())+1) }, &done)
			mu.Lock()
			res.files += got.files
			res.bytes += got.bytes
			fallback = append(fallback, failed...)
			if err != nil {
				var se *sinkError
				if errors.As(err, &se) {
					if fatal == nil {
						fatal = err
					}
					mu.Unlock()
					cancel(err)
					return
				}
				if ctx.Err() == nil && lg != nil {
					lg.Error("Paket %d/%d yarıda kaldı (%s); kalan %d dosya FTP ile indirilecek", i+1, len(batches), err.Error(), len(failed))
				}
			}
			mu.Unlock()
		}
	}
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() { defer wg.Done(); work() }()
	}
	wg.Wait()
	if fatal != nil {
		return res, nil, fatal
	}
	if ctx.Err() != nil {
		return res, nil, context.Cause(ctx)
	}
	sort.Slice(fallback, func(a, b int) bool { return fallback[a].Rel < fallback[b].Rel })
	return res, fallback, nil
}

// packBatch streams one batch. Files completed before an error stay in the
// zip; the rest are returned as failed (for FTP).
func (p *phpDumper) packBatch(ctx context.Context, home, webRel string, batch []hostFile, sink *zipSink, buf *bytes.Buffer,
	onBytes func(int64, hostFile), done *atomic.Int64) (zipResult, []hostFile, error) {
	var res zipResult
	byRel := make(map[string]hostFile, len(batch))
	var lines []string
	for _, f := range batch {
		r, _ := homeRel(home, f.Path)
		byRel[r] = f
		lines = append(lines, url.PathEscape(r))
	}
	finished := map[string]bool{}
	remaining := func() []hostFile {
		var out []hostFile
		for _, f := range batch {
			r, _ := homeRel(home, f.Path)
			if !finished[r] {
				out = append(out, f)
			}
		}
		return out
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	resp, err := p.post(ctx, url.Values{"action": {"pack"}, "webrel": {webRel}, "files": {strings.Join(lines, "\n")}})
	if err != nil {
		return res, remaining(), err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-RR-Encoding") == "" {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return res, remaining(), helperHTTPError(resp, body, p)
	}
	idle := 3 * time.Minute
	timer := time.AfterFunc(idle, func() { cancel(errors.New("hostingden 3 dakikadır veri gelmiyor")) })
	defer timer.Stop()
	br := bufio.NewReaderSize(&idleReader{r: resp.Body, timer: timer, idle: idle}, 1<<20)
	streamErr := func(err error) error {
		if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
			return cause
		}
		return fmt.Errorf("akış kesildi: %w", err)
	}
	for {
		line, err := readLine(br)
		if err != nil {
			return res, remaining(), streamErr(err)
		}
		fld := strings.SplitN(line, " ", 4)
		switch fld[0] {
		case "END":
			return res, remaining(), nil
		case "E":
			// PHP could not open it: leave it for FTP (not finished)
			continue
		case "F":
		default:
			return res, remaining(), fmt.Errorf("beklenmeyen yanıt: %.60q", line)
		}
		if len(fld) < 4 {
			return res, remaining(), fmt.Errorf("bozuk başlık: %.60q", line)
		}
		size, err := strconv.ParseInt(fld[1], 10, 64)
		if err != nil || size < 0 {
			return res, remaining(), fmt.Errorf("bozuk boyut: %.60q", line)
		}
		rel, _ := url.PathUnescape(fld[3])
		hf, ok := byRel[rel]
		if !ok {
			return res, remaining(), fmt.Errorf("istenmeyen dosya geldi: %s", rel)
		}
		if mt, err := strconv.ParseInt(fld[2], 10, 64); err == nil && hf.MTime.IsZero() {
			hf.MTime = time.Unix(mt, 0)
		}
		src := &countingReader{r: io.LimitReader(br, size), fn: func(n int64) { onBytes(n, hf) }}
		var body io.Reader
		var tmp *os.File
		var tmpPath string
		if size <= smallFileMax {
			buf.Reset()
			if _, err := buf.ReadFrom(src); err != nil {
				return res, remaining(), streamErr(err)
			}
			body = bytes.NewReader(buf.Bytes())
		} else {
			tmpPath = fmt.Sprintf("%s.pack%d.part", sink.tmp, done.Load())
			tmp, err = os.OpenFile(tmpPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
			if err != nil {
				return res, remaining(), &sinkError{err}
			}
			_, cerr := io.Copy(tmp, src)
			if cerr == nil {
				_, cerr = tmp.Seek(0, io.SeekStart)
			}
			if cerr != nil {
				tmp.Close()
				os.Remove(tmpPath)
				var pe *os.PathError
				if errors.As(cerr, &pe) && pe.Path == tmpPath {
					return res, remaining(), &sinkError{cerr}
				}
				return res, remaining(), streamErr(cerr)
			}
			body = tmp
		}
		// "\nK" = complete, "\nX" = the file shrank while being read
		nl, err1 := br.ReadByte()
		trailer, err2 := readLine(br)
		if err1 != nil || err2 != nil || nl != '\n' || (trailer != "K" && trailer != "X") {
			if tmp != nil {
				tmp.Close()
				os.Remove(tmpPath)
			}
			return res, remaining(), streamErr(errors.Join(err1, err2, errors.New("dosya sonu işareti yok")))
		}
		if trailer == "K" {
			if _, err := sink.addLocked(hf.Rel, hf.MTime, body); err != nil {
				if tmp != nil {
					tmp.Close()
					os.Remove(tmpPath)
				}
				return res, remaining(), &sinkError{err}
			}
			finished[rel] = true
			res.files++
			res.bytes += size
			done.Add(1)
		}
		if tmp != nil {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}
}

// ---------------------------------------------------------------------------
// Reuse: files whose size and modification time match the previous backup
// are copied from that zip (compressed bytes as they are, after a checksum
// test) instead of being downloaded again.
// ---------------------------------------------------------------------------

type reuseSource struct {
	path   string
	zr     *zip.ReadCloser
	byName map[string]*zip.File
}

// prevArchive finds the newest complete files archive of this hosting job.
func prevArchive(job Job, base, currentDest string) string {
	prefix := base + "_dosyalar_"
	pick := func(dir string) string {
		ents, err := os.ReadDir(dir)
		if err != nil {
			return ""
		}
		var names []string
		for _, e := range ents {
			n := e.Name()
			if !e.IsDir() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, ".zip") && !strings.Contains(n, "_EKSIK") {
				names = append(names, n)
			}
		}
		if len(names) == 0 {
			return ""
		}
		sort.Strings(names)
		return filepath.Join(dir, names[len(names)-1])
	}
	if !job.DatedFolder {
		return pick(job.DestDir)
	}
	ents, err := os.ReadDir(job.DestDir)
	if err != nil {
		return ""
	}
	var dirs []string
	for _, e := range ents {
		if e.IsDir() && datedFolderRe.MatchString(e.Name()) && filepath.Join(job.DestDir, e.Name()) != currentDest {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dirs)))
	for i, d := range dirs {
		if i >= 10 {
			break
		}
		if p := pick(filepath.Join(job.DestDir, d)); p != "" {
			return p
		}
	}
	return ""
}

func openReuse(p string) (*reuseSource, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, err
	}
	rs := &reuseSource{path: p, zr: zr, byName: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		rs.byName[f.Name] = f
	}
	return rs, nil
}

func (r *reuseSource) Close() { r.zr.Close() }

// match: same name, size and modification time (to the second).
func (r *reuseSource) match(f hostFile) *zip.File {
	e := r.byName[f.Rel]
	if e == nil || f.Size < 0 || f.MTime.IsZero() || int64(e.UncompressedSize64) != f.Size || e.Modified.IsZero() {
		return nil
	}
	if e.Modified.Unix() != f.MTime.Unix() {
		return nil
	}
	return e
}

// copyFrom verifies an entry of the previous archive (checksum) and copies
// its compressed bytes into the new archive.
func (z *zipSink) copyFrom(f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, rc)
	rc.Close()
	if err != nil {
		return err // damaged in the old archive: download it again
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if err := z.zw.Copy(f); err != nil {
		return &sinkError{err}
	}
	z.n++
	return nil
}
