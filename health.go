package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

type ServerHealth struct {
	State     string    `json:"state"` // unknown | ok | down
	Checked   time.Time `json:"checked,omitempty"`
	LatencyMs int64     `json:"latencyMs,omitempty"`
	Error     string    `json:"error,omitempty"`
	Load      string    `json:"load,omitempty"`
	Disk      string    `json:"disk,omitempty"`
	Since     time.Time `json:"since,omitempty"`
	fails     int
	alerted   bool
}

// Health periodically checks that servers are reachable over SSH.
type Health struct {
	mu     sync.Mutex
	m      map[string]*ServerHealth
	store  *Store
	appKey *AppKey
	notify *Notifier
	log    *log.Logger
	kick   chan struct{}
}

func NewHealth(store *Store, appKey *AppKey, notify *Notifier, lg *log.Logger) *Health {
	return &Health{m: map[string]*ServerHealth{}, store: store, appKey: appKey, notify: notify, log: lg, kick: make(chan struct{}, 1)}
}

func (h *Health) Get(id string) ServerHealth {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s, ok := h.m[id]; ok {
		return *s
	}
	return ServerHealth{State: "unknown"}
}

func (h *Health) All() map[string]ServerHealth {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]ServerHealth, len(h.m))
	for k, v := range h.m {
		out[k] = *v
	}
	return out
}

// Kick triggers an immediate check of all servers.
func (h *Health) Kick() {
	select {
	case h.kick <- struct{}{}:
	default:
	}
}

func (h *Health) Loop(ctx context.Context) {
	// First check shortly after start.
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-h.kick:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		interval := h.store.Settings().HealthIntervalMin
		if interval > 0 {
			h.CheckAll(ctx)
		}
		if interval <= 0 {
			interval = 5 // re-read the setting periodically
		}
		timer.Reset(time.Duration(interval) * time.Minute)
	}
}

func (h *Health) CheckAll(ctx context.Context) {
	servers := h.store.Servers()
	known := map[string]bool{}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, s := range servers {
		known[s.ID] = true
		wg.Add(1)
		sem <- struct{}{}
		go func(s Server) {
			defer wg.Done()
			defer func() { <-sem }()
			h.Check(ctx, s)
		}(s)
	}
	wg.Wait()
	h.mu.Lock()
	for id := range h.m {
		if !known[id] {
			delete(h.m, id)
		}
	}
	h.mu.Unlock()
}

// Check tests one server and updates its state (with down/up notifications).
func (h *Health) Check(ctx context.Context, srv Server) ServerHealth {
	start := time.Now()
	cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	res := ServerHealth{Checked: time.Now()}
	client, hk, err := dialSSH(cctx, DialOptions{Server: srv, AppKey: h.appKey, Timeout: 20 * time.Second})
	if err == nil {
		res.LatencyMs = time.Since(start).Milliseconds()
		if hk != nil && hk.New {
			_ = h.store.SetHostKey(srv.ID, hk.Line)
		}
		out, _, _, rerr := runShort(cctx, client, "sh -c "+shQuote("cat /proc/loadavg 2>/dev/null || uptime; df -P / 2>/dev/null | tail -n 1"), nil, 20*time.Second)
		client.Close()
		if rerr == nil {
			res.Load, res.Disk = parseHealthOutput(out)
		}
		res.State = "ok"
	} else {
		res.State = "down"
		res.Error = friendlyError(err)
	}

	h.mu.Lock()
	prev, ok := h.m[srv.ID]
	if !ok {
		prev = &ServerHealth{State: "unknown"}
	}
	res.fails = prev.fails
	res.alerted = prev.alerted
	res.Since = prev.Since
	if res.State != prev.State || res.Since.IsZero() {
		res.Since = res.Checked
	}
	var notifyDown, notifyUp bool
	if res.State == "down" {
		res.fails++
		if res.fails >= 2 && !res.alerted {
			res.alerted = true
			notifyDown = true
		}
	} else {
		if res.alerted {
			notifyUp = true
		}
		res.fails = 0
		res.alerted = false
	}
	h.m[srv.ID] = &res
	h.mu.Unlock()

	if h.store.Settings().NotifyHealth {
		loc := h.store.Settings().Location()
		if notifyDown {
			h.log.Printf("sunucu erişilemiyor: %s: %s", srv.Name, res.Error)
			go h.notify.Send(fmt.Sprintf("[Remote Runner] ⚠️ Sunucuya ulaşılamıyor: %s", srv.Name),
				fmt.Sprintf("Sunucu: %s (%s@%s:%d)\nİlk hata: %s\nHata: %s\n\nSunucu tekrar erişilebilir olduğunda bildirim gönderilecek.",
					srv.Name, srv.User, srv.Host, srv.Port, res.Since.In(loc).Format("2006-01-02 15:04:05"), res.Error))
		}
		if notifyUp {
			h.log.Printf("sunucu tekrar erişilebilir: %s", srv.Name)
			go h.notify.Send(fmt.Sprintf("[Remote Runner] ✅ Sunucu tekrar erişilebilir: %s", srv.Name),
				fmt.Sprintf("Sunucu: %s (%s@%s:%d)\nZaman: %s", srv.Name, srv.User, srv.Host, srv.Port, res.Checked.In(loc).Format("2006-01-02 15:04:05")))
		}
	}
	return res
}

func parseHealthOutput(out string) (load, disk string) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) > 0 {
		l := strings.TrimSpace(lines[0])
		if i := strings.Index(l, "load average:"); i >= 0 {
			load = strings.TrimSpace(l[i+len("load average:"):])
		} else if f := strings.Fields(l); len(f) >= 3 {
			load = strings.Join(f[:3], " ")
		}
	}
	if len(lines) > 1 {
		f := strings.Fields(lines[len(lines)-1])
		if len(f) >= 5 {
			disk = f[4]
		}
	}
	return
}
