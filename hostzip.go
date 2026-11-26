package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// zipSink: a zip archive written on the NAS while data streams in. It is
// built as <name>.rrpart and renamed when complete, so a cut-off run never
// leaves a file that looks like a finished backup.
// ---------------------------------------------------------------------------

type zipSink struct {
	mu    sync.Mutex
	f     *os.File
	bw    *bufio.Writer
	zw    *zip.Writer
	tmp   string
	final string
	store bool
	owner ownerInfo
	n     int
}

func newZipSink(final, level string, owner ownerInfo) (*zipSink, error) {
	tmp := final + ".rrpart"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	zw := zip.NewWriter(bw)
	lvl := flate.BestSpeed
	if level == "normal" {
		lvl = flate.DefaultCompression
	}
	zw.RegisterCompressor(zip.Deflate, pooledFlate(lvl))
	return &zipSink{f: f, bw: bw, zw: zw, tmp: tmp, final: final, store: level == "store", owner: owner}, nil
}

// alreadyCompressed lists formats deflate can't shrink; they are stored.
var alreadyCompressed = map[string]bool{
	".zip": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true, ".7z": true, ".rar": true, ".zst": true, ".lz4": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".avif": true, ".heic": true, ".ico": false,
	".mp3": true, ".mp4": true, ".m4a": true, ".m4v": true, ".mov": true, ".avi": true, ".mkv": true, ".webm": true,
	".ogg": true, ".opus": true, ".flac": true, ".wma": true, ".woff": true, ".woff2": true, ".pdf": true,
	".docx": true, ".xlsx": true, ".pptx": true, ".odt": true, ".ods": true, ".jar": true, ".apk": true, ".wpress": true,
}

func (z *zipSink) header(name string, mt time.Time) *zip.FileHeader {
	h := &zip.FileHeader{Name: name, Method: zip.Deflate}
	if !mt.IsZero() {
		h.Modified = mt
	}
	h.SetMode(0o644)
	if !utf8.ValidString(name) {
		h.NonUTF8 = true // e.g. Windows-1254 names from an old FTP server
	}
	if z.store || alreadyCompressed[strings.ToLower(path.Ext(name))] {
		h.Method = zip.Store
	}
	return h
}

// add writes one entry; r is read until EOF. Not safe for concurrent use:
// callers hold z.mu (see addLocked) or use it from one goroutine.
func (z *zipSink) add(name string, mt time.Time, r io.Reader) (int64, error) {
	w, err := z.zw.CreateHeader(z.header(name, mt))
	if err != nil {
		return 0, err
	}
	return io.Copy(w, r)
}

func (z *zipSink) addLocked(name string, mt time.Time, r io.Reader) (int64, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	n, err := z.add(name, mt, r)
	if err == nil {
		z.n++
	}
	return n, err
}

// finish closes the archive. ok=false (failure or cancellation) keeps the
// partial data only when keepPartial is set, under the name partialName.
func (z *zipSink) finish(ok bool, partialName string) (string, int64, error) {
	cerr := z.zw.Close()
	if cerr == nil {
		cerr = z.bw.Flush()
	}
	if cerr == nil {
		cerr = z.f.Sync()
	}
	if err := z.f.Close(); cerr == nil {
		cerr = err
	}
	if cerr != nil {
		os.Remove(z.tmp)
		return "", 0, cerr
	}
	dst := z.final
	if !ok {
		if partialName == "" {
			os.Remove(z.tmp)
			return "", 0, nil
		}
		dst = partialName
	}
	if err := os.Rename(z.tmp, dst); err != nil {
		os.Remove(z.tmp)
		return "", 0, err
	}
	z.owner.apply(dst, false)
	st, err := os.Stat(dst)
	if err != nil {
		return dst, 0, err
	}
	return dst, st.Size(), nil
}

// abort drops the archive (cancelled before anything useful was written).
func (z *zipSink) abort() {
	z.f.Close()
	os.Remove(z.tmp)
}

type pooledFlateWriter struct {
	*flate.Writer
	pool *sync.Pool
}

func (w *pooledFlateWriter) Close() error {
	err := w.Writer.Close()
	w.pool.Put(w.Writer)
	return err
}

// pooledFlate reuses deflate state between entries: thousands of small
// website files would otherwise allocate ~1 MB each on a 1 GB NAS.
func pooledFlate(level int) zip.Compressor {
	pool := &sync.Pool{}
	return func(out io.Writer) (io.WriteCloser, error) {
		if fw, ok := pool.Get().(*flate.Writer); ok {
			fw.Reset(out)
			return &pooledFlateWriter{fw, pool}, nil
		}
		fw, err := flate.NewWriter(out, level)
		if err != nil {
			return nil, err
		}
		return &pooledFlateWriter{fw, pool}, nil
	}
}

// ---------------------------------------------------------------------------
// Exclusions
// ---------------------------------------------------------------------------

// excluder matches hosting paths (relative to the backup root, "/"-separated):
//
//	error_log, *.log, cache   → a file or folder with that name anywhere
//	wp-content/cache          → that folder path at any depth
//	/tmp, /public_html/old    → only that path from the backup root
//	trailing "/"              → folders only
type excluder struct{ pats []exPattern }

type exPattern struct {
	glob     string
	anchored bool // leading "/": from the root only
	segs     int  // path segments in glob
	dirOnly  bool
}

func newExcluder(list []string) excluder {
	var x excluder
	for _, p := range list {
		p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
		if p == "" {
			continue
		}
		ep := exPattern{dirOnly: strings.HasSuffix(p, "/")}
		trimmed := strings.Trim(p, "/")
		if trimmed == "" {
			continue
		}
		ep.anchored = strings.HasPrefix(p, "/")
		ep.glob = trimmed
		ep.segs = strings.Count(trimmed, "/") + 1
		x.pats = append(x.pats, ep)
	}
	return x
}

func (x excluder) match(rel string, isDir bool) bool {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return false
	}
	segs := strings.Split(rel, "/")
	for _, p := range x.pats {
		if p.dirOnly && !isDir {
			continue
		}
		if p.anchored {
			if ok, _ := path.Match(p.glob, rel); ok {
				return true
			}
			continue
		}
		// the last N segments (the walk checks every folder on the way)
		if len(segs) >= p.segs {
			if ok, _ := path.Match(p.glob, strings.Join(segs[len(segs)-p.segs:], "/")); ok {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Listing
// ---------------------------------------------------------------------------

type hostFile struct {
	Path  string // full remote path
	Rel   string // name inside the zip (relative to the hosting root)
	Size  int64
	MTime time.Time
}

type listStats struct {
	links    int
	excluded int
	retried  int
	errs     []string
}

// listProgress is reported about once a second while listing.
type listProgress struct {
	Dirs, Files int
	Bytes       int64
	Current     string
}

// maxListDepth stops runaway recursion: some FTP servers show a symbolic link
// to a parent folder as a plain folder, which would otherwise never end.
const maxListDepth = 40

// listHostingFiles walks the selected folders (relative to root) with
// `workers` parallel sessions and returns the files to back up. Over FTP+TLS
// every folder needs its own encrypted data connection, so a large site
// with thousands of folders lists much faster in parallel. Symbolic links
// are not followed: on shared hosting they point at server logs or back
// into the home folder. A folder whose listing fails is retried once on a
// fresh connection; if it still fails it is skipped (the run notes it),
// unless it is one of the folders the job asked for.
func listHostingFiles(ctx context.Context, fs hostFS, workers int, root string, paths []string, ex excluder,
	report func(listProgress), logf func(format string, a ...any)) ([]hostFile, listStats, error) {
	if workers < 1 {
		workers = 1
	}
	type item struct {
		dir, rel string
		depth    int
		top      bool // a folder the job asked for: failing to read it fails the run
	}
	var (
		mu      sync.Mutex
		cond    = sync.NewCond(&mu)
		stack   []item
		pending int // queued + being listed
		files   []hostFile
		st      listStats
		total   int64
		dirs    int
		current string
		fatal   error
		seen    = map[string]bool{}
	)
	for _, p := range paths {
		dir := path.Join(root, p)
		rel := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(dir, root)), "/")
		if root == "/" {
			rel = strings.TrimPrefix(dir, "/")
		}
		if !seen[dir] {
			seen[dir] = true
			stack = append(stack, item{dir, rel, 0, true})
			pending++
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopWake := context.AfterFunc(ctx, func() {
		mu.Lock()
		cond.Broadcast()
		mu.Unlock()
	})
	defer stopWake()

	listOne := func(conn *hostFS, own *bool, it item) ([]hostEntry, error) {
		ents, err := (*conn).List(it.dir)
		if err == nil || isSkippable(err) || ctx.Err() != nil {
			return ents, err
		}
		// Connection trouble (stall, drop): one more try on a fresh session.
		if logf != nil {
			logf("%s listelenemedi (%s); yeni bağlantıyla tekrar deneniyor", it.dir, hostingError(err))
		}
		nc, cerr := (*conn).Clone(ctx)
		if cerr != nil {
			return nil, err
		}
		if *own {
			(*conn).Close()
		}
		*conn, *own = nc, true
		mu.Lock()
		st.retried++
		mu.Unlock()
		return (*conn).List(it.dir)
	}

	worker := func(conn hostFS, own bool) {
		defer func() {
			if own {
				conn.Close()
			}
		}()
		for {
			mu.Lock()
			for len(stack) == 0 && pending > 0 && fatal == nil && ctx.Err() == nil {
				cond.Wait()
			}
			if pending == 0 || fatal != nil || ctx.Err() != nil {
				mu.Unlock()
				return
			}
			it := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			current = it.dir
			mu.Unlock()

			ents, err := listOne(&conn, &own, it)

			mu.Lock()
			pending--
			dirs++
			switch {
			case err != nil && ctx.Err() != nil:
			case err != nil && it.top:
				fatal = fmt.Errorf("%s okunamadı: %w", it.dir, err)
			case err != nil:
				st.errs = append(st.errs, it.dir+": "+hostingError(err))
			default:
				for _, e := range ents {
					rel := e.Name
					if it.rel != "" {
						rel = it.rel + "/" + e.Name
					}
					if ex.match(rel, e.Dir) {
						st.excluded++
						continue
					}
					switch {
					case e.Link:
						st.links++
					case e.Dir:
						if seen[e.Path] {
							continue
						}
						seen[e.Path] = true
						if it.depth+1 > maxListDepth {
							st.errs = append(st.errs, e.Path+": çok derin klasör (kısayol döngüsü olabilir), atlandı")
							continue
						}
						stack = append(stack, item{e.Path, rel, it.depth + 1, false})
						pending++
					default:
						files = append(files, hostFile{Path: e.Path, Rel: rel, Size: e.Size, MTime: e.MTime})
						total += e.Size
					}
				}
			}
			mu.Unlock()
			cond.Broadcast()
		}
	}

	snapshot := func() listProgress {
		mu.Lock()
		defer mu.Unlock()
		return listProgress{Dirs: dirs, Files: len(files), Bytes: total, Current: current}
	}
	reportDone := make(chan struct{})
	if report != nil {
		go func() {
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for {
				select {
				case <-reportDone:
					return
				case <-t.C:
					report(snapshot())
				}
			}
		}()
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); worker(fs, false) }()
	for w := 1; w < workers; w++ {
		c, err := fs.Clone(ctx)
		if err != nil {
			if logf != nil {
				logf("Ek bağlantı açılamadı (%s); %d bağlantıyla taranıyor", hostingError(err), w)
			}
			break
		}
		wg.Add(1)
		go func() { defer wg.Done(); worker(c, true) }()
	}
	wg.Wait()
	close(reportDone)
	if report != nil {
		report(snapshot())
	}
	if fatal != nil {
		return nil, st, fatal
	}
	if ctx.Err() != nil {
		return nil, st, context.Cause(ctx)
	}
	sort.Slice(files, func(a, b int) bool { return files[a].Rel < files[b].Rel })
	return files, st, nil
}

// ---------------------------------------------------------------------------
// Parallel download into the zip
// ---------------------------------------------------------------------------

const smallFileMax = 4 << 20 // read whole into memory, then append to the zip

type zipResult struct {
	files    int
	bytes    int64
	skipped  []string // unreadable files (permission, deleted meanwhile)
	warnings int
}

// isSkippable: the file itself can't be read (not a connection problem).
func isSkippable(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return strings.HasPrefix(err.Error(), "550") || strings.Contains(low, "permission denied") ||
		strings.Contains(low, "no such file") || strings.Contains(low, "not found") || errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, os.ErrPermission)
}

// zipFiles downloads files with `workers` parallel sessions and appends them
// to the sink. Only the file being written is held in the zip lock; small
// files are read into memory first so slow downloads don't block the writer.
func zipFiles(ctx context.Context, fs hostFS, workers int, files []hostFile, sink *zipSink, onBytes func(n int64, f hostFile, idx int), lg *runLog) (zipResult, error) {
	var res zipResult
	var mu sync.Mutex
	var next int64 = -1
	var firstErr error
	var done atomic.Int64
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	worker := func(conn hostFS, own bool) {
		if own {
			defer conn.Close()
		}
		buf := new(bytes.Buffer)
		for {
			i := int(atomic.AddInt64(&next, 1))
			if i >= len(files) || ctx.Err() != nil {
				return
			}
			f := files[i]
			var err error
			for attempt := 0; attempt < 2; attempt++ {
				err = copyOne(ctx, conn, f, i, sink, buf, func(n int64) { onBytes(n, f, int(done.Load())+1) })
				var se *sinkError
				if err == nil || isSkippable(err) || ctx.Err() != nil || errors.As(err, &se) {
					break
				}
				// Connection trouble: reconnect this worker once and retry.
				lg.Error("%s: %s — yeniden bağlanılıyor", f.Rel, hostingError(err))
				if nc, cerr := conn.Clone(ctx); cerr == nil {
					if own {
						conn.Close()
					}
					conn, own = nc, true
				}
			}
			switch {
			case err == nil:
				done.Add(1)
				mu.Lock()
				res.files++
				if f.Size > 0 {
					res.bytes += f.Size
				}
				mu.Unlock()
			case ctx.Err() != nil:
				return
			case isSkippable(err):
				mu.Lock()
				res.skipped = append(res.skipped, f.Rel)
				mu.Unlock()
				lg.Error("Okunamadı, atlandı: %s (%s)", f.Rel, hostingError(err))
			default:
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %s", f.Rel, hostingError(err))
				}
				mu.Unlock()
				cancel(firstErr)
				return
			}
		}
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); worker(fs, false) }()
	for w := 1; w < workers; w++ {
		conn, err := fs.Clone(ctx)
		if err != nil {
			lg.Info("Ek bağlantı açılamadı (%s); %d bağlantıyla devam ediliyor", hostingError(err), w)
			break
		}
		wg.Add(1)
		go func() { defer wg.Done(); worker(conn, true) }()
	}
	wg.Wait()
	if firstErr != nil {
		return res, firstErr
	}
	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return res, err
	}
	if ctx.Err() != nil {
		return res, context.Cause(ctx)
	}
	return res, nil
}

type countingReader struct {
	r  io.Reader
	fn func(int64)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.fn(int64(n))
	}
	return n, err
}

// copyOne downloads one file completely (small: memory, large: a temp file
// next to the zip) before appending it, so a broken transfer can be retried
// and never leaves a truncated entry in the archive.
func copyOne(ctx context.Context, conn hostFS, f hostFile, idx int, sink *zipSink, buf *bytes.Buffer, onBytes func(int64)) (err error) {
	rc, err := conn.Open(ctx, f.Path)
	if err != nil {
		return err
	}
	var got int64
	src := &countingReader{r: rc, fn: func(n int64) { got += n; onBytes(n) }}
	defer func() {
		if err != nil && got > 0 {
			onBytes(-got) // progress counts this file again on retry
		}
	}()
	if f.Size >= 0 && f.Size <= smallFileMax {
		buf.Reset()
		_, rerr := buf.ReadFrom(src)
		cerr := rc.Close()
		if rerr != nil {
			return rerr
		}
		if cerr != nil {
			return cerr
		}
		if _, err := sink.addLocked(f.Rel, f.MTime, bytes.NewReader(buf.Bytes())); err != nil {
			return &sinkError{err}
		}
		return nil
	}
	tmp := fmt.Sprintf("%s.%d.part", sink.tmp, idx)
	tf, err := os.OpenFile(tmp, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		rc.Close()
		return &sinkError{err}
	}
	defer func() { tf.Close(); os.Remove(tmp) }()
	_, rerr := io.Copy(tf, src)
	cerr := rc.Close()
	if rerr != nil {
		var pe *os.PathError
		if errors.As(rerr, &pe) && pe.Path == tmp {
			return &sinkError{rerr} // NAS disk, not the network
		}
		return rerr
	}
	if cerr != nil {
		return cerr
	}
	if _, err := tf.Seek(0, io.SeekStart); err != nil {
		return &sinkError{err}
	}
	if _, err := sink.addLocked(f.Rel, f.MTime, tf); err != nil {
		return &sinkError{err}
	}
	return nil
}

// sinkError: writing the archive failed (NAS disk) or an entry is broken;
// never retried.
type sinkError struct{ err error }

func (e *sinkError) Error() string { return e.err.Error() }
func (e *sinkError) Unwrap() error { return e.err }
