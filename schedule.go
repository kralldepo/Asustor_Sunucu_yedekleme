package main

import (
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

// Schedule is a user-friendly schedule definition that is converted into a
// standard 5-field cron expression.
type Schedule struct {
	Type   string `json:"type"`             // daily | weekly | monthly | hourly | minutes | cron
	Time   string `json:"time,omitempty"`   // HH:MM (daily, weekly, monthly)
	Days   []int  `json:"days,omitempty"`   // weekly: 0=Sunday ... 6=Saturday
	Day    int    `json:"day,omitempty"`    // monthly: 1-31
	Every  int    `json:"every,omitempty"`  // hourly: hours, minutes: minutes
	Minute int    `json:"minute,omitempty"` // hourly: minute of the hour
	Expr   string `json:"expr,omitempty"`   // cron
}

var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

var dayShort = []string{"Paz", "Pzt", "Sal", "Çar", "Per", "Cum", "Cmt"}

func parseHHMM(s string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("saat SS:DD biçiminde olmalı")
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, fmt.Errorf("saat geçersiz: %s", s)
	}
	return h, m, nil
}

// Normalize validates the schedule, cleans unused fields and returns the cron spec.
func (s *Schedule) Normalize(loc *time.Location) (string, error) {
	spec, err := s.spec()
	if err != nil {
		return "", err
	}
	sched, err := cronParser.Parse(spec)
	if err != nil {
		return "", fmt.Errorf("cron ifadesi geçersiz: %v", err)
	}
	if sched.Next(time.Now().In(loc)).IsZero() {
		return "", fmt.Errorf("bu zamanlama hiçbir zaman çalışmaz")
	}
	return spec, nil
}

func (s *Schedule) spec() (string, error) {
	switch s.Type {
	case "daily":
		h, m, err := parseHHMM(s.Time)
		if err != nil {
			return "", err
		}
		s.Time = fmt.Sprintf("%02d:%02d", h, m)
		s.Days, s.Day, s.Every, s.Minute, s.Expr = nil, 0, 0, 0, ""
		return fmt.Sprintf("%d %d * * *", m, h), nil
	case "weekly":
		h, m, err := parseHHMM(s.Time)
		if err != nil {
			return "", err
		}
		set := map[int]bool{}
		for _, d := range s.Days {
			if d < 0 || d > 6 {
				return "", fmt.Errorf("gün geçersiz")
			}
			set[d] = true
		}
		if len(set) == 0 {
			return "", fmt.Errorf("en az bir gün seçin")
		}
		days := make([]int, 0, len(set))
		for d := range set {
			days = append(days, d)
		}
		sort.Ints(days)
		strs := make([]string, len(days))
		for i, d := range days {
			strs[i] = strconv.Itoa(d)
		}
		s.Time = fmt.Sprintf("%02d:%02d", h, m)
		s.Days = days
		s.Day, s.Every, s.Minute, s.Expr = 0, 0, 0, ""
		return fmt.Sprintf("%d %d * * %s", m, h, strings.Join(strs, ",")), nil
	case "monthly":
		h, m, err := parseHHMM(s.Time)
		if err != nil {
			return "", err
		}
		if s.Day < 1 || s.Day > 31 {
			return "", fmt.Errorf("ayın günü 1-31 arasında olmalı")
		}
		s.Time = fmt.Sprintf("%02d:%02d", h, m)
		s.Days, s.Every, s.Minute, s.Expr = nil, 0, 0, ""
		return fmt.Sprintf("%d %d %d * *", m, h, s.Day), nil
	case "hourly":
		if s.Every < 1 || s.Every > 23 {
			return "", fmt.Errorf("saat aralığı 1-23 arasında olmalı")
		}
		if s.Minute < 0 || s.Minute > 59 {
			return "", fmt.Errorf("dakika 0-59 arasında olmalı")
		}
		s.Time, s.Days, s.Day, s.Expr = "", nil, 0, ""
		if s.Every == 1 {
			return fmt.Sprintf("%d * * * *", s.Minute), nil
		}
		return fmt.Sprintf("%d */%d * * *", s.Minute, s.Every), nil
	case "minutes":
		if s.Every < 1 || s.Every > 59 {
			return "", fmt.Errorf("dakika aralığı 1-59 arasında olmalı")
		}
		s.Time, s.Days, s.Day, s.Minute, s.Expr = "", nil, 0, 0, ""
		if s.Every == 1 {
			return "* * * * *", nil
		}
		return fmt.Sprintf("*/%d * * * *", s.Every), nil
	case "cron":
		expr := strings.Join(strings.Fields(s.Expr), " ")
		if expr == "" {
			return "", fmt.Errorf("cron ifadesi boş")
		}
		if strings.Contains(expr, "TZ=") {
			return "", fmt.Errorf("saat dilimi ayarlardan seçilir; ifadede TZ= kullanmayın")
		}
		if strings.HasPrefix(expr, "@every") {
			return "", fmt.Errorf("@every desteklenmiyor; 'dakikada bir' veya 'saatte bir' türünü kullanın")
		}
		s.Expr = expr
		s.Time, s.Days, s.Day, s.Every, s.Minute = "", nil, 0, 0, 0
		return expr, nil
	default:
		return "", fmt.Errorf("zamanlama türü geçersiz")
	}
}

// Spec returns the cron expression without modifying the schedule.
func (s Schedule) Spec() (string, error) {
	c := s
	c.Days = append([]int(nil), s.Days...)
	return c.spec()
}

// Describe returns a short Turkish description.
func (s Schedule) Describe() string {
	switch s.Type {
	case "daily":
		return "Her gün " + s.Time
	case "weekly":
		if len(s.Days) == 7 {
			return "Her gün " + s.Time
		}
		names := make([]string, 0, len(s.Days))
		for _, d := range s.Days {
			if d >= 0 && d <= 6 {
				names = append(names, dayShort[d])
			}
		}
		return strings.Join(names, ", ") + " " + s.Time
	case "monthly":
		return fmt.Sprintf("Her ayın %d. günü %s", s.Day, s.Time)
	case "hourly":
		if s.Every == 1 {
			return fmt.Sprintf("Her saat başı +%02d dk", s.Minute)
		}
		return fmt.Sprintf("%d saatte bir (dakika %02d)", s.Every, s.Minute)
	case "minutes":
		return fmt.Sprintf("%d dakikada bir", s.Every)
	case "cron":
		return "Cron: " + s.Expr
	}
	return "?"
}

// NextRuns returns the next n fire times for a list of schedules.
func NextRuns(schedules []Schedule, loc *time.Location, from time.Time, n int) []time.Time {
	var scheds []cron.Schedule
	for _, s := range schedules {
		spec, err := s.Spec()
		if err != nil {
			continue
		}
		cs, err := cronParser.Parse(spec)
		if err != nil {
			continue
		}
		scheds = append(scheds, cs)
	}
	if len(scheds) == 0 {
		return nil
	}
	nexts := make([]time.Time, len(scheds))
	t := from.In(loc)
	for i, cs := range scheds {
		nexts[i] = cs.Next(t)
	}
	var out []time.Time
	for len(out) < n {
		best := -1
		for i, nt := range nexts {
			if nt.IsZero() {
				continue
			}
			if best < 0 || nt.Before(nexts[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		cur := nexts[best]
		if len(out) == 0 || !out[len(out)-1].Equal(cur) {
			out = append(out, cur)
		}
		nexts[best] = scheds[best].Next(cur)
	}
	return out
}

// ---------------------------------------------------------------------------
// Scheduler: runs enabled jobs according to their schedules.
// ---------------------------------------------------------------------------

type Scheduler struct {
	mu      sync.Mutex
	c       *cron.Cron
	store   *Store
	trigger func(jobID string)
	log     *log.Logger
}

func NewScheduler(store *Store, trigger func(jobID string), lg *log.Logger) *Scheduler {
	return &Scheduler{store: store, trigger: trigger, log: lg}
}

// Reload rebuilds all cron entries from the current configuration.
func (s *Scheduler) Reload() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		s.c.Stop()
	}
	loc := s.store.Settings().Location()
	c := cron.New(cron.WithLocation(loc), cron.WithParser(cronParser), cron.WithLogger(cron.DiscardLogger))
	count := 0
	for _, j := range s.store.Jobs() {
		if !j.Enabled {
			continue
		}
		for _, sc := range j.Schedules {
			spec, err := sc.Spec()
			if err != nil {
				s.log.Printf("zamanlama atlandı (%s): %v", j.Name, err)
				continue
			}
			jobID := j.ID
			if _, err := c.AddFunc(spec, func() { s.trigger(jobID) }); err != nil {
				s.log.Printf("zamanlama eklenemedi (%s, %q): %v", j.Name, spec, err)
				continue
			}
			count++
		}
	}
	c.Start()
	s.c = c
	s.log.Printf("zamanlayıcı yüklendi: %d zamanlama, saat dilimi %s", count, loc)
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		<-s.c.Stop().Done()
		s.c = nil
	}
}
