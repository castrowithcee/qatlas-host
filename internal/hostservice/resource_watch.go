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
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/host/usagehistory"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	// resourceStateFile holds the active situations already reported, so a restart does not report them again.
	resourceStateFile   = "resource-alerts-state.json"
	resourceStateSchema = 1
	// forecastEvery is the time between two forecasts; the history has one point an hour.
	forecastEvery = time.Hour
	// forecastLookback is how far back the forecast reads the hourly history.
	forecastLookback = 14 * 24 * time.Hour
)

// resourceStateDoc is the content of the state file.
type resourceStateDoc struct {
	Schema   int                    `json:"schema"`
	Snapshot resourcealert.Snapshot `json:"snapshot"`
}

// resourceWatch measures the host every measureEvery, lets the evaluator turn the measurements into
// transitions and reports them as events. Once an hour it forecasts the file systems from the hourly history.
// One goroutine drives it; reload and snapshot may be called from others.
type resourceWatch struct {
	settings *resourceSettings
	read     func(context.Context) (usage.Usage, error)
	// hourly returns the hourly history of the file systems; ok is false while there is none to read.
	hourly func(ctx context.Context, now time.Time) (hist []resourcealert.History, ok bool)
	tick   func(time.Duration) (<-chan time.Time, func())
	now    func() time.Time
	submit func(notifier.Event) bool
	state  string
	log    *slog.Logger

	eval *resourcealert.Evaluator
	// on is true once the settings were read; the watch measures nothing before that.
	on atomic.Bool
	// kick asks the loop to read the settings again.
	kick chan struct{}
	// refused is true when the state file has a format this version does not read; it is never overwritten.
	refused      bool
	lastForecast time.Time
	warned       map[string]bool
	hold         resourcealert.Settings
	// since is when each subject left level ok, for the resolved event.
	since map[resourcealert.Subject]time.Time
}

func newResourceWatch(s *server, cfg Config, now func() time.Time, submit func(notifier.Event) bool) *resourceWatch {
	src := s.usageSource
	src.Pause = nil // the watch needs no CPU share, which is the only measurement that waits
	w := &resourceWatch{settings: s.resourceCfg, read: src.Read, tick: cmpTicker(cfg.resourceTicker), now: now, submit: submit,
		state: cfg.StateDir, log: s.log, kick: make(chan struct{}, 1), warned: map[string]bool{},
		since: map[resourcealert.Subject]time.Time{}}
	w.eval, _ = resourcealert.New(resourcealert.DefaultSettings())
	w.hourly = func(ctx context.Context, now time.Time) ([]resourcealert.History, bool) {
		return hourlyHistory(ctx, s.history, now)
	}
	return w
}

func cmpTicker(t func(time.Duration) (<-chan time.Time, func())) func(time.Duration) (<-chan time.Time, func()) {
	if t == nil {
		return realTicker
	}
	return t
}

// hourlyHistory reads the hourly used bytes of every file system. A history that is off, not open or empty gives
// ok false: a forecast without data must not end the forecasts that stand.
func hourlyHistory(ctx context.Context, c *collector, now time.Time) ([]resourcealert.History, bool) {
	if c == nil {
		return nil, false
	}
	res, err := c.read(ctx, usagehistory.Query{From: now.Add(-forecastLookback), To: now, Resolution: usagehistory.ResolutionHour,
		Metrics: []string{usagehistory.MetricFilesystem}})
	if err != nil {
		return nil, false
	}
	var out []resourcealert.History
	for _, s := range res.Series {
		if s.Metric != usagehistory.MetricFilesystem || s.TotalBytes <= 0 {
			continue
		}
		h := resourcealert.History{Mount: s.Mount, TotalBytes: uint64(s.TotalBytes)}
		for _, p := range s.Points {
			h.Points = append(h.Points, resourcealert.Point{Time: time.Unix(p.Time, 0), UsedBytes: p.Mean})
		}
		out = append(out, h)
	}
	return out, len(out) > 0
}

// reload tells the running watch to read the settings file again.
func (w *resourceWatch) reload() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// snapshot returns whether the watch runs and the situations that stand.
func (w *resourceWatch) snapshot() (bool, []resourcealert.Alert) {
	if !w.on.Load() {
		return false, []resourcealert.Alert{}
	}
	a := w.eval.Active()
	if a == nil {
		a = []resourcealert.Alert{}
	}
	return true, a
}

func (w *resourceWatch) run(ctx context.Context) {
	ticks, stop := w.tick(measureEvery)
	defer stop()
	w.step(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.kick:
			w.loadSettings()
			// A changed forecast setting applies at once, not at the next hour.
			if w.on.Load() {
				w.forecast(ctx, w.now())
			}
		case <-ticks:
			w.step(ctx)
		}
	}
}

// step measures once and, when the hour is due, forecasts.
func (w *resourceWatch) step(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if !w.on.Load() {
		w.loadSettings()
		if !w.on.Load() {
			return
		}
	}
	now := w.now()
	u, err := w.read(ctx)
	if err != nil {
		if ctx.Err() == nil {
			w.warn("read", "the resource watch cannot measure the host", err)
		}
		return
	}
	w.clear("read")
	w.publish(w.eval.Evaluate(now, u))
	if w.lastForecast.IsZero() || now.Sub(w.lastForecast) >= forecastEvery {
		w.forecast(ctx, now)
	}
}

func (w *resourceWatch) forecast(ctx context.Context, now time.Time) {
	hist, ok := w.hourly(ctx, now)
	if !ok {
		return
	}
	w.lastForecast = now
	w.publish(w.eval.EvaluateForecast(now, hist))
}

// loadSettings reads the settings file and hands the values to the evaluator. The first success restores the
// state file as well, so the hold times count anew and nothing that was reported is reported again.
func (w *resourceWatch) loadSettings() {
	s, err := w.settings.read()
	if err != nil {
		w.warn("settings", "the settings of the resource alerts are not used, the watch does not run", err)
		return
	}
	w.clear("settings")
	if err := w.eval.SetSettings(s); err != nil {
		w.warn("settings", "the settings of the resource alerts are not used, the watch does not run", err)
		return
	}
	w.hold = s
	if !w.on.Load() {
		w.restore()
		w.on.Store(true)
	}
}

func (w *resourceWatch) restore() {
	path := filepath.Join(w.state, resourceStateFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var d resourceStateDoc
	if err == nil {
		if err = formatnum.CheckJSON(path, "schema", data, resourceStateSchema); err == nil && json.NewDecoder(bytes.NewReader(data)).Decode(&d) != nil {
			err = &formatnum.DamagedError{File: path}
		}
	}
	if err == nil {
		err = w.eval.Restore(d.Snapshot)
	}
	for _, st := range d.Snapshot.States {
		w.since[st.Subject] = st.Since
	}
	if err != nil {
		w.refused = true
		w.warn("state", "the record of the reported resource alerts is not used", err)
	}
}

func (w *resourceWatch) save() {
	if w.refused {
		return
	}
	data, _ := json.Marshal(resourceStateDoc{Schema: resourceStateSchema, Snapshot: w.eval.Snapshot()})
	if err := os.WriteFile(filepath.Join(w.state, resourceStateFile), append(data, '\n'), 0o600); err != nil {
		w.warn("save", "the record of the reported resource alerts cannot be written", err)
	}
}

// publish records the state and then reports the transitions: a restart of the service between the two steps
// loses a report rather than sending it twice.
func (w *resourceWatch) publish(ts []resourcealert.Transition) {
	if len(ts) == 0 {
		return
	}
	w.save()
	for _, t := range ts {
		w.submit(w.event(t))
	}
}

// event words a transition for the notifier.
func (w *resourceWatch) event(t resourcealert.Transition) notifier.Event {
	name := t.Mount
	if name == "" {
		name = "host"
	}
	ev := notifier.Event{Resource: string(t.Kind), Mount: t.Mount, Value: t.Value, Threshold: t.Threshold, Time: t.Time,
		Subject: notifier.Subject{Area: string(t.Kind), Name: name}}
	if t.Kind != resourcealert.KindForecast {
		ev.Hold = w.rule(t.Kind).Duration()
	}
	switch {
	case t.To == resourcealert.LevelCritical:
		ev.Type = notifier.EventResourceCritical
	case t.To == resourcealert.LevelWarning:
		ev.Type = notifier.EventResourceWarning
		if t.From == resourcealert.LevelCritical {
			ev.Cause = notifier.CauseEased
		}
	default:
		ev.Type = notifier.EventResourceResolved
		ev.Since = w.since[t.Subject]
		if t.Gone {
			ev.Cause = notifier.CauseGone
		}
	}
	if t.From == resourcealert.LevelOK {
		w.since[t.Subject] = t.Time
	} else if t.To == resourcealert.LevelOK {
		delete(w.since, t.Subject)
	}
	return ev
}

func (w *resourceWatch) rule(k resourcealert.Kind) resourcealert.Rule {
	switch k {
	case resourcealert.KindDisk:
		return w.hold.Disk
	case resourcealert.KindInodes:
		return w.hold.Inodes
	case resourcealert.KindMemory:
		return w.hold.Memory
	}
	return w.hold.Load
}

// warn logs a condition once until clear says it is over.
func (w *resourceWatch) warn(key, msg string, err error) {
	if !w.warned[key] {
		w.warned[key] = true
		w.log.Warn(msg, "error", err)
	}
}

func (w *resourceWatch) clear(key string) { delete(w.warned, key) }

// startResources starts the watch. It runs without channels as well: the situations then show in the overview
// and nothing is sent. The returned function waits for the watch to end with ctx.
func (s *server) startResources(ctx context.Context, cfg Config, now func() time.Time) func() {
	submit := func(ev notifier.Event) bool { return s.notify != nil && s.notify.submit(ev) }
	w := newResourceWatch(s, cfg, now, submit)
	s.resources = w
	done := make(chan struct{})
	go func() { defer close(done); w.run(ctx) }()
	return func() { <-done }
}
