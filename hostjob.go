package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var errJobTimeout = errors.New("görev süresi doldu")

// fileSafe makes a name usable in file names on the NAS share.
var unsafeFileChars = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]+|\s+`)

func fileSafe(s string) string {
	s = strings.Trim(unsafeFileChars.ReplaceAllString(strings.TrimSpace(s), "_"), "._")
	if s == "" {
		return "hosting"
	}
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

// hostingPermanent: retrying the connection can't help.
func hostingPermanent(err error) bool {
	var ue *UntrustedCertError
	var mm *HostKeyMismatchError
	if errors.As(err, &ue) || errors.As(err, &mm) || errors.Is(err, context.Canceled) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.HasPrefix(err.Error(), "530") || strings.Contains(low, "login incorrect") || strings.Contains(low, "unable to authenticate") ||
		strings.Contains(low, "authentication failed")
}

func selectedDBs(h Hosting, names []string) []HostingDB {
	if h.DBMethod == "" || len(names) == 0 {
		return nil
	}
	if names[0] == "*" {
		return h.Databases
	}
	var out []HostingDB
	for _, n := range names {
		for _, d := range h.Databases {
			if strings.EqualFold(d.Name, n) {
				out = append(out, d)
			}
		}
	}
	return out
}

// speedMeter feeds the live progress from parallel download workers.
type speedMeter struct {
	ar    *activeRun
	mu    sync.Mutex
	lastT time.Time
	lastN int64
	n     int64
}

func newSpeedMeter(ar *activeRun) *speedMeter { return &speedMeter{ar: ar, lastT: time.Now()} }

func (m *speedMeter) add(delta int64, file string, idx int) {
	m.mu.Lock()
	m.n += delta
	var speed float64
	update := false
	if now := time.Now(); now.Sub(m.lastT) >= time.Second {
		speed = float64(m.n-m.lastN) / now.Sub(m.lastT).Seconds()
		m.lastT, m.lastN = now, m.n
		update = true
	}
	m.mu.Unlock()
	m.ar.update(func(_ *RunRecord, p *Progress) {
		p.BytesDone += delta
		if file != "" {
			p.File = file
		}
		if idx > p.FileIndex {
			p.FileIndex = idx
		}
		if update {
			if p.Speed == 0 {
				p.Speed = speed
			} else {
				p.Speed = 0.6*p.Speed + 0.4*speed
			}
		}
	})
}

type countWriter struct {
	w  io.Writer
	fn func(int64)
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if n > 0 {
		c.fn(int64(n))
	}
	return n, err
}

func (e *Engine) runHostingJob(ctx context.Context, ar *activeRun, job Job) (out runOutcome) {
	lg := ar.log
	settings := e.store.Settings()
	loc := settings.Location()
	h, ok := e.store.Hosting(job.HostingID)
	if !ok {
		out.status, out.err = "failed", "Görevin hostingi bulunamadı"
		lg.Error("%s", out.err)
		return out
	}
	lg.Info("Görev: %s  |  Hosting: %s (%s, %s@%s:%d)  |  Tetik: %s", job.Name, h.Name, protocolName(h.Protocol), h.User, h.Host, h.Port, triggerText(ar.rec.Trigger))
	if job.TimeoutMin > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, time.Duration(job.TimeoutMin)*time.Minute, errJobTimeout)
		defer cancel()
	}
	stopped := func() bool {
		if ctx.Err() == nil {
			return false
		}
		if errors.Is(context.Cause(ctx), errJobTimeout) {
			out.status = "timeout"
			out.err = fmt.Sprintf("Görev %d dakika içinde bitmedi ve durduruldu", job.TimeoutMin)
		} else {
			out.status = "cancelled"
			out.err = causeText(ctx)
		}
		lg.Error("%s", out.err)
		return true
	}
	fail := func(format string, a ...any) runOutcome {
		if stopped() {
			return out
		}
		out.status = "failed"
		out.err = fmt.Sprintf(format, a...)
		lg.Error("%s", out.err)
		return out
	}

	// 1) Connect (FTP/FTPS/SFTP) with retries for transient errors.
	var fs hostFS
	for attempt := 0; ; attempt++ {
		ar.setPhase("connecting")
		if attempt == 0 {
			lg.Info("Bağlanılıyor (%s)...", protocolName(h.Protocol))
		} else {
			lg.Info("Bağlanılıyor (deneme %d/%d)...", attempt+1, job.Retries+1)
		}
		c, err := openHostFS(ctx, h)
		if err == nil {
			fs = c
			break
		}
		if ctx.Err() != nil {
			return fail("%s", causeText(ctx))
		}
		if hostingPermanent(err) || attempt >= job.Retries {
			return fail("Bağlantı kurulamadı: %s", hostingError(err))
		}
		wait := time.Duration(attempt+1) * 30 * time.Second
		lg.Error("Bağlantı hatası: %s — %s sonra tekrar denenecek", hostingError(err), humanDuration(wait))
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return fail("%s", causeText(ctx))
		}
	}
	defer fs.Close()
	if sf, ok := fs.(*sftpFS); ok && sf.newHostKey != nil {
		if e.store.SetHostingTrust(h.ID, "hostKey", sf.newHostKey.Line) == nil {
			lg.Info("SFTP sunucu anahtarı ilk bağlantıda kaydedildi: %s", sf.newHostKey.Fingerprint)
		}
	}
	root := resolveRemote(fs.Home(), h.RootDir)
	lg.Info("Bağlandı (%s), giriş klasörü %s", fs.Describe(), fs.Home())

	// 2) Destination on the NAS.
	destRun := job.DestDir
	if job.DatedFolder {
		destRun = filepath.Join(job.DestDir, ar.rec.Start.In(loc).Format("2006-01-02_15-04-05"))
	}
	owner := ownerFor(destRun, e.roots)
	if err := mkdirAllOwned(destRun, owner); err != nil {
		return fail("Hedef klasör oluşturulamadı: %v", err)
	}
	out.destPath = destRun
	stamp := ar.rec.Start.In(loc).Format("2006-01-02_15-04")
	base := fileSafe(h.Name)
	reserve := uint64(settings.MinFreeGB * (1 << 30))
	var problems, notes []string
	addOut := func(p string, size int64, src string) {
		out.files = append(out.files, FileRecord{Remote: src, Local: p, Size: size})
		out.bytes += size
	}

	// 3) Files, zipped on the NAS. Fast mode: the PHP helper lists the folders
	// on the hosting itself and sends files in batches (FTP is the fallback).
	// Files unchanged since the previous backup are copied from its zip.
	var helper *phpDumper
	defer func() {
		if helper != nil {
			helper.Close()
		}
	}()
	helperTried := false
	useHelper := func() *phpDumper {
		if helper != nil || helperTried || h.SiteURL == "" {
			return helper
		}
		helperTried = true
		hp, err := newPHPDumper(ctx, h, fs, version, lg)
		if err != nil {
			lg.Error("PHP yardımcısı kullanılamadı: %s", err.Error())
			return nil
		}
		helper = hp
		return helper
	}
	if job.HostingFiles {
		ar.setPhase("collecting")
		ex := newExcluder(job.HostingExclude)
		ftpWorkers := 6
		if h.Protocol == "sftp" {
			ftpWorkers = 4
		}
		listStart := time.Now()
		lastLog := time.Now()
		report := func(p listProgress) {
			ar.update(func(_ *RunRecord, pr *Progress) {
				pr.FileCount, pr.BytesTotal, pr.FileIndex, pr.File = p.Files, p.Bytes, p.Dirs, p.Current
			})
			if time.Since(lastLog) >= 15*time.Second {
				lastLog = time.Now()
				lg.Info("Taranıyor: %d klasör, %d dosya (%s) — %s", p.Dirs, p.Files, humanBytes(p.Bytes), p.Current)
			}
		}
		logf := func(format string, a ...any) { lg.Error(format, a...) }
		var files []hostFile
		var st listStats
		precise := false
		fast := h.SiteURL != "" && !h.FTPOnlyFiles
		if fast {
			fast = false
			if hp := useHelper(); hp != nil {
				lg.Info("Dosyalar hostingde listeleniyor (PHP yardımcısı, hızlı mod): %s (kök %s)", strings.Join(job.HostingPaths, ", "), root)
				list, lst, failedDirs, err := hp.ListFiles(ctx, root, job.HostingPaths, ex, report)
				switch {
				case err != nil && ctx.Err() != nil:
					return fail("%s", causeText(ctx))
				case err != nil:
					lg.Error("Hızlı listeleme olmadı (%s); FTP ile listelenecek", err.Error())
				default:
					files, st, fast, precise = list, lst, true, true
					if len(failedDirs) > 0 {
						// PHP may run as another user: try those folders over FTP
						var rels []string
						for _, d := range failedDirs {
							if r, ok := homeRel(root, d); ok {
								rels = append(rels, "/"+r)
							}
						}
						lg.Info("%d klasörü PHP okuyamadı; FTP ile listeleniyor", len(rels))
						for _, r := range rels {
							more, st2, err := listHostingFiles(ctx, fs, 1, root, []string{r}, ex, nil, logf)
							if err != nil {
								st.errs = append(st.errs, r+": "+hostingError(err))
								continue
							}
							files = append(files, more...)
							st.links += st2.links
							st.excluded += st2.excluded
							st.errs = append(st.errs, st2.errs...)
						}
						sort.Slice(files, func(a, b int) bool { return files[a].Rel < files[b].Rel })
					}
				}
			}
		}
		if !fast {
			lg.Info("Dosyalar listeleniyor: %s (kök %s, %d bağlantı)", strings.Join(job.HostingPaths, ", "), root, ftpWorkers)
			var err error
			files, st, err = listHostingFiles(ctx, fs, ftpWorkers, root, job.HostingPaths, ex, report, logf)
			if err != nil {
				return fail("Dosyalar listelenemedi: %s", hostingError(err))
			}
			precise = fs.PreciseTimes()
		}
		lg.Info("Listeleme bitti (%s)", humanDuration(time.Since(listStart)))
		// The helper itself (and any left behind by an interrupted run) is
		// not part of the site.
		kept := files[:0]
		for _, f := range files {
			if !helperNameRe.MatchString(path.Base(f.Rel)) {
				kept = append(kept, f)
			}
		}
		files = kept
		for _, m := range st.errs {
			lg.Error("Klasör okunamadı, atlandı: %s", m)
		}
		if len(st.errs) > 0 {
			notes = append(notes, fmt.Sprintf("%d klasör okunamadı", len(st.errs)))
		}
		var total int64
		for _, f := range files {
			if f.Size > 0 {
				total += f.Size
			}
		}
		extra := ""
		if st.excluded > 0 {
			extra += fmt.Sprintf(", %d öğe hariç tutuldu", st.excluded)
		}
		if st.links > 0 {
			extra += fmt.Sprintf(", %d kısayol (symlink) atlandı", st.links)
		}
		lg.Info("Yedeklenecek: %d dosya, toplam %s%s", len(files), humanBytes(total), extra)
		if free, err := freeBytes(destRun); err == nil && uint64(total)+reserve > free {
			return fail("NAS'ta yeterli boş alan yok: gerekli en fazla %s, boş %s (ayrılan minimum %s)", humanBytes(total), humanBytes(int64(free)), humanBytes(int64(reserve)))
		}
		zipPath := filepath.Join(destRun, fmt.Sprintf("%s_dosyalar_%s.zip", base, stamp))
		sink, err := newZipSink(zipPath, job.ZipLevel, owner)
		if err != nil {
			return fail("Arşiv oluşturulamadı: %v", err)
		}
		ar.setPhase("downloading")
		ar.update(func(_ *RunRecord, p *Progress) {
			p.FileCount, p.BytesTotal, p.BytesDone, p.FileIndex, p.File, p.Speed = len(files), total, 0, 0, "", 0
		})
		meter := newSpeedMeter(ar)
		started := time.Now()

		// Unchanged files: copy from the previous backup instead of downloading.
		toFetch := files
		reused := 0
		var reusedBytes int64
		if !job.HostingNoReuse && len(files) > 0 {
			if !precise {
				lg.Info("Sunucu dosya zamanlarını saniye hassasiyetiyle vermiyor (MLSD yok); tüm dosyalar indirilecek")
			} else if prev := prevArchive(job, base, destRun); prev != "" {
				rs, err := openReuse(prev)
				if err != nil {
					lg.Error("Önceki yedek açılamadı (%v); tüm dosyalar indirilecek", err)
				} else {
					defer rs.Close()
					type pair struct {
						f hostFile
						e *zip.File
					}
					var pairs []pair
					var fetch []hostFile
					for _, f := range files {
						if e := rs.match(f); e != nil {
							pairs = append(pairs, pair{f, e})
						} else {
							fetch = append(fetch, f)
						}
					}
					lg.Info("Önceki yedek %s: %d dosya değişmemiş, oradan kopyalanıyor; %d yeni/değişen dosya indirilecek", filepath.Base(prev), len(pairs), len(fetch))
					for i, pr := range pairs {
						if ctx.Err() != nil {
							break
						}
						if err := sink.copyFrom(pr.e); err != nil {
							var se *sinkError
							if errors.As(err, &se) {
								sink.finish(false, "")
								return fail("Arşiv yazılamadı: %v", err)
							}
							lg.Error("Önceki yedekteki kopya bozuk: %s (%v); yeniden indirilecek", pr.f.Rel, err)
							fetch = append(fetch, pr.f)
							continue
						}
						reused++
						reusedBytes += pr.f.Size
						meter.add(pr.f.Size, pr.f.Rel, i+1)
					}
					toFetch = fetch
					if reused > 0 {
						lg.Info("Önceki yedekten kopyalandı: %d dosya, %s (%s)", reused, humanBytes(reusedBytes), humanDuration(time.Since(started)))
					}
				}
			}
		}

		var res zipResult
		var zerr error
		onBytes := func(off int) func(int64, hostFile, int) {
			return func(n int64, f hostFile, idx int) { meter.add(n, f.Rel, reused+off+idx) }
		}
		if len(toFetch) > 0 && ctx.Err() == nil {
			if fast && helper != nil {
				packStart := time.Now()
				r1, rest, err := helper.PackFiles(ctx, toFetch, sink, 3, onBytes(0), lg)
				res.files, res.bytes = r1.files, r1.bytes
				if err == nil && r1.files > 0 {
					lg.Info("PHP yardımcısıyla indirildi: %d dosya, %s (%s)", r1.files, humanBytes(r1.bytes), humanDuration(time.Since(packStart)))
				}
				switch {
				case err != nil:
					zerr = err
				case len(rest) > 0:
					lg.Info("%d dosya FTP ile indiriliyor (büyük dosyalar ya da PHP'nin okuyamadıkları)", len(rest))
					r2, err := zipFiles(ctx, fs, ftpWorkers, rest, sink, onBytes(r1.files), lg)
					res.files += r2.files
					res.bytes += r2.bytes
					res.skipped = r2.skipped
					zerr = err
				}
			} else {
				res, zerr = zipFiles(ctx, fs, ftpWorkers, toFetch, sink, onBytes(0), lg)
			}
		}
		if zerr == nil && ctx.Err() != nil {
			zerr = context.Cause(ctx)
		}
		src := "ftp:" + h.Host + root
		if fast {
			src = "php:" + h.SiteURL
		}
		switch {
		case zerr != nil && ctx.Err() != nil:
			sink.finish(false, "")
			stopped()
			return out
		case zerr != nil:
			partial := filepath.Join(destRun, fmt.Sprintf("%s_dosyalar_%s_EKSIK.zip", base, stamp))
			if p, size, ferr := sink.finish(false, partial); ferr == nil && p != "" {
				addOut(p, size, src)
				lg.Error("Tamamlanamayan arşiv %s adıyla bırakıldı (%d dosya)", filepath.Base(p), reused+res.files)
			}
			problems = append(problems, "Dosya yedeği tamamlanamadı: "+zerr.Error())
			lg.Error("Dosya yedeği tamamlanamadı: %s", zerr.Error())
		default:
			p, size, ferr := sink.finish(true, "")
			if ferr != nil {
				problems = append(problems, "Arşiv kapatılamadı: "+ferr.Error())
				lg.Error("Arşiv kapatılamadı: %v", ferr)
				break
			}
			addOut(p, size, src)
			el := time.Since(started)
			how := fmt.Sprintf("%d indirildi", res.files)
			if reused > 0 {
				how = fmt.Sprintf("%d önceki yedekten, %d indirildi", reused, res.files)
			}
			speed := ""
			if el > time.Second && res.bytes > 0 {
				speed = ", indirme " + humanBytes(int64(float64(res.bytes)/el.Seconds())) + "/sn"
			}
			lg.Info("Dosya arşivi hazır: %s — %d dosya (%s), %s → zip %s (%s%s)", filepath.Base(p), reused+res.files, how,
				humanBytes(reusedBytes+res.bytes), humanBytes(size), humanDuration(el), speed)
		}
		if len(res.skipped) > 0 {
			notes = append(notes, fmt.Sprintf("%d dosya okunamadığı için atlandı", len(res.skipped)))
		}
	}

	// 4) Databases: each into its own zip (<db>.sql inside).
	if dbs := selectedDBs(h, job.HostingDBs); len(dbs) > 0 && ctx.Err() == nil {
		ar.setPhase("database")
		names := make([]string, len(dbs))
		for i, d := range dbs {
			names[i] = d.Name
		}
		lg.Info("Veritabanı yedeği (%s): %s", dbMethodName(h.DBMethod), strings.Join(names, ", "))
		var dumper dbDumper
		var err error
		if h.DBMethod == "php" {
			if hp := useHelper(); hp != nil {
				dumper = hp
			} else {
				err = errors.New("PHP yardımcısı çalıştırılamadı (yukarıdaki satıra bakın)")
			}
		} else {
			dumper, err = newDumper(ctx, h, fs, version, lg)
		}
		if err != nil {
			if stopped() {
				return out
			}
			problems = append(problems, "Veritabanı yedeği başlatılamadı: "+err.Error())
			lg.Error("Veritabanı yedeği başlatılamadı: %s", err.Error())
		} else {
			for i, db := range dbs {
				if ctx.Err() != nil {
					break
				}
				ar.update(func(_ *RunRecord, p *Progress) {
					p.File, p.FileIndex, p.FileCount, p.BytesDone, p.BytesTotal, p.Speed = db.Name, i+1, len(dbs), 0, 0, 0
				})
				if free, err := freeBytes(destRun); err == nil && free < reserve {
					problems = append(problems, db.Name+": NAS'ta yer yok")
					lg.Error("%s atlandı: NAS'ta yeterli boş alan yok", db.Name)
					continue
				}
				level := job.ZipLevel
				if level == "store" {
					level = "fast" // SQL text shrinks 5-10x even at the fastest level
				}
				zipPath := filepath.Join(destRun, fmt.Sprintf("%s_db_%s_%s.zip", base, fileSafe(db.Name), stamp))
				sink, err := newZipSink(zipPath, level, owner)
				if err != nil {
					problems = append(problems, db.Name+": arşiv oluşturulamadı")
					lg.Error("%s: arşiv oluşturulamadı: %v", db.Name, err)
					continue
				}
				started := time.Now()
				lg.Info("%s dökülüyor...", db.Name)
				meter := newSpeedMeter(ar)
				zw, err := sink.zw.CreateHeader(sink.header(db.Name+".sql", time.Now()))
				var sqlBytes int64
				if err == nil {
					err = dumper.Dump(ctx, db, &countWriter{w: zw, fn: func(n int64) { sqlBytes += n; meter.add(n, "", 0) }})
				}
				if err != nil {
					sink.finish(false, "")
					if ctx.Err() != nil {
						break
					}
					problems = append(problems, db.Name+": "+err.Error())
					lg.Error("%s yedeklenemedi: %s", db.Name, err.Error())
					continue
				}
				p, size, ferr := sink.finish(true, "")
				if ferr != nil {
					problems = append(problems, db.Name+": arşiv kapatılamadı")
					lg.Error("%s: arşiv kapatılamadı: %v", db.Name, ferr)
					continue
				}
				addOut(p, size, dbMethodName(h.DBMethod)+":"+db.Name)
				lg.Info("Veritabanı yedeklendi: %s — SQL %s → zip %s (%s)", filepath.Base(p), humanBytes(sqlBytes), humanBytes(size), humanDuration(time.Since(started)))
			}
			ar.setPhase("cleanup")
			if h.DBMethod != "php" {
				dumper.Close() // the PHP helper is removed when the run ends
			}
		}
	}
	if stopped() {
		return out
	}

	// 5) Result and retention.
	if len(problems) > 0 {
		out.status = "failed"
		out.err = strings.Join(problems, "; ")
		return out
	}
	out.status = "success"
	if len(notes) > 0 {
		out.err = "Uyarı: " + strings.Join(notes, "; ")
		lg.Error("%s", out.err)
	}
	if job.KeepRuns > 0 && job.DestDir != "" {
		if job.DatedFolder {
			if removed := pruneDatedFolders(job.DestDir, job.KeepRuns, lg); removed > 0 {
				lg.Info("Eski klasörler temizlendi: %d", removed)
			}
		} else {
			prefixes := []string{base + "_dosyalar_"}
			for _, d := range h.Databases {
				prefixes = append(prefixes, base+"_db_"+fileSafe(d.Name)+"_")
			}
			if removed := pruneStampedZips(job.DestDir, prefixes, job.KeepRuns, lg); removed > 0 {
				lg.Info("Eski yedekler temizlendi: %d dosya", removed)
			}
		}
	}
	return out
}

var stampedZipRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}(_EKSIK)?\.zip$`)

// pruneStampedZips keeps the newest `keep` archives per prefix (when the
// job writes into one folder instead of dated folders).
func pruneStampedZips(dir string, prefixes []string, keep int, lg *runLog) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, pre := range prefixes {
		var names []string
		for _, e := range ents {
			n := e.Name()
			if !e.IsDir() && strings.HasPrefix(n, pre) && stampedZipRe.MatchString(strings.TrimPrefix(n, pre)) {
				names = append(names, n)
			}
		}
		sort.Strings(names) // the stamp sorts chronologically
		for len(names) > keep {
			p := filepath.Join(dir, names[0])
			names = names[1:]
			if err := os.Remove(p); err != nil {
				lg.Error("Eski yedek silinemedi: %s (%v)", p, err)
				continue
			}
			lg.Info("Eski yedek silindi: %s", filepath.Base(p))
			removed++
		}
	}
	return removed
}
