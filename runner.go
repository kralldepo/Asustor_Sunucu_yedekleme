package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var (
	errCancelUser     = errors.New("kullanıcı tarafından durduruldu")
	errCancelShutdown = errors.New("uygulama kapatılırken durduruldu")
	errAlreadyRunning = errors.New("görev zaten çalışıyor")
	errClosing        = errors.New("uygulama kapanıyor")
)

const (
	maxFilesPerRun = 200000
	markerPrefix   = "NAS_FETCH:"
	logMaxBytes    = 20 << 20
)

type Progress struct {
	Phase      string  `json:"phase"` // queued | connecting | running | collecting | downloading | cleanup | done
	File       string  `json:"file,omitempty"`
	FileIndex  int     `json:"fileIndex,omitempty"`
	FileCount  int     `json:"fileCount,omitempty"`
	BytesDone  int64   `json:"bytesDone"`
	BytesTotal int64   `json:"bytesTotal"`
	Speed      float64 `json:"speed"`
}

type activeRun struct {
	mu       sync.Mutex
	rec      RunRecord
	progress Progress
	cancel   context.CancelCauseFunc
	log      *runLog
}

func (a *activeRun) snapshot() (RunRecord, Progress) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rec.clone(), a.progress
}

func (a *activeRun) update(fn func(r *RunRecord, p *Progress)) {
	a.mu.Lock()
	fn(&a.rec, &a.progress)
	a.mu.Unlock()
}

func (a *activeRun) setPhase(phase string) {
	a.update(func(_ *RunRecord, p *Progress) {
		p.Phase = phase
		if phase != "downloading" {
			p.File, p.Speed = "", 0
		}
	})
}

// Engine executes jobs.
type Engine struct {
	store   *Store
	hist    *History
	notify  *Notifier
	appKey  *AppKey
	dataDir string
	roots   []string
	log     *log.Logger

	mu      sync.Mutex
	cond    *sync.Cond
	running int
	active  map[string]*activeRun // runID -> run
	jobRun  map[string]string     // jobID -> runID
	closing bool
	wg      sync.WaitGroup
}

func NewEngine(store *Store, hist *History, notify *Notifier, appKey *AppKey, dataDir string, roots []string, lg *log.Logger) *Engine {
	e := &Engine{
		store: store, hist: hist, notify: notify, appKey: appKey, dataDir: dataDir, roots: roots, log: lg,
		active: map[string]*activeRun{}, jobRun: map[string]string{},
	}
	e.cond = sync.NewCond(&e.mu)
	store.OnChange(func() {
		e.mu.Lock()
		e.cond.Broadcast()
		e.mu.Unlock()
	})
	return e
}

// Trigger starts a job asynchronously and returns the run ID.
func (e *Engine) Trigger(jobID, trigger string) (string, error) {
	job, ok := e.store.Job(jobID)
	if !ok {
		return "", errNotFound
	}
	srv, ok := e.jobTarget(job)
	if !ok {
		return "", verr("Görevin sunucusu veya hostingi bulunamadı")
	}
	e.mu.Lock()
	if e.closing {
		e.mu.Unlock()
		return "", errClosing
	}
	if rid, busy := e.jobRun[jobID]; busy {
		e.mu.Unlock()
		if trigger == "schedule" {
			now := time.Now()
			_ = e.hist.Add(RunRecord{
				ID: newRunID(), JobID: job.ID, JobName: job.Name, ServerID: srv.ID, ServerName: srv.Name,
				Trigger: trigger, Status: "skipped", Start: now, End: &now,
				Error: "Önceki çalıştırma hâlâ sürdüğü için bu zamanlama atlandı",
			})
			e.log.Printf("görev atlandı (hâlâ çalışıyor): %s", job.Name)
		}
		return rid, errAlreadyRunning
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	ar := &activeRun{
		rec: RunRecord{
			ID: newRunID(), JobID: job.ID, JobName: job.Name, ServerID: srv.ID, ServerName: srv.Name,
			Trigger: trigger, Status: "queued", Start: time.Now(),
		},
		progress: Progress{Phase: "queued"},
		cancel:   cancel,
	}
	e.active[ar.rec.ID] = ar
	e.jobRun[jobID] = ar.rec.ID
	e.wg.Add(1)
	e.mu.Unlock()
	e.log.Printf("görev başlatıldı: %s (%s, %s)", job.Name, trigger, ar.rec.ID)
	go e.execute(ctx, ar, job, srv)
	return ar.rec.ID, nil
}

func (e *Engine) Cancel(runID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	ar, ok := e.active[runID]
	if !ok {
		return errNotFound
	}
	ar.cancel(errCancelUser)
	e.cond.Broadcast()
	return nil
}

type ActiveInfo struct {
	Run      RunRecord `json:"run"`
	Progress Progress  `json:"progress"`
}

func (e *Engine) Active() []ActiveInfo {
	e.mu.Lock()
	runs := make([]*activeRun, 0, len(e.active))
	for _, ar := range e.active {
		runs = append(runs, ar)
	}
	e.mu.Unlock()
	out := make([]ActiveInfo, 0, len(runs))
	for _, ar := range runs {
		r, p := ar.snapshot()
		out = append(out, ActiveInfo{Run: r, Progress: p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Run.Start.Before(out[j].Run.Start) })
	return out
}

func (e *Engine) ActiveRun(runID string) (RunRecord, Progress, bool) {
	e.mu.Lock()
	ar, ok := e.active[runID]
	e.mu.Unlock()
	if !ok {
		return RunRecord{}, Progress{}, false
	}
	r, p := ar.snapshot()
	return r, p, true
}

func (e *Engine) RunningJobs() map[string]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]string, len(e.jobRun))
	for k, v := range e.jobRun {
		out[k] = v
	}
	return out
}

// RunningInfo is a light view of a job's active run for the job list
// (no file list, so polling it stays cheap during big downloads).
type RunningInfo struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	Start    time.Time `json:"start"`
	Progress Progress  `json:"progress"`
}

// RunningByJob returns the active run of each running or queued job.
func (e *Engine) RunningByJob() map[string]RunningInfo {
	e.mu.Lock()
	runs := make(map[string]*activeRun, len(e.jobRun))
	for jobID, runID := range e.jobRun {
		if ar, ok := e.active[runID]; ok {
			runs[jobID] = ar
		}
	}
	e.mu.Unlock()
	out := make(map[string]RunningInfo, len(runs))
	for jobID, ar := range runs {
		ar.mu.Lock()
		out[jobID] = RunningInfo{ID: ar.rec.ID, Status: ar.rec.Status, Start: ar.rec.Start, Progress: ar.progress}
		ar.mu.Unlock()
	}
	return out
}

func (e *Engine) Shutdown(timeout time.Duration) {
	e.mu.Lock()
	e.closing = true
	for _, ar := range e.active {
		ar.cancel(errCancelShutdown)
	}
	e.cond.Broadcast()
	e.mu.Unlock()
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
		e.log.Printf("kapanış: bazı görevler zamanında durmadı")
	}
}

func (e *Engine) acquire(ctx context.Context) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for ctx.Err() == nil && e.running >= e.store.Settings().MaxConcurrent {
		e.cond.Wait()
	}
	if ctx.Err() != nil {
		return false
	}
	e.running++
	return true
}

func (e *Engine) release() {
	e.mu.Lock()
	e.running--
	e.cond.Broadcast()
	e.mu.Unlock()
}

type runOutcome struct {
	status   string
	err      string
	exitCode *int
	files    []FileRecord
	bytes    int64
	destPath string
	skipped  int
}

func (e *Engine) execute(ctx context.Context, ar *activeRun, job Job, srv Server) {
	defer e.wg.Done()
	defer func() {
		e.mu.Lock()
		delete(e.active, ar.rec.ID)
		if e.jobRun[job.ID] == ar.rec.ID {
			delete(e.jobRun, job.ID)
		}
		e.cond.Broadcast()
		e.mu.Unlock()
		ar.cancel(nil)
	}()
	defer func() {
		if r := recover(); r != nil {
			e.log.Printf("PANIC görev %s: %v", job.Name, r)
			e.finalize(ar, job, srv, runOutcome{status: "failed", err: fmt.Sprintf("iç hata: %v", r)})
		}
	}()

	loc := e.store.Settings().Location()
	lw, err := newRunLog(e.hist.LogPath(ar.rec.ID), loc)
	if err != nil {
		e.log.Printf("log dosyası açılamadı: %v", err)
		lw = newDiscardRunLog(loc)
	}
	ar.log = lw
	defer lw.Close()

	if !e.acquire(ctx) {
		lw.Error("Sırada beklerken durduruldu")
		e.finalize(ar, job, srv, runOutcome{status: "cancelled", err: causeText(ctx)})
		return
	}
	defer e.release()

	ar.update(func(r *RunRecord, p *Progress) {
		r.Status = "running"
		r.Start = time.Now()
		p.Phase = "connecting"
	})
	var out runOutcome
	if job.Kind == "hosting" {
		out = e.runHostingJob(ctx, ar, job)
	} else {
		out = e.runJob(ctx, ar, job, srv)
	}
	e.finalize(ar, job, srv, out)
}

// jobTarget is the server a job runs on, or its hosting in server form
// (for run records and notifications).
func (e *Engine) jobTarget(job Job) (Server, bool) {
	if job.Kind == "hosting" {
		h, ok := e.store.Hosting(job.HostingID)
		if !ok {
			return Server{}, false
		}
		return h.asServer(), true
	}
	return e.store.Server(job.ServerID)
}

func causeText(ctx context.Context) string {
	if c := context.Cause(ctx); c != nil {
		return c.Error()
	}
	return "iptal edildi"
}

func isUserOrShutdown(ctx context.Context) bool {
	c := context.Cause(ctx)
	return errors.Is(c, errCancelUser) || errors.Is(c, errCancelShutdown)
}

func (e *Engine) runJob(ctx context.Context, ar *activeRun, job Job, srv Server) (out runOutcome) {
	lg := ar.log
	settings := e.store.Settings()
	loc := settings.Location()
	runID := ar.rec.ID
	lg.Info("Görev: %s  |  Sunucu: %s (%s@%s:%d)  |  Tetik: %s", job.Name, srv.Name, srv.User, srv.Host, srv.Port, triggerText(ar.rec.Trigger))

	fail := func(format string, a ...any) runOutcome {
		out.status = "failed"
		out.err = fmt.Sprintf(format, a...)
		if ctx.Err() != nil && isUserOrShutdown(ctx) {
			out.status = "cancelled"
			out.err = causeText(ctx)
		}
		lg.Error("%s", out.err)
		return out
	}

	// 1) Connect (with retries for transient errors)
	var client *ssh.Client
	for attempt := 0; ; attempt++ {
		ar.setPhase("connecting")
		if attempt == 0 {
			lg.Info("Bağlanılıyor...")
		} else {
			lg.Info("Bağlanılıyor (deneme %d/%d)...", attempt+1, job.Retries+1)
		}
		c, hk, err := dialSSH(ctx, DialOptions{Server: srv, AppKey: e.appKey})
		if err == nil {
			client = c
			if hk != nil && hk.New {
				if serr := e.store.SetHostKey(srv.ID, hk.Line); serr == nil {
					lg.Info("Sunucu anahtarı ilk bağlantıda kaydedildi: %s", hk.Fingerprint)
				}
			}
			break
		}
		if ctx.Err() != nil {
			return fail("%s", causeText(ctx))
		}
		if isPermanentDialError(err) || attempt >= job.Retries {
			return fail("Bağlantı kurulamadı: %s", friendlyError(err))
		}
		wait := time.Duration(attempt+1) * 30 * time.Second
		lg.Error("Bağlantı hatası: %s — %s sonra tekrar denenecek", friendlyError(err), humanDuration(wait))
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return fail("%s", causeText(ctx))
		}
	}
	defer client.Close()
	stopKA := startKeepalive(client, 30*time.Second)
	defer stopKA()
	lg.Info("Bağlandı (%s)", strings.TrimSpace(string(client.ServerVersion())))

	needSFTP := job.ScriptMode == "inline" || job.CollectOutputDir || len(job.Patterns) > 0 || job.UseMarkers
	var sc *sftp.Client
	if needSFTP {
		var err error
		sc, err = sftp.NewClient(client, sftp.MaxConcurrentRequestsPerFile(64))
		if err != nil {
			return fail("SFTP başlatılamadı: %s", friendlyError(err))
		}
		defer sc.Close()
	}

	// 2) Prepare remote temp dir and read the server clock.
	prepStart := time.Now()
	tmpDir, serverStart, stale, err := prepareRemote(ctx, client, job.RemoteTmp, job.ScriptMode != "none")
	if err != nil {
		return fail("Sunucuda hazırlık yapılamadı: %s", friendlyError(err))
	}
	for _, d := range stale {
		lg.Info("Önceki bir çalıştırmadan kalan eski geçici klasör silindi: %s", d)
	}
	if tmpDir != "" {
		// Runs after the downloads (success, failure or stop): the whole
		// temp dir with $OUTPUT_DIR is removed from the server.
		defer cleanupRemote(client, tmpDir, lg)
	}
	serverNow := func() time.Time { return serverStart.Add(time.Since(prepStart)) }

	// 3) Run the script.
	var markers []string
	scriptFailed := false
	if job.ScriptMode != "none" {
		ar.setPhase("running")
		res := e.runScript(ctx, ar, client, sc, job, tmpDir, runID)
		out.exitCode = res.exitCode
		markers = res.markers
		switch {
		case ctx.Err() != nil && isUserOrShutdown(ctx):
			out.status = "cancelled"
			out.err = causeText(ctx)
			lg.Error("Script durduruldu: %s", out.err)
			return out
		case res.timedOut:
			out.status = "timeout"
			out.err = fmt.Sprintf("Script %d dakika içinde bitmedi ve durduruldu", job.TimeoutMin)
			lg.Error("%s", out.err)
			scriptFailed = true
		case res.err != nil:
			out.status = "failed"
			out.err = "Script çalıştırılamadı: " + friendlyError(res.err)
			lg.Error("%s", out.err)
			scriptFailed = true
		case res.exitCode != nil && *res.exitCode != 0:
			out.status = "failed"
			out.err = fmt.Sprintf("Script hata koduyla bitti (çıkış kodu %d)", *res.exitCode)
			lg.Error("%s", out.err)
			scriptFailed = true
		default:
			lg.Info("Script başarıyla bitti (çıkış kodu 0)")
		}
		if scriptFailed && !job.DownloadOnFail {
			return out
		}
		if scriptFailed {
			lg.Info("'Hata olsa da indir' seçili, dosyalar toplanıyor")
		}
	}

	// 4) Collect & download files.
	if needSFTP && (job.CollectOutputDir || len(job.Patterns) > 0 || len(markers) > 0) {
		ar.setPhase("collecting")
		var idx *downloadIndex
		if job.SkipDownloaded {
			idx = loadIndex(e.dataDir, job.ID)
		}
		files, skipped, err := collectFiles(ctx, client, sc, job, tmpDir, serverStart, serverNow(), markers, idx, lg)
		out.skipped = skipped
		if err != nil {
			if out.status == "" {
				return fail("Dosyalar listelenemedi: %s", friendlyError(err))
			}
			lg.Error("Dosyalar listelenemedi: %s", friendlyError(err))
			return out
		}
		if skipped > 0 {
			lg.Info("%d dosya daha önce indirildiği için atlandı", skipped)
		}
		destRun := job.DestDir
		if job.DatedFolder {
			destRun = filepath.Join(job.DestDir, ar.rec.Start.In(loc).Format("2006-01-02_15-04-05"))
		}
		if job.SkipDownloaded && len(files) > 0 {
			var same []remoteFile
			files, same = splitExistingLocal(files, destRun)
			if len(same) > 0 {
				out.skipped += len(same)
				lg.Info("%d dosya NAS'ta aynı boyut ve tarihle zaten var, atlandı", len(same))
				if idx != nil {
					for _, f := range same {
						idx.Put(f.Remote, f.Size, f.MTime)
					}
					if serr := idx.Save(); serr != nil {
						lg.Error("İndirme kaydı yazılamadı: %v", serr)
					}
				}
			}
		}
		if len(files) == 0 {
			lg.Info("İndirilecek yeni dosya yok")
		} else {
			var total int64
			for _, f := range files {
				total += f.Size
			}
			lg.Info("İndirilecek: %d dosya, toplam %s", len(files), humanBytes(total))
			out.destPath = destRun
			ar.setPhase("downloading")
			recs, n, derr := e.downloadAll(ctx, ar, sc, files, destRun, settings.MinFreeGB, lg)
			out.files, out.bytes = recs, n
			if idx != nil && len(recs) > 0 {
				byRemote := map[string]remoteFile{}
				for _, f := range files {
					byRemote[f.Remote] = f
				}
				for _, r := range recs {
					if f, ok := byRemote[r.Remote]; ok {
						idx.Put(f.Remote, f.Size, f.MTime)
					}
				}
				if serr := idx.Save(); serr != nil {
					lg.Error("İndirme kaydı yazılamadı: %v", serr)
				}
			}
			if derr != nil {
				if ctx.Err() != nil && isUserOrShutdown(ctx) {
					out.status = "cancelled"
					out.err = causeText(ctx)
					lg.Error("İndirme durduruldu: %s", out.err)
					return out
				}
				if out.status == "" {
					out.status = "failed"
					out.err = "İndirme hatası: " + friendlyError(derr)
				} else {
					out.err += "; indirme hatası: " + friendlyError(derr)
				}
				lg.Error("İndirme hatası: %s", friendlyError(derr))
				return out
			}
			lg.Info("İndirme tamamlandı: %d dosya, %s → %s", len(recs), humanBytes(n), destRun)

			if job.DeleteRemote && !scriptFailed {
				ar.setPhase("cleanup")
				for _, f := range files {
					if f.Source == "output" {
						continue
					}
					if err := sc.Remove(f.Remote); err != nil {
						lg.Error("Sunucudan silinemedi: %s (%v)", f.Remote, err)
					} else {
						lg.Info("Sunucudan silindi: %s", f.Remote)
					}
				}
			}
		}
	}

	if out.status == "" {
		out.status = "success"
		if job.DatedFolder && job.KeepRuns > 0 && job.DestDir != "" {
			if removed := pruneDatedFolders(job.DestDir, job.KeepRuns, lg); removed > 0 {
				lg.Info("Eski klasörler temizlendi: %d", removed)
			}
		}
	}
	return out
}

func triggerText(t string) string {
	if t == "manual" {
		return "elle"
	}
	return "zamanlanmış"
}

// prepareRemote creates a private temp dir (with an "out" subdir) on the
// server and returns it together with the server's current time. Temp dirs
// older than 8 days (left behind when a connection dropped before cleanup)
// are removed first; 8 days is longer than the maximum job timeout.
func prepareRemote(ctx context.Context, client *ssh.Client, base string, withTmp bool) (string, time.Time, []string, error) {
	var script string
	if withTmp {
		script = `umask 077
b=` + shQuote(base) + `
[ -n "$b" ] || b="${TMPDIR:-/tmp}"
for o in "$b"/remoterunner.*; do
	[ -d "$o" ] || continue
	if [ -n "$(find "$o" -maxdepth 0 -mmin +11520 2>/dev/null)" ]; then
		rm -rf -- "$o" && echo "ESKI $o"
	fi
done
d=$(mktemp -d "$b/remoterunner.XXXXXX") || exit 3
mkdir "$d/out" || exit 4
echo "DIR $d"
date +%s`
	} else {
		script = `date +%s`
	}
	stdout, stderr, code, err := runShort(ctx, client, "sh -c "+shQuote(script), nil, 60*time.Second)
	if err != nil {
		return "", time.Time{}, nil, err
	}
	if code != 0 {
		return "", time.Time{}, nil, fmt.Errorf("geçici klasör oluşturulamadı (kod %d): %s", code, strings.TrimSpace(stderr))
	}
	return parsePrepareOutput(stdout, withTmp)
}

func parsePrepareOutput(stdout string, withTmp bool) (string, time.Time, []string, error) {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(stdout, "\r", "")), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	epoch, perr := strconv.ParseInt(last, 10, 64)
	if perr != nil {
		return "", time.Time{}, nil, fmt.Errorf("sunucu saati okunamadı: %q", last)
	}
	dir := ""
	var stale []string
	for _, l := range lines[:len(lines)-1] {
		switch {
		case strings.HasPrefix(l, "DIR "):
			dir = strings.TrimPrefix(l, "DIR ")
		case strings.HasPrefix(l, "ESKI "):
			stale = append(stale, strings.TrimPrefix(l, "ESKI "))
		}
	}
	if withTmp && !tmpDirRe.MatchString(dir) {
		return "", time.Time{}, nil, fmt.Errorf("geçici klasör yolu beklenmedik: %q", stdout)
	}
	return dir, time.Unix(epoch, 0), stale, nil
}

var tmpDirRe = regexp.MustCompile(`^/[^\x00\n]*/remoterunner\.[A-Za-z0-9._-]{4,}$`)

// cleanupRemote deletes the run's temp dir (and every file in $OUTPUT_DIR)
// from the server and reports it in the run log.
func cleanupRemote(client *ssh.Client, dir string, lg *runLog) {
	if !tmpDirRe.MatchString(dir) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	q := shQuote(dir)
	script := `kb=$(du -sk -- ` + q + ` 2>/dev/null | cut -f1)
rm -rf -- ` + q + `
if [ -e ` + q + ` ]; then echo KALDI; else echo "SILINDI ${kb:-0}"; fi`
	out, stderr, _, err := runShort(ctx, client, "sh -c "+shQuote(script), nil, 2*time.Minute)
	res := strings.Fields(strings.TrimSpace(out))
	if err != nil || len(res) == 0 || res[0] != "SILINDI" {
		lg.Error("Sunucudaki geçici klasör silinemedi: %s %v %s (8 gün sonra bir sonraki çalıştırmada silinecek)", dir, err, strings.TrimSpace(stderr))
		return
	}
	freed := ""
	if len(res) > 1 {
		if kb, perr := strconv.ParseInt(res[1], 10, 64); perr == nil && kb > 0 {
			freed = ", " + humanBytes(kb*1024) + " boşaldı"
		}
	}
	lg.Info("Sunucudaki geçici dosyalar silindi: %s%s", dir, freed)
}

type scriptResult struct {
	exitCode *int
	markers  []string
	err      error
	timedOut bool
}

func (e *Engine) runScript(ctx context.Context, ar *activeRun, client *ssh.Client, sc *sftp.Client, job Job, tmpDir, runID string) (res scriptResult) {
	lg := ar.log
	var cmdLine string
	switch job.ScriptMode {
	case "inline":
		p := tmpDir + "/script"
		f, err := sc.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
		if err != nil {
			res.err = fmt.Errorf("script sunucuya yüklenemedi: %w", err)
			return
		}
		if _, err := f.Write([]byte(job.ScriptBody)); err != nil {
			f.Close()
			res.err = fmt.Errorf("script sunucuya yüklenemedi: %w", err)
			return
		}
		f.Close()
		if err := sc.Chmod(p, 0o700); err != nil {
			res.err = fmt.Errorf("script izinleri ayarlanamadı: %w", err)
			return
		}
		interp := interpreters[job.Interpreter]
		if interp == "" {
			cmdLine = shQuote(p)
		} else {
			cmdLine = interp + " " + shQuote(p)
		}
		if job.Args != "" {
			cmdLine += " " + job.Args
		}
		lg.Info("Script yüklendi (%s), çalıştırılıyor: %s", humanBytes(int64(len(job.ScriptBody))), describeInterpreter(job.Interpreter))
	case "command":
		cmdLine = job.Command
		lg.Info("Komut çalıştırılıyor: %s", job.Command)
	}

	var b strings.Builder
	if job.WorkDir != "" {
		b.WriteString("cd " + shQuote(job.WorkDir) + " || { echo 'Çalışma dizinine geçilemedi: '" + shQuote(job.WorkDir) + " >&2; exit 97; }\n")
	}
	b.WriteString("OUTPUT_DIR=" + shQuote(tmpDir+"/out") + "; RR_TMP_DIR=" + shQuote(tmpDir) + "; RR_JOB_NAME=" + shQuote(job.Name) + "; RR_RUN_ID=" + shQuote(runID) + "\n")
	b.WriteString("export OUTPUT_DIR RR_TMP_DIR RR_JOB_NAME RR_RUN_ID\n")
	b.WriteString("echo $$ > \"$RR_TMP_DIR/pid\"\n")
	b.WriteString(cmdLine + "\n")
	full := "sh -c " + shQuote(b.String())

	sess, err := client.NewSession()
	if err != nil {
		res.err = err
		return
	}
	defer sess.Close()

	var mmu sync.Mutex
	var collected []string
	defer func() {
		mmu.Lock()
		res.markers = append([]string(nil), collected...)
		mmu.Unlock()
	}()
	outW := &lineWriter{l: lg, stream: "out", onLine: func(line string) {
		if job.UseMarkers && strings.HasPrefix(line, markerPrefix) {
			p := strings.TrimSpace(strings.TrimPrefix(line, markerPrefix))
			if p != "" {
				mmu.Lock()
				collected = append(collected, p)
				mmu.Unlock()
			}
		}
	}}
	errW := &lineWriter{l: lg, stream: "err"}
	sess.Stdout = outW
	sess.Stderr = errW
	start := time.Now()
	if err := sess.Start(full); err != nil {
		res.err = err
		return
	}
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()
	var timeoutC <-chan time.Time
	if job.TimeoutMin > 0 {
		t := time.NewTimer(time.Duration(job.TimeoutMin) * time.Minute)
		defer t.Stop()
		timeoutC = t.C
	}
	stopRemote := func(reason string) {
		lg.Error("Script durduruluyor (%s)...", reason)
		_ = sess.Signal(ssh.SIGTERM)
		killRemote(client, tmpDir, lg)
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
		sess.Close()
	}
	select {
	case err = <-done:
	case <-ctx.Done():
		stopRemote(causeText(ctx))
		err = context.Cause(ctx)
	case <-timeoutC:
		stopRemote("zaman aşımı")
		res.timedOut = true
		err = nil
	}
	outW.Flush()
	errW.Flush()
	lg.Info("Script süresi: %s", humanDuration(time.Since(start)))
	if res.timedOut {
		return
	}
	if err != nil {
		var ee *ssh.ExitError
		var em *ssh.ExitMissingError
		switch {
		case errors.As(err, &ee):
			code := ee.ExitStatus()
			res.exitCode = &code
			if ee.Signal() != "" {
				lg.Error("Script sinyal ile sonlandı: %s", ee.Signal())
			}
		case errors.As(err, &em):
			res.err = errors.New("bağlantı koptu, scriptin çıkış durumu alınamadı")
		default:
			res.err = err
		}
		return
	}
	zero := 0
	res.exitCode = &zero
	return
}

func describeInterpreter(i string) string {
	if i == "direct" {
		return "doğrudan (shebang)"
	}
	return i
}

// killRemote terminates the script's process group on the server.
func killRemote(client *ssh.Client, tmpDir string, lg *runLog) {
	if !tmpDirRe.MatchString(tmpDir) {
		return
	}
	script := `p=$(cat ` + shQuote(tmpDir+"/pid") + ` 2>/dev/null)
[ -n "$p" ] || exit 0
g=$(ps -o pgid= -p "$p" 2>/dev/null | tr -d ' ')
case "$g" in ''|0|1|*[!0-9]*) g= ;; esac
[ -n "$g" ] && kill -TERM -"$g" 2>/dev/null
kill -TERM "$p" 2>/dev/null
i=0
while [ $i -lt 10 ] && kill -0 "$p" 2>/dev/null; do sleep 1; i=$((i+1)); done
if kill -0 "$p" 2>/dev/null; then [ -n "$g" ] && kill -KILL -"$g" 2>/dev/null; kill -KILL "$p" 2>/dev/null; fi
exit 0`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, _, _, err := runShort(ctx, client, "sh -c "+shQuote(script), nil, 30*time.Second); err != nil {
		lg.Error("Sunucudaki işlem sonlandırılamadı: %v", err)
	}
}

// ---------------------------------------------------------------------------
// File collection
// ---------------------------------------------------------------------------

type remoteFile struct {
	Remote string
	Rel    string // slash-separated path relative to the run destination
	Size   int64
	MTime  time.Time
	Source string // output | pattern | marker
}

func collectFiles(ctx context.Context, client *ssh.Client, sc *sftp.Client, job Job, tmpDir string, serverStart, serverNow time.Time, markers []string, idx *downloadIndex, lg *runLog) ([]remoteFile, int, error) {
	var files []remoteFile
	seen := map[string]bool{}
	skipped := 0
	add := func(f remoteFile) error {
		if seen[f.Remote] {
			return nil
		}
		seen[f.Remote] = true
		files = append(files, f)
		if len(files) > maxFilesPerRun {
			return fmt.Errorf("çok fazla dosya eşleşti (%d üzeri); desenleri daraltın", maxFilesPerRun)
		}
		return nil
	}
	keep := func(size int64, mt time.Time, remote string) bool {
		switch job.FileFilter {
		case "run":
			if mt.Before(serverStart.Add(-2 * time.Second)) {
				return false
			}
		case "hours":
			if mt.Before(serverNow.Add(-time.Duration(job.FilterHours) * time.Hour)) {
				return false
			}
		}
		if idx != nil && idx.Has(remote, size, mt) {
			skipped++
			return false
		}
		return true
	}

	// a) $OUTPUT_DIR
	if job.CollectOutputDir && tmpDir != "" {
		outDir := tmpDir + "/out"
		err := walkRemote(ctx, sc, outDir, func(p string, size int64, mt time.Time) error {
			rel := strings.TrimPrefix(p, outDir+"/")
			return add(remoteFile{Remote: p, Rel: rel, Size: size, MTime: mt, Source: "output"})
		})
		if err != nil {
			return nil, skipped, fmt.Errorf("OUTPUT_DIR okunamadı: %w", err)
		}
	}

	resolve := func(p string) string {
		if strings.HasPrefix(p, "/") {
			return p
		}
		if job.WorkDir != "" && strings.HasPrefix(job.WorkDir, "/") {
			return path.Join(job.WorkDir, p)
		}
		return p // relative to the SFTP login directory (home)
	}

	// b) patterns. Plain paths (no wildcards) are listed on the server with
	// GNU find, which pre-filters by time and streams the result: this keeps
	// huge folders (e.g. call recordings) cheap for the NAS. Otherwise SFTP.
	useFind := false
	for _, pat := range job.Patterns {
		if !hasGlobMeta(resolve(pat)) {
			useFind = client != nil && serverHasGNUFind(ctx, client)
			if !useFind {
				lg.Info("Sunucuda GNU find yok; dosyalar SFTP ile listelenecek")
			}
			break
		}
	}
	findMinutes := 0
	switch job.FileFilter {
	case "run":
		findMinutes = int(serverNow.Sub(serverStart.Add(-2*time.Second)).Minutes()) + 2
	case "hours":
		findMinutes = job.FilterHours*60 + 2
	}
	for _, pat := range job.Patterns {
		if ctx.Err() != nil {
			return nil, skipped, context.Cause(ctx)
		}
		full := resolve(pat)
		if useFind && !hasGlobMeta(full) {
			count, listed := 0, 0
			base := path.Base(full)
			warnMsg, err := remoteFind(ctx, client, full, findMinutes, func(p string, size int64, mt time.Time) error {
				listed++
				if !keep(size, mt, p) {
					return nil
				}
				rel := base
				if p != full {
					rel = base + "/" + strings.TrimPrefix(p, full+"/")
				}
				count++
				return add(remoteFile{Remote: p, Rel: rel, Size: size, MTime: mt, Source: "pattern"})
			})
			switch {
			case errors.Is(err, errNoSuchPath):
				lg.Info("Desen hiçbir dosyayla eşleşmedi: %s", pat)
				continue
			case err != nil:
				return nil, skipped, err
			}
			if warnMsg != "" {
				lg.Error("find uyarısı (%s): %s", pat, warnMsg)
			}
			lg.Info("Desen %s: %d dosya seçildi (sunucuda %d aday)", pat, count, listed)
			continue
		}
		matches, err := sc.Glob(full)
		if err != nil {
			lg.Error("Desen hatalı: %s (%v)", pat, err)
			continue
		}
		if len(matches) == 0 {
			lg.Info("Desen hiçbir dosyayla eşleşmedi: %s", pat)
			continue
		}
		count := 0
		for _, m := range matches {
			st, err := sc.Stat(m)
			if err != nil {
				lg.Error("Okunamadı: %s (%v)", m, err)
				continue
			}
			base := path.Base(m)
			if st.IsDir() {
				err := walkRemote(ctx, sc, m, func(p string, size int64, mt time.Time) error {
					if !keep(size, mt, p) {
						return nil
					}
					count++
					return add(remoteFile{Remote: p, Rel: base + "/" + strings.TrimPrefix(p, m+"/"), Size: size, MTime: mt, Source: "pattern"})
				})
				if err != nil {
					return nil, skipped, err
				}
				continue
			}
			if !st.Mode().IsRegular() {
				continue
			}
			if !keep(st.Size(), st.ModTime(), m) {
				continue
			}
			count++
			if err := add(remoteFile{Remote: m, Rel: base, Size: st.Size(), MTime: st.ModTime(), Source: "pattern"}); err != nil {
				return nil, skipped, err
			}
		}
		lg.Info("Desen %s: %d dosya seçildi (%d eşleşme)", pat, count, len(matches))
	}

	// c) NAS_FETCH: markers printed by the script
	for _, mk := range markers {
		full := resolve(mk)
		st, err := sc.Stat(full)
		if err != nil {
			lg.Error("NAS_FETCH dosyası bulunamadı: %s (%v)", mk, err)
			continue
		}
		base := path.Base(full)
		if st.IsDir() {
			err := walkRemote(ctx, sc, full, func(p string, size int64, mt time.Time) error {
				return add(remoteFile{Remote: p, Rel: base + "/" + strings.TrimPrefix(p, full+"/"), Size: size, MTime: mt, Source: "marker"})
			})
			if err != nil {
				return nil, skipped, err
			}
			continue
		}
		if st.Mode().IsRegular() {
			if err := add(remoteFile{Remote: full, Rel: base, Size: st.Size(), MTime: st.ModTime(), Source: "marker"}); err != nil {
				return nil, skipped, err
			}
		}
	}

	// Make relative paths safe and unique.
	used := map[string]bool{}
	out := files[:0]
	for _, f := range files {
		rel, ok := safeRel(f.Rel)
		if !ok {
			lg.Error("Güvenli olmayan dosya adı atlandı: %q", f.Rel)
			continue
		}
		rel = uniqueRel(rel, used)
		used[strings.ToLower(rel)] = true
		f.Rel = rel
		out = append(out, f)
	}
	return out, skipped, nil
}

// walkRemote visits regular files below root (following file symlinks).
func walkRemote(ctx context.Context, sc *sftp.Client, root string, fn func(p string, size int64, mt time.Time) error) error {
	w := sc.Walk(root)
	for w.Step() {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err := w.Err(); err != nil {
			if w.Path() == root {
				return err
			}
			continue
		}
		st := w.Stat()
		p := w.Path()
		if st.Mode()&os.ModeSymlink != 0 {
			t, err := sc.Stat(p)
			if err != nil || !t.Mode().IsRegular() {
				continue
			}
			st = t
		}
		if !st.Mode().IsRegular() {
			continue
		}
		if err := fn(p, st.Size(), st.ModTime()); err != nil {
			return err
		}
	}
	return nil
}

func hasGlobMeta(p string) bool { return strings.ContainsAny(p, `*?[\`) }

var errNoSuchPath = errors.New("yol bulunamadı")

// serverHasGNUFind checks whether `find -printf` works on the server.
func serverHasGNUFind(ctx context.Context, client *ssh.Client) bool {
	_, _, code, err := runShort(ctx, client, "find / -maxdepth 0 -printf ''", nil, 20*time.Second)
	return err == nil && code == 0
}

// remoteFind streams regular files below root (or root itself if it is a
// file) using GNU find. newerMin > 0 limits to files modified in the last
// newerMin minutes. It returns the first stderr line when find reported
// non-fatal problems (e.g. permission denied in a subfolder).
func remoteFind(ctx context.Context, client *ssh.Client, root string, newerMin int, fn func(p string, size int64, mt time.Time) error) (string, error) {
	cmd := "find -H " + shQuote(root) + " -type f"
	if newerMin > 0 {
		cmd += fmt.Sprintf(" -mmin -%d", newerMin)
	}
	cmd += ` -printf '%T@ %s %p\0'`
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return "", err
	}
	var errb limitedBuffer
	errb.max = 16 << 10
	sess.Stderr = &errb
	if err := sess.Start(cmd); err != nil {
		return "", err
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			sess.Close()
		case <-stop:
		}
	}()
	r := bufio.NewReaderSize(stdout, 256<<10)
	listed := 0
	for {
		rec, rerr := r.ReadString(0)
		if len(rec) > 1 && rec[len(rec)-1] == 0 {
			p, size, mt, ok := parseFindRecord(rec[:len(rec)-1])
			if ok {
				listed++
				if err := fn(p, size, mt); err != nil {
					return "", err
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			if ctx.Err() != nil {
				return "", context.Cause(ctx)
			}
			return "", rerr
		}
	}
	werr := sess.Wait()
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	stderr := strings.TrimSpace(errb.String())
	first, _, _ := strings.Cut(stderr, "\n")
	if werr != nil {
		var ee *ssh.ExitError
		if errors.As(werr, &ee) && ee.ExitStatus() == 1 {
			if listed == 0 && strings.Contains(stderr, "No such file") {
				return "", errNoSuchPath
			}
			return first, nil // partial result (e.g. permission denied)
		}
		return "", fmt.Errorf("find başarısız: %v %s", werr, first)
	}
	return "", nil
}

// parseFindRecord parses "<mtime.frac> <size> <path>" produced by find -printf.
func parseFindRecord(rec string) (string, int64, time.Time, bool) {
	ts, rest, ok := strings.Cut(rec, " ")
	if !ok {
		return "", 0, time.Time{}, false
	}
	sz, p, ok := strings.Cut(rest, " ")
	if !ok || p == "" {
		return "", 0, time.Time{}, false
	}
	size, err := strconv.ParseInt(sz, 10, 64)
	if err != nil {
		return "", 0, time.Time{}, false
	}
	secStr, frac, _ := strings.Cut(ts, ".")
	sec, err := strconv.ParseInt(secStr, 10, 64)
	if err != nil {
		return "", 0, time.Time{}, false
	}
	var nsec int64
	if frac != "" {
		if len(frac) > 9 {
			frac = frac[:9]
		}
		frac += strings.Repeat("0", 9-len(frac))
		nsec, _ = strconv.ParseInt(frac, 10, 64)
	}
	return p, size, time.Unix(sec, nsec), true
}

// splitExistingLocal separates files that already exist at their target
// path on the NAS with the same size and modification time.
func splitExistingLocal(files []remoteFile, destRun string) (todo, same []remoteFile) {
	for _, f := range files {
		local := filepath.Join(destRun, filepath.FromSlash(f.Rel))
		if st, err := os.Stat(local); err == nil && st.Mode().IsRegular() && st.Size() == f.Size && st.ModTime().Unix() == f.MTime.Unix() {
			same = append(same, f)
			continue
		}
		todo = append(todo, f)
	}
	return todo, same
}

// safeRel validates a slash separated relative path.
func safeRel(rel string) (string, bool) {
	rel = strings.TrimLeft(rel, "/")
	if rel == "" {
		return "", false
	}
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, "\x00\\") {
			return "", false
		}
		if strings.HasSuffix(p, ".rrpart") {
			return "", false
		}
	}
	return strings.Join(parts, "/"), true
}

func uniqueRel(rel string, used map[string]bool) string {
	if !used[strings.ToLower(rel)] {
		return rel
	}
	dir, file := path.Split(rel)
	ext := path.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	if ext == ".gz" || ext == ".bz2" || ext == ".xz" || ext == ".zst" {
		if e2 := path.Ext(stem); e2 == ".tar" {
			stem = strings.TrimSuffix(stem, e2)
			ext = e2 + ext
		}
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%s (%d)%s", dir, stem, i, ext)
		if !used[strings.ToLower(cand)] {
			return cand
		}
	}
}

// ---------------------------------------------------------------------------
// Downloading
// ---------------------------------------------------------------------------

type ownerInfo struct {
	uid, gid int
	dirMode  os.FileMode
	fileMode os.FileMode
	ok       bool
}

func ownerFor(dest string, roots []string) ownerInfo {
	o := ownerInfo{dirMode: 0o775, fileMode: 0o664}
	sr := shareRoot(dest, roots)
	if sr == "" {
		return o
	}
	st, err := os.Stat(sr)
	if err != nil {
		return o
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		o.uid, o.gid, o.ok = int(sys.Uid), int(sys.Gid), true
	}
	if perm := st.Mode().Perm(); perm&0o700 == 0o700 {
		o.dirMode = perm
		o.fileMode = perm &^ 0o111
	}
	return o
}

func (o ownerInfo) apply(p string, isDir bool) {
	if isDir {
		_ = os.Chmod(p, o.dirMode)
	} else {
		_ = os.Chmod(p, o.fileMode)
	}
	if o.ok {
		_ = os.Lchown(p, o.uid, o.gid)
	}
}

// mkdirAllOwned creates missing directories and applies the share ownership.
func mkdirAllOwned(dir string, o ownerInfo) error {
	if st, err := os.Stat(dir); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("%s bir klasör değil", dir)
		}
		return nil
	}
	parent := filepath.Dir(dir)
	if parent != dir {
		if err := mkdirAllOwned(parent, o); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, o.dirMode); err != nil && !os.IsExist(err) {
		return err
	}
	o.apply(dir, true)
	return nil
}

func nearestExisting(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

func freeBytes(p string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(nearestExisting(p), &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

func totalBytes(p string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(p, &st); err != nil {
		return 0, err
	}
	return uint64(st.Blocks) * uint64(st.Bsize), nil
}

func (e *Engine) downloadAll(ctx context.Context, ar *activeRun, sc *sftp.Client, files []remoteFile, destRun string, minFreeGB float64, lg *runLog) ([]FileRecord, int64, error) {
	var need int64
	for _, f := range files {
		need += f.Size
	}
	if free, err := freeBytes(destRun); err == nil {
		reserve := uint64(minFreeGB * (1 << 30))
		if uint64(need)+reserve > free {
			return nil, 0, fmt.Errorf("NAS'ta yeterli boş alan yok: gerekli %s, boş %s (ayrılan minimum %s)",
				humanBytes(need), humanBytes(int64(free)), humanBytes(int64(reserve)))
		}
	}
	owner := ownerFor(destRun, e.roots)
	if err := mkdirAllOwned(destRun, owner); err != nil {
		return nil, 0, fmt.Errorf("hedef klasör oluşturulamadı: %w", err)
	}
	ar.update(func(_ *RunRecord, p *Progress) {
		p.FileCount = len(files)
		p.BytesTotal = need
		p.BytesDone = 0
	})
	var recs []FileRecord
	var done int64
	for i, f := range files {
		if ctx.Err() != nil {
			return recs, done, context.Cause(ctx)
		}
		local := filepath.Join(destRun, filepath.FromSlash(f.Rel))
		if rel, err := filepath.Rel(destRun, local); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			lg.Error("Güvenli olmayan hedef yolu atlandı: %s", f.Rel)
			continue
		}
		ar.update(func(_ *RunRecord, p *Progress) {
			p.File = f.Rel
			p.FileIndex = i + 1
		})
		if err := mkdirAllOwned(filepath.Dir(local), owner); err != nil {
			return recs, done, fmt.Errorf("klasör oluşturulamadı: %w", err)
		}
		start := time.Now()
		n, err := downloadOne(ctx, sc, f, local, owner, func(delta int64) {
			ar.update(func(_ *RunRecord, p *Progress) { p.BytesDone += delta })
		}, ar)
		if err != nil {
			ar.update(func(_ *RunRecord, p *Progress) { p.BytesDone -= n })
			return recs, done, fmt.Errorf("%s: %w", f.Remote, err)
		}
		done += n
		recs = append(recs, FileRecord{Remote: f.Remote, Local: local, Size: n})
		el := time.Since(start)
		speed := ""
		if el > time.Second {
			speed = fmt.Sprintf(", %s/sn", humanBytes(int64(float64(n)/el.Seconds())))
		}
		lg.Info("İndirildi: %s (%s%s)", f.Rel, humanBytes(n), speed)
	}
	return recs, done, nil
}

type progressWriter struct {
	w       io.Writer
	ctx     context.Context
	onDelta func(int64)
	ar      *activeRun
	n       int64
	lastT   time.Time
	lastN   int64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, context.Cause(p.ctx)
	}
	n, err := p.w.Write(b)
	p.n += int64(n)
	if p.onDelta != nil {
		p.onDelta(int64(n))
	}
	if now := time.Now(); now.Sub(p.lastT) >= time.Second {
		speed := float64(p.n-p.lastN) / now.Sub(p.lastT).Seconds()
		p.ar.update(func(_ *RunRecord, pr *Progress) {
			if pr.Speed == 0 {
				pr.Speed = speed
			} else {
				pr.Speed = 0.6*pr.Speed + 0.4*speed
			}
		})
		p.lastT, p.lastN = now, p.n
	}
	return n, err
}

func downloadOne(ctx context.Context, sc *sftp.Client, f remoteFile, local string, owner ownerInfo, onDelta func(int64), ar *activeRun) (int64, error) {
	rf, err := sc.Open(f.Remote)
	if err != nil {
		return 0, err
	}
	defer rf.Close()
	tmp := local + ".rrpart"
	lf, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	pw := &progressWriter{w: lf, ctx: ctx, onDelta: onDelta, ar: ar, lastT: time.Now()}
	n, err := rf.WriteTo(pw)
	if err == nil {
		err = lf.Sync()
	}
	if cerr := lf.Close(); err == nil {
		err = cerr
	}
	if err == nil && f.Size >= 0 && n != f.Size {
		// The file may have grown/shrunk while we were reading it.
		if st, serr := sc.Stat(f.Remote); serr == nil && st.Size() == n {
			f.MTime = st.ModTime()
		} else {
			err = fmt.Errorf("boyut uyuşmuyor (beklenen %d, indirilen %d); dosya indirme sırasında değişmiş olabilir", f.Size, n)
		}
	}
	if err != nil {
		os.Remove(tmp)
		return n, err
	}
	if err := os.Rename(tmp, local); err != nil {
		os.Remove(tmp)
		return n, err
	}
	owner.apply(local, false)
	if !f.MTime.IsZero() {
		_ = os.Chtimes(local, f.MTime, f.MTime)
	}
	return n, nil
}

var datedFolderRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}$`)

// pruneDatedFolders keeps only the newest `keep` dated run folders.
func pruneDatedFolders(dir string, keep int, lg *runLog) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && datedFolderRe.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return 0
	}
	sort.Strings(names)
	removed := 0
	for _, n := range names[:len(names)-keep] {
		p := filepath.Join(dir, n)
		if err := os.RemoveAll(p); err != nil {
			lg.Error("Eski klasör silinemedi: %s (%v)", p, err)
			continue
		}
		lg.Info("Eski klasör silindi: %s", p)
		removed++
	}
	return removed
}

// ---------------------------------------------------------------------------
// Finalize
// ---------------------------------------------------------------------------

func (e *Engine) finalize(ar *activeRun, job Job, srv Server, out runOutcome) {
	end := time.Now()
	ar.update(func(r *RunRecord, p *Progress) {
		r.Status = out.status
		r.End = &end
		r.ExitCode = out.exitCode
		r.Error = out.err
		r.Files = out.files
		r.Bytes = out.bytes
		r.DestPath = out.destPath
		r.SkippedFiles = out.skipped
		p.Phase = "done"
	})
	rec, _ := ar.snapshot()
	lg := ar.log
	if lg != nil {
		lg.Info("Sonuç: %s — süre %s, %d dosya, %s", statusText(rec.Status), humanDuration(end.Sub(rec.Start)), len(rec.Files), humanBytes(rec.Bytes))
	}
	if err := e.hist.Add(rec); err != nil {
		e.log.Printf("geçmiş kaydedilemedi: %v", err)
	}
	e.log.Printf("görev bitti: %s → %s %s", job.Name, rec.Status, rec.Error)

	notifyFail := job.NotifyOnFail && (rec.Status == "failed" || rec.Status == "timeout")
	notifySuccess := job.NotifyOnSuccess && rec.Status == "success"
	if notifyFail || notifySuccess {
		var tail []string
		if lg != nil {
			tail = lg.Tail()
			lg.Retain() // the outcome of the notification goes into the run log too
		}
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			res := e.notify.SendRun(rec, srv, tail)
			if lg == nil {
				return
			}
			for _, r := range res {
				if r.Err != nil {
					lg.Error("%s bildirimi gönderilemedi: %v", channelName(r.Channel), r.Err)
				} else {
					lg.Info("%s bildirimi gönderildi", channelName(r.Channel))
				}
			}
			if len(res) == 0 {
				lg.Info("Bildirim gönderilmedi: Ayarlar'da e-posta veya Telegram açık değil")
			}
			lg.Close()
		}()
	}
}

func statusText(s string) string {
	switch s {
	case "success":
		return "Başarılı"
	case "failed":
		return "Başarısız"
	case "timeout":
		return "Zaman aşımı"
	case "cancelled":
		return "Durduruldu"
	case "skipped":
		return "Atlandı"
	case "running":
		return "Çalışıyor"
	case "queued":
		return "Sırada"
	}
	return s
}

// ---------------------------------------------------------------------------
// Run log
// ---------------------------------------------------------------------------

type runLog struct {
	mu      sync.Mutex
	f       *os.File
	size    int64
	dropped int
	tail    []string
	loc     *time.Location
	holds   int // extra Close calls needed before the file is closed
}

// Retain keeps the log open for one more Close (a late writer, e.g. the
// notification sender reporting its outcome).
func (l *runLog) Retain() {
	l.mu.Lock()
	l.holds++
	l.mu.Unlock()
}

func newRunLog(p string, loc *time.Location) (*runLog, error) {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	return &runLog{f: f, loc: loc}, nil
}

func newDiscardRunLog(loc *time.Location) *runLog { return &runLog{loc: loc} }

func (l *runLog) write(prefix, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := "[" + time.Now().In(l.loc).Format("15:04:05") + "] " + prefix + msg
	l.tail = append(l.tail, line)
	if len(l.tail) > 40 {
		l.tail = l.tail[len(l.tail)-40:]
	}
	if l.f == nil {
		return
	}
	if l.size > logMaxBytes {
		l.dropped++
		return
	}
	n, _ := l.f.WriteString(line + "\n")
	l.size += int64(n)
}

func (l *runLog) Info(format string, a ...any)  { l.write("» ", fmt.Sprintf(format, a...)) }
func (l *runLog) Error(format string, a ...any) { l.write("✗ ", fmt.Sprintf(format, a...)) }
func (l *runLog) Line(stream, s string) {
	if stream == "err" {
		l.write("[stderr] ", s)
	} else {
		l.write("", s)
	}
}

func (l *runLog) Tail() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.tail...)
}

func (l *runLog) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.holds > 0 {
		l.holds--
		return
	}
	if l.f == nil {
		return
	}
	if l.dropped > 0 {
		fmt.Fprintf(l.f, "… log boyut sınırı (%s) nedeniyle %d satır yazılmadı\n", humanBytes(logMaxBytes), l.dropped)
	}
	l.f.Close()
	l.f = nil
}

// lineWriter splits a byte stream into lines for the run log.
type lineWriter struct {
	mu     sync.Mutex
	l      *runLog
	stream string
	buf    []byte
	onLine func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexAny(w.buf, "\r\n")
		if i < 0 {
			break
		}
		if w.buf[i] == '\r' {
			if i+1 == len(w.buf) {
				break // wait to see whether \n follows
			}
			line := string(w.buf[:i])
			if w.buf[i+1] == '\n' {
				w.buf = w.buf[i+2:]
			} else {
				w.buf = w.buf[i+1:]
			}
			w.emit(line)
			continue
		}
		line := string(w.buf[:i])
		w.buf = w.buf[i+1:]
		w.emit(line)
	}
	if len(w.buf) > 16<<10 {
		w.emit(string(w.buf))
		w.buf = w.buf[:0]
	}
	return len(p), nil
}

func (w *lineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		w.emit(strings.TrimRight(string(w.buf), "\r"))
		w.buf = w.buf[:0]
	}
}

func (w *lineWriter) emit(line string) {
	line = strings.ToValidUTF8(line, "�")
	w.l.Line(w.stream, line)
	if w.onLine != nil {
		w.onLine(line)
	}
}
