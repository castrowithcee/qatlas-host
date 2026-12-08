package hostservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// alertInterval is the time between two looks. Both events go out at once, so it is short; a look costs one
	// listing of the failed units and one short run of the root helper.
	alertInterval = 30 * time.Second
	// alertMaxAge is how far back a kill is reported after the host service was off: older ones are history, not news.
	alertMaxAge = 24 * time.Hour
	// alertFile holds what the host service reported already, so a restart of it does not report it again.
	alertFile   = "host-alerts.json"
	alertSchema = 1
)

// alertDoc is the content of the record file. OOMSince is the second of the last kill reported and OOMSeen the
// kills of that second, since the helper reads from a second on. Failed holds the services reported as failed
// and not yet as recovered, with the Unix time of their failure, 0 when systemd did not tell it.
type alertDoc struct {
	Schema   int              `json:"schema"`
	OOMSince int64            `json:"oom_since"`
	OOMSeen  []string         `json:"oom_seen,omitempty"`
	Failed   map[string]int64 `json:"failed,omitempty"`
}

// alertWatch reports the processes the kernel ended for lack of memory, once for each kill, and the system
// services in the failed state, once for each failure, and their recovery. One goroutine drives it.
type alertWatch struct {
	failed func(context.Context) ([]hostservices.Service, error)
	oom    func(context.Context, time.Time) (roothelper.OOMEvents, error)
	now    func() time.Time
	state  string
	submit func(notifier.Event) bool
	log    *slog.Logger
	doc    alertDoc
	loaded bool
	// refused is true when the record file has a format this version does not read; it is never overwritten.
	refused bool
	warned  map[string]bool

	// mu guards recent: the watch writes it, the read of the interface takes it. recent holds the kills of the last
	// alertMaxAge, so that the interface reads them without the root helper being asked again.
	mu     sync.Mutex
	recent []roothelper.OOMEvent
	// recentRead is true once a read of the helper filled recent.
	recentRead bool
}

func (w *alertWatch) run(ctx context.Context) {
	t := time.NewTicker(alertInterval)
	defer t.Stop()
	for {
		w.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// look reads both sources once and reports what is new.
func (w *alertWatch) look(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if !w.loaded {
		w.load()
	}
	w.lookFailed(ctx)
	w.lookOOM(ctx)
}

func (w *alertWatch) lookFailed(ctx context.Context) {
	list, err := w.failed(ctx)
	if err != nil {
		w.warn("failed", "the failed services cannot be read", err)
		return
	}
	w.clear("failed")
	now := w.now()
	var evs []notifier.Event
	current := map[string]bool{}
	for _, s := range list {
		current[s.Unit] = true
		since := unixOrZero(s.Since)
		old, known := w.doc.Failed[s.Unit]
		// A failure whose time is unknown on one side is the failure already reported.
		if known && (old == since || old == 0 || since == 0) {
			continue
		}
		if w.doc.Failed == nil {
			w.doc.Failed = map[string]int64{}
		}
		w.doc.Failed[s.Unit] = since
		evs = append(evs, notifier.Event{Type: notifier.EventServiceFailed, Unit: s.Unit, Since: s.Since, Time: now,
			Subject: notifier.Subject{Area: "service", Name: s.Unit}})
	}
	for _, unit := range slices.Sorted(mapKeys(w.doc.Failed)) {
		if current[unit] {
			continue
		}
		var since time.Time
		if v := w.doc.Failed[unit]; v != 0 {
			since = time.Unix(v, 0)
		}
		delete(w.doc.Failed, unit)
		evs = append(evs, notifier.Event{Type: notifier.EventServiceRecovered, Unit: unit, Since: since, Time: now,
			Subject: notifier.Subject{Area: "service", Name: unit}})
	}
	w.send(evs)
}

func (w *alertWatch) lookOOM(ctx context.Context) {
	now := w.now()
	since := time.Unix(w.doc.OOMSince, 0)
	if floor := now.Add(-alertMaxAge); since.Before(floor) {
		since = floor
	}
	if since.After(now) {
		since = now
	}
	base := since.Unix()
	// The first read fills recent with the whole last day; the later ones ask from the last kill reported.
	from := since
	if !w.recentRead {
		from = now.Add(-alertMaxAge)
	}
	res, err := w.oom(ctx, from)
	if err != nil {
		w.warn("oom", "the kills for lack of memory cannot be read through the root helper", err)
		return
	}
	w.clear("oom")
	seen := w.doc.OOMSeen
	if base != w.doc.OOMSince {
		seen = nil
	}
	latest, keys := base, slices.Clone(seen)
	var evs []notifier.Event
	var fresh []roothelper.OOMEvent
	for _, e := range res.Events {
		at := e.Time.Unix()
		key := strconv.FormatInt(e.Time.UnixMicro(), 10) + "|" + e.Program + "|" + e.Service
		if at < base || (at == base && slices.Contains(seen, key)) {
			continue
		}
		if at > latest {
			latest, keys = at, nil
		}
		if at == latest {
			keys = append(keys, key)
		}
		fresh = append(fresh, e)
		evs = append(evs, notifier.Event{Type: notifier.EventOOMKilled, Unit: e.Service, Program: e.Program, Since: e.Time, Time: e.Time,
			Subject: notifier.Subject{Area: "memory", Name: e.Program}})
	}
	if len(evs) > 0 {
		w.doc.OOMSince, w.doc.OOMSeen = latest, keys
	}
	w.keepRecent(res.Events, fresh, now)
	w.send(evs)
}

// keepRecent sets the kills of the last alertMaxAge: all of the first read, then each new one.
func (w *alertWatch) keepRecent(all, fresh []roothelper.OOMEvent, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.recentRead {
		w.recent, w.recentRead = slices.Clone(all), true
	} else {
		w.recent = append(w.recent, fresh...)
	}
	w.recent = slices.DeleteFunc(w.recent, func(e roothelper.OOMEvent) bool { return now.Sub(e.Time) > alertMaxAge })
}

// recentKills are the kills of the last alertMaxAge as the last look saw them, oldest first.
func (w *alertWatch) recentKills() []roothelper.OOMEvent {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	return slices.DeleteFunc(slices.Clone(w.recent), func(e roothelper.OOMEvent) bool { return now.Sub(e.Time) > alertMaxAge })
}

// send records the state and then reports the events: a restart of the service between the two steps loses a
// report rather than sending it twice.
func (w *alertWatch) send(evs []notifier.Event) {
	if len(evs) == 0 {
		return
	}
	w.save()
	for _, ev := range evs {
		w.submit(ev)
	}
}

// load reads the record. Without one the watch starts at the present: kills before it are history, and the
// services already failed are reported once.
func (w *alertWatch) load() {
	w.loaded = true
	w.doc = alertDoc{Schema: alertSchema, OOMSince: w.now().Unix()}
	path := filepath.Join(w.state, alertFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var d alertDoc
	if err == nil {
		if err = formatnum.CheckJSON(path, "schema", data, alertSchema); err == nil && json.NewDecoder(bytes.NewReader(data)).Decode(&d) != nil {
			err = &formatnum.DamagedError{File: path}
		}
	}
	if err != nil {
		w.refused = true
		w.warn("record", "the record of the reported alerts is not used", err)
		return
	}
	w.doc = d
}

func (w *alertWatch) save() {
	if w.refused {
		return
	}
	data, _ := json.Marshal(w.doc)
	if err := os.WriteFile(filepath.Join(w.state, alertFile), append(data, '\n'), 0o600); err != nil {
		w.warn("save", "the record of the reported alerts cannot be written", err)
	}
}

// warn logs a condition once until clear says it is over.
func (w *alertWatch) warn(key, msg string, err error) {
	if w.warned == nil {
		w.warned = map[string]bool{}
	}
	if !w.warned[key] {
		w.warned[key] = true
		w.log.Warn(msg, "error", err)
	}
}

func (w *alertWatch) clear(key string) { delete(w.warned, key) }

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
