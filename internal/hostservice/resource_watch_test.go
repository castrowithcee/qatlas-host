package hostservice

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

type resourceRig struct {
	now      time.Time
	diskUsed uint64
	hist     []resourcealert.History
	histOK   bool
	forecast int
	sent     []notifier.Event
}

func (r *resourceRig) watch(dir string) *resourceWatch {
	w := &resourceWatch{
		settings: newResourceSettings(dir),
		read: func(context.Context) (usage.Usage, error) {
			return usage.Usage{Filesystems: []usage.Filesystem{{Mount: "/srv", TotalBytes: 100, UsedBytes: r.diskUsed}}}, nil
		},
		hourly: func(context.Context, time.Time) ([]resourcealert.History, bool) {
			r.forecast++
			return r.hist, r.histOK
		},
		now: func() time.Time { return r.now }, state: dir, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool { r.sent = append(r.sent, ev); return true },
		kick:   make(chan struct{}, 1), warned: map[string]bool{}, since: map[resourcealert.Subject]time.Time{}}
	w.eval, _ = resourcealert.New(resourcealert.DefaultSettings())
	return w
}

func (r *resourceRig) types() (out []string) {
	for _, e := range r.sent {
		out = append(out, e.Type+" "+e.Resource+" "+e.Mount)
	}
	return out
}

// advance moves the clock and measures once.
func (r *resourceRig) advance(w *resourceWatch, d time.Duration) {
	r.now = r.now.Add(d)
	w.step(context.Background())
}

func newResourceRig() *resourceRig {
	return &resourceRig{now: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC), diskUsed: 10}
}

func TestResourceWatchReportsALevelAfterItsHoldTimeAndItsEnd(t *testing.T) {
	dir, r := t.TempDir(), newResourceRig()
	w := r.watch(dir)
	r.advance(w, 0)
	r.diskUsed = 96
	r.advance(w, time.Minute)
	r.advance(w, 4*time.Minute)
	if len(r.sent) != 0 {
		t.Fatalf("sent before the hold time: %v", r.types())
	}
	r.advance(w, 2*time.Minute)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventResourceCritical || r.sent[0].Mount != "/srv" || r.sent[0].Hold != 5*time.Minute ||
		r.sent[0].Subject != (notifier.Subject{Area: "disk", Name: "/srv"}) {
		t.Fatalf("sent %+v", r.sent)
	}
	// A restart of the service reports nothing again.
	w2 := r.watch(dir)
	r.advance(w2, time.Minute)
	if len(r.sent) != 1 {
		t.Fatalf("a restart reported again: %v", r.types())
	}
	r.diskUsed = 10
	r.advance(w2, time.Minute)
	r.advance(w2, 6*time.Minute)
	if len(r.sent) != 2 || r.sent[1].Type != notifier.EventResourceResolved || r.sent[1].Since.IsZero() {
		t.Fatalf("sent %+v", r.sent)
	}
	if on, active := w2.snapshot(); !on || len(active) != 0 {
		t.Fatalf("active %v %v", on, active)
	}
}

func TestResourceWatchForecastsOnlyWithHourlyHistory(t *testing.T) {
	dir, r := t.TempDir(), newResourceRig()
	w := r.watch(dir)
	r.advance(w, 0)
	// Without a history the forecast is not asked of the evaluator, so it ends nothing.
	if r.forecast != 1 || len(r.sent) != 0 || !w.lastForecast.IsZero() {
		t.Fatalf("forecast %d, last %v, sent %v", r.forecast, w.lastForecast, r.types())
	}
	h := resourcealert.History{Mount: "/srv", TotalBytes: 1000}
	for i := range 72 {
		h.Points = append(h.Points, resourcealert.Point{Time: r.now.Add(time.Duration(i-72) * time.Hour), UsedBytes: float64(100 + 5*i)})
	}
	r.hist, r.histOK = []resourcealert.History{h}, true
	r.advance(w, time.Minute)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventResourceWarning || r.sent[0].Resource != notifier.ResourceForecast ||
		r.sent[0].Subject != (notifier.Subject{Area: "forecast", Name: "/srv"}) || r.sent[0].Value >= 7 || r.sent[0].Threshold != 7 {
		t.Fatalf("sent %+v", r.sent)
	}
	// Not due again within the hour; the history vanishing keeps the warning.
	n := r.forecast
	r.histOK = false
	r.advance(w, 10*time.Minute)
	if r.forecast != n {
		t.Fatal("asked again within the hour")
	}
	r.advance(w, time.Hour)
	if _, active := w.snapshot(); len(active) != 1 || active[0].Kind != resourcealert.KindForecast {
		t.Fatalf("active %v", active)
	}
}

func TestResourceWatchNeverOverwritesAStateFileOfAnotherFormat(t *testing.T) {
	dir, r := t.TempDir(), newResourceRig()
	const doc = `{"schema":9,"snapshot":{}}`
	file := filepath.Join(dir, resourceStateFile)
	if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	w := r.watch(dir)
	r.diskUsed = 99
	r.advance(w, 0)
	r.advance(w, 6*time.Minute)
	if len(r.sent) != 1 {
		t.Fatalf("sent %v", r.types())
	}
	if got, _ := os.ReadFile(file); string(got) != doc {
		t.Fatalf("the file changed: %s", got)
	}
}

func TestResourceWatchWaitsForUsableSettingsAndNeverReplacesTheFile(t *testing.T) {
	dir, r := t.TempDir(), newResourceRig()
	const doc = `{"schema":1,"disk":{"warning":99,"critical":50}}`
	file := filepath.Join(dir, resourceSettingsFile)
	if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	w := r.watch(dir)
	r.diskUsed = 99
	r.advance(w, 0)
	r.advance(w, 10*time.Minute)
	if on, _ := w.snapshot(); on || len(r.sent) != 0 {
		t.Fatalf("running with unusable settings: %v", r.types())
	}
	if got, _ := os.ReadFile(file); string(got) != doc {
		t.Fatalf("the file changed: %s", got)
	}
	// Once the file is fixed the next look runs the watch, with the stored values.
	good := `{"schema":1,"disk":{"warning":50,"critical":98,"duration_seconds":0},"inodes":{"warning":85,"critical":95},` +
		`"memory":{"warning":90,"critical":95},"load":{"warning":1.5,"critical":2},"forecast":{"enabled":false,"horizon_days":7}}`
	if err := os.WriteFile(file, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	r.advance(w, time.Second)
	r.advance(w, time.Second)
	if on, _ := w.snapshot(); !on || len(r.sent) != 1 || r.sent[0].Type != notifier.EventResourceCritical {
		t.Fatalf("on %v, sent %v", on, r.types())
	}
}

func TestResourceCommandsReadSetAndListTheActiveSituations(t *testing.T) {
	e := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(dir string, c *Config) {
		c.resourceTicker = noTicks
		c.usage = &usage.Source{Statfs: func(string) (usage.FSStat, error) { return usage.FSStat{}, nil }, ProcRoot: dir}
	})
	var got control.HostResourceAlertSettings
	if err := e.do(control.HostResourceAlertsSettingsCommand, nil, &got); err != nil || got != resourcealert.DefaultSettings() {
		t.Fatalf("settings %+v, %v", got, err)
	}
	warn, secs, days := 70.0, 60, 14
	args := control.HostResourceAlertsSetArgs{Disk: &control.HostResourceRuleChange{Warning: &warn, DurationSeconds: &secs}, ForecastHorizonDays: &days}
	if err := e.do(control.HostResourceAlertsSetCommand, args, &got); err != nil {
		t.Fatal(err)
	}
	want := resourcealert.DefaultSettings()
	want.Disk.Warning, want.Disk.DurationSeconds, want.Forecast.HorizonDays = 70, 60, 14
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// Out of range is refused and changes nothing; an empty or unknown request is a bad one.
	bad := 99.0
	wantCode(t, e.do(control.HostResourceAlertsSetCommand, control.HostResourceAlertsSetArgs{Disk: &control.HostResourceRuleChange{Warning: &bad}}, nil), control.CodeBadRequest)
	wantCode(t, e.do(control.HostResourceAlertsSetCommand, control.HostResourceAlertsSetArgs{}, nil), control.CodeBadRequest)
	wantCode(t, e.do(control.HostResourceAlertsSetCommand, map[string]any{"disk": map[string]any{"warning": 1}, "x": 1}, nil), control.CodeBadRequest)
	var after control.HostResourceAlertSettings
	if err := e.do(control.HostResourceAlertsSettingsCommand, nil, &after); err != nil || after != want {
		t.Fatalf("after %+v, %v", after, err)
	}
	var res control.HostResourceAlertsResult
	for range 400 {
		if err := e.do(control.HostResourceAlertsCommand, nil, &res); err == nil && res.Running {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !res.Running || res.Active == nil || len(res.Active) != 0 {
		t.Fatalf("result %+v", res)
	}
}

func TestOnlyRootChangesTheResourceSettings(t *testing.T) {
	var peer atomic.Uint32
	e := startAs(t, &peer)
	on := true
	for uid, code := range map[uint32]string{4100: control.CodeNotRoot, 4102: control.CodeNotAdmin} {
		peer.Store(uid)
		wantCode(t, e.do(control.HostResourceAlertsSetCommand, control.HostResourceAlertsSetArgs{ForecastEnabled: &on}, nil), code)
	}
	peer.Store(4100)
	if err := e.do(control.HostResourceAlertsSettingsCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestUnusableResourceSettingsFileIsNamedAndNeverReplaced(t *testing.T) {
	const doc = `{"schema":2}`
	var file string
	e := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(dir string, c *Config) {
		file = filepath.Join(dir, resourceSettingsFile)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		c.resourceTicker = noTicks
	})
	err := e.do(control.HostResourceAlertsSettingsCommand, nil, nil)
	if ce, ok := err.(*control.Error); !ok || !strings.Contains(ce.Message, file) {
		t.Fatalf("err %v", err)
	}
	on := true
	wantCode(t, e.do(control.HostResourceAlertsSetCommand, control.HostResourceAlertsSetArgs{ForecastEnabled: &on}, nil), control.CodeInternal)
	var res control.HostResourceAlertsResult
	if err := e.do(control.HostResourceAlertsCommand, nil, &res); err != nil || res.Running || res.Active == nil {
		t.Fatalf("result %+v, %v", res, err)
	}
	if got, _ := os.ReadFile(file); string(got) != doc {
		t.Fatalf("the file changed: %s", got)
	}
}
