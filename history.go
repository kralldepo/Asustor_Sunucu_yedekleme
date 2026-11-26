package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type FileRecord struct {
	Remote string `json:"remote"`
	Local  string `json:"local"`
	Size   int64  `json:"size"`
}

type RunRecord struct {
	ID           string       `json:"id"`
	JobID        string       `json:"jobId"`
	JobName      string       `json:"jobName"`
	ServerID     string       `json:"serverId"`
	ServerName   string       `json:"serverName"`
	Trigger      string       `json:"trigger"` // schedule | manual
	Status       string       `json:"status"`  // queued | running | success | failed | timeout | cancelled | skipped
	Start        time.Time    `json:"start"`
	End          *time.Time   `json:"end,omitempty"`
	ExitCode     *int         `json:"exitCode,omitempty"`
	Error        string       `json:"error,omitempty"`
	Files        []FileRecord `json:"files,omitempty"`
	Bytes        int64        `json:"bytes"`
	DestPath     string       `json:"destPath,omitempty"`
	SkippedFiles int          `json:"skippedFiles,omitempty"`
}

func (r RunRecord) clone() RunRecord {
	c := r
	c.Files = append([]FileRecord(nil), r.Files...)
	if r.End != nil {
		t := *r.End
		c.End = &t
	}
	if r.ExitCode != nil {
		x := *r.ExitCode
		c.ExitCode = &x
	}
	return c
}

func (r RunRecord) Finished() bool {
	switch r.Status {
	case "queued", "running":
		return false
	}
	return true
}

// History keeps finished run records (newest first) in history.json and the
// per-run logs in logs/<id>.log.
type History struct {
	mu      sync.Mutex
	path    string
	logDir  string
	records []RunRecord
}

const historyHardMax = 5000

func OpenHistory(dataDir string) (*History, error) {
	h := &History{path: filepath.Join(dataDir, "history.json"), logDir: filepath.Join(dataDir, "logs")}
	if err := os.MkdirAll(h.logDir, 0o700); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(h.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &h.records); err != nil {
			// Keep a copy of the unreadable file and start fresh.
			_ = os.Rename(h.path, h.path+".corrupt")
			h.records = nil
		}
	}
	// Records that were running when the app stopped can't exist on disk
	// (we only persist finished runs), but be defensive.
	for i := range h.records {
		if !h.records[i].Finished() {
			h.records[i].Status = "cancelled"
			h.records[i].Error = "Uygulama yeniden başlatıldı"
		}
	}
	sort.SliceStable(h.records, func(i, j int) bool { return h.records[i].Start.After(h.records[j].Start) })
	return h, nil
}

func (h *History) LogPath(runID string) string {
	return filepath.Join(h.logDir, safeID(runID)+".log")
}

// safeID strips anything that could escape the log directory.
func safeID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "invalid"
	}
	return b.String()
}

func (h *History) saveLocked() error {
	b, err := json.Marshal(h.records)
	if err != nil {
		return err
	}
	return writeFileAtomic(h.path, b, 0o600, false)
}

func (h *History) Add(r RunRecord) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append([]RunRecord{r.clone()}, h.records...)
	sort.SliceStable(h.records, func(i, j int) bool { return h.records[i].Start.After(h.records[j].Start) })
	if len(h.records) > historyHardMax {
		for _, old := range h.records[historyHardMax:] {
			_ = os.Remove(h.LogPath(old.ID))
		}
		h.records = h.records[:historyHardMax]
	}
	return h.saveLocked()
}

func (h *History) Get(id string) (RunRecord, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.records {
		if r.ID == id {
			return r.clone(), true
		}
	}
	return RunRecord{}, false
}

type HistoryFilter struct {
	JobID  string
	Status string
	Limit  int
	Offset int
}

func (h *History) List(f HistoryFilter) (items []RunRecord, total int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 50
	}
	for _, r := range h.records {
		if f.JobID != "" && r.JobID != f.JobID {
			continue
		}
		if f.Status != "" && r.Status != f.Status {
			continue
		}
		if total >= f.Offset && len(items) < f.Limit {
			items = append(items, r.clone())
		}
		total++
	}
	return items, total
}

// LastByJob returns the most recent finished record of each job.
func (h *History) LastByJob() map[string]RunRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]RunRecord{}
	for _, r := range h.records {
		if r.Status == "skipped" {
			continue
		}
		if _, ok := out[r.JobID]; !ok {
			out[r.JobID] = r.clone()
		}
	}
	return out
}

// Recent returns the n newest records.
func (h *History) Recent(n int) []RunRecord {
	items, _ := h.List(HistoryFilter{Limit: n})
	return items
}

// Stats counts successes and failures since t.
func (h *History) Stats(since time.Time) (ok, fail int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.records {
		if r.Start.Before(since) {
			break
		}
		switch r.Status {
		case "success":
			ok++
		case "failed", "timeout":
			fail++
		}
	}
	return
}

// DayStat aggregates the runs of one calendar day (NAS time zone).
type DayStat struct {
	Date  string `json:"date"` // 2006-01-02
	OK    int    `json:"ok"`
	Fail  int    `json:"fail"`  // failed + timeout
	Other int    `json:"other"` // cancelled, skipped
	Bytes int64  `json:"bytes"`
	Files int    `json:"files"`
}

// Daily returns per-day totals of the last n days (oldest first, today
// last), overall and per job ID.
func (h *History) Daily(n int, loc *time.Location, now time.Time) ([]DayStat, map[string][]DayStat) {
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	first := today.AddDate(0, 0, -(n - 1))
	all := make([]DayStat, n)
	idx := make(map[string]int, n)
	for i := range all {
		all[i].Date = first.AddDate(0, 0, i).Format("2006-01-02")
		idx[all[i].Date] = i
	}
	byJob := map[string][]DayStat{}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.records { // newest first
		st := r.Start.In(loc)
		if st.Before(first) {
			break
		}
		i, ok := idx[st.Format("2006-01-02")]
		if !ok {
			continue
		}
		js := byJob[r.JobID]
		if js == nil {
			js = make([]DayStat, n)
			for k := range js {
				js[k].Date = all[k].Date
			}
			byJob[r.JobID] = js
		}
		for _, d := range []*DayStat{&all[i], &js[i]} {
			switch r.Status {
			case "success":
				d.OK++
			case "failed", "timeout":
				d.Fail++
			default:
				d.Other++
			}
			d.Bytes += r.Bytes
			d.Files += len(r.Files)
		}
	}
	return all, byJob
}

// Prune removes records (and logs) older than the given number of days.
func (h *History) Prune(days int) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := time.Now().AddDate(0, 0, -days)
	keep := h.records[:0]
	removed := 0
	for _, r := range h.records {
		if r.Start.Before(cutoff) {
			_ = os.Remove(h.LogPath(r.ID))
			removed++
			continue
		}
		keep = append(keep, r)
	}
	h.records = keep
	if removed > 0 {
		_ = h.saveLocked()
	}
	// Remove orphaned log files too.
	known := map[string]bool{}
	for _, r := range h.records {
		known[safeID(r.ID)+".log"] = true
	}
	if entries, err := os.ReadDir(h.logDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") || known[e.Name()] {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(h.logDir, e.Name()))
			}
		}
	}
	return removed
}

// ---------------------------------------------------------------------------
// Download index: remembers which remote files were already downloaded so
// "skip already downloaded" can work across runs.
// ---------------------------------------------------------------------------

type indexEntry struct {
	Size  int64 `json:"s"`
	MTime int64 `json:"m"`
	At    int64 `json:"a"`
}

type downloadIndex struct {
	path    string
	Entries map[string]indexEntry `json:"entries"`
}

const indexMaxEntries = 100000

func loadIndex(dataDir, jobID string) *downloadIndex {
	idx := &downloadIndex{path: filepath.Join(dataDir, "state", safeID(jobID)+".json"), Entries: map[string]indexEntry{}}
	if b, err := os.ReadFile(idx.path); err == nil {
		_ = json.Unmarshal(b, idx)
		if idx.Entries == nil {
			idx.Entries = map[string]indexEntry{}
		}
	}
	return idx
}

func (x *downloadIndex) Has(remote string, size int64, mtime time.Time) bool {
	e, ok := x.Entries[remote]
	return ok && e.Size == size && e.MTime == mtime.Unix()
}

func (x *downloadIndex) Put(remote string, size int64, mtime time.Time) {
	x.Entries[remote] = indexEntry{Size: size, MTime: mtime.Unix(), At: time.Now().Unix()}
}

func (x *downloadIndex) Save() error {
	if len(x.Entries) > indexMaxEntries {
		type kv struct {
			k  string
			at int64
		}
		all := make([]kv, 0, len(x.Entries))
		for k, v := range x.Entries {
			all = append(all, kv{k, v.At})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].at < all[j].at })
		for _, e := range all[:len(all)-indexMaxEntries] {
			delete(x.Entries, e.k)
		}
	}
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	return writeFileAtomic(x.path, b, 0o600, false)
}

func removeIndex(dataDir, jobID string) {
	_ = os.Remove(filepath.Join(dataDir, "state", safeID(jobID)+".json"))
}
