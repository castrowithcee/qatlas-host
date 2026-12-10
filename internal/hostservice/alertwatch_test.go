package hostservice

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

type alertRig struct {
	failed []hostservices.Service
	kills  []roothelper.OOMEvent
	asked  []time.Time
	now    time.Time
	sent   []notifier.Event
}

func (r *alertRig) watch(dir string) *alertWatch {
	return &alertWatch{
		failed: func(context.Context) ([]hostservices.Service, error) { return r.failed, nil },
		oom: func(_ context.Context, since time.Time) (roothelper.OOMEvents, error) {
			r.asked = append(r.asked, since)
			var res roothelper.OOMEvents
			for _, e := range r.kills {
				if !e.Time.Before(since.Truncate(time.Second)) {
					res.Events = append(res.Events, e)
				}
			}
			return res, nil
		},
		now: func() time.Time { return r.now }, state: dir, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool { r.sent = append(r.sent, ev); return true }}
}

func (r *alertRig) types() (out []string) {
	for _, e := range r.sent {
		out = append(out, e.Type+" "+e.Unit)
	}
	return out
}

func newAlertRig() *alertRig {
	return &alertRig{now: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)}
}

func TestAlertWatchReportsAFailedServiceOnceAndItsRecovery(t *testing.T) {
	dir, ctx, r := t.TempDir(), context.Background(), newAlertRig()
	w := r.watch(dir)
	w.look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("sent %v", r.types())
	}
	at := r.now.Add(-time.Minute)
	r.failed = []hostservices.Service{{Unit: "demo-app.service", State: hostservices.StateFailed, Since: at}}
	w.look(ctx)
	w.look(ctx)
	// A restart of the host service is not a new failure.
	r.watch(dir).look(ctx)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventServiceFailed || !r.sent[0].Since.Equal(at) {
		t.Fatalf("sent %+v", r.sent)
	}

	r.failed = nil
	w.look(ctx)
	w.look(ctx)
	if len(r.sent) != 2 || r.sent[1].Type != notifier.EventServiceRecovered || r.sent[1].Unit != "demo-app.service" || !r.sent[1].Since.Equal(at) {
		t.Fatalf("sent %+v", r.sent)
	}

	// The same service failing again is a new failure.
	r.failed = []hostservices.Service{{Unit: "demo-app.service", State: hostservices.StateFailed, Since: r.now}}
	w.look(ctx)
	if len(r.sent) != 3 || r.sent[2].Type != notifier.EventServiceFailed {
		t.Fatalf("sent %v", r.types())
	}
}

func TestAlertWatchRecoversAfterARestartOfTheHostService(t *testing.T) {
	dir, ctx, r := t.TempDir(), context.Background(), newAlertRig()
	r.failed = []hostservices.Service{{Unit: "demo-app.service", Since: r.now}}
	r.watch(dir).look(ctx)
	r.failed = nil
	r.watch(dir).look(ctx)
	if got := r.types(); len(got) != 2 || got[1] != "service-recovered demo-app.service" {
		t.Fatalf("sent %v", got)
	}
}

func TestAlertWatchReportsAKillOnceAndNotTheHistoryBeforeItsStart(t *testing.T) {
	dir, ctx, r := t.TempDir(), context.Background(), newAlertRig()
	r.kills = []roothelper.OOMEvent{{Time: r.now.Add(-time.Hour), Program: "old", Service: "old.service"}}
	w := r.watch(dir)
	w.look(ctx)
	if len(r.sent) != 0 {
		t.Fatalf("history was reported: %+v", r.sent)
	}
	r.now = r.now.Add(time.Minute)
	kill := roothelper.OOMEvent{Time: r.now.Add(-time.Second), Program: "demo", Service: "demo-app.service"}
	r.kills = append(r.kills, kill)
	w.look(ctx)
	w.look(ctx)
	r.watch(dir).look(ctx)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventOOMKilled || r.sent[0].Program != "demo" || r.sent[0].Unit != "demo-app.service" || !r.sent[0].Since.Equal(kill.Time) {
		t.Fatalf("sent %+v", r.sent)
	}

	// A second kill within the same second is its own event, and neither is repeated.
	r.kills = append(r.kills, roothelper.OOMEvent{Time: kill.Time.Add(300 * time.Millisecond), Program: "other"})
	w.look(ctx)
	r.watch(dir).look(ctx)
	if len(r.sent) != 2 || r.sent[1].Program != "other" {
		t.Fatalf("sent %+v", r.sent)
	}
}

func TestAlertWatchReadsAtMostADayBackAfterALongStop(t *testing.T) {
	dir, ctx, r := t.TempDir(), context.Background(), newAlertRig()
	doc := `{"schema":1,"oom_since":` + "1" + `}`
	if err := os.WriteFile(filepath.Join(dir, alertFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	r.watch(dir).look(ctx)
	if len(r.asked) != 1 || !r.asked[0].Equal(r.now.Add(-alertMaxAge)) {
		t.Fatalf("asked %v", r.asked)
	}
}

func TestAlertRecordWithUnknownFormatNumberIsKept(t *testing.T) {
	dir, ctx, r := t.TempDir(), context.Background(), newAlertRig()
	path := filepath.Join(dir, alertFile)
	doc := `{"schema":2,"failed":{"demo-app.service":0}}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	r.failed = []hostservices.Service{{Unit: "demo-app.service"}}
	r.watch(dir).look(ctx)
	if len(r.sent) != 1 {
		t.Fatalf("sent %v", r.types())
	}
	if got, _ := os.ReadFile(path); string(got) != doc {
		t.Fatalf("the record changed: %q", got)
	}
}

func TestAlertsReadGivesTheKillsOfTheLastDayFromTheWatchWithoutTheHelper(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var asked atomic.Int32
	e := startWith(t, func(net.Conn) (uint32, error) { return 4100, nil }, func(c *Config) {
		c.notifySender = &fakeSender{}
		c.helperSocket = filepath.Join(t.TempDir(), "none.sock") // the helper cannot be reached: a read must not need it
		c.FailedServices = func(context.Context) ([]hostservices.Service, error) { return nil, nil }
		c.oomEvents = func(context.Context, time.Time) (roothelper.OOMEvents, error) {
			asked.Add(1)
			return roothelper.OOMEvents{Events: []roothelper.OOMEvent{
				{Time: now.Add(-25 * time.Hour), Program: "ancient"},
				{Time: now.Add(-time.Hour), Program: "demo\x1b[31m", Service: "demo-app.service"}}}, nil
		}
	})
	var res control.HostAlertsResult
	deadline := time.Now().Add(5 * time.Second)
	for len(res.OOM) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the watch did not make its first look")
		}
		if err := e.do(control.HostAlertsCommand, nil, &res); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(res.OOM) != 1 || res.OOM[0].Program != "demo?[31m" || res.OOM[0].Service != "demo-app.service" {
		t.Fatalf("oom = %+v", res.OOM)
	}
	if err := e.do(control.HostAlertsCommand, nil, &res); err != nil || asked.Load() != 1 {
		t.Fatalf("err %v, the helper was asked %d times", err, asked.Load())
	}
	for _, en := range e.entries(t) {
		if en.Entry.Action != auditlog.OperationAlertsRead || en.Entry.Result != auditlog.ResultSuccess {
			t.Fatalf("entry = %+v", en.Entry)
		}
	}
	if len(e.entries(t)) == 0 {
		t.Fatal("no entry in the action log")
	}
}

func TestAlertsReadForAControlStationHoldsOnlyTimeProgramAndService(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s := &server{alerts: &alertWatch{now: func() time.Time { return now },
		recent: []roothelper.OOMEvent{{Time: now.Add(-time.Hour), Program: "demo", Service: "demo-app.service"}}}}
	got, err := s.alertsRead(&call{forStation: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	if want := `{"oom":[{"time":"2026-01-02T02:04:05Z","program":"demo","service":"demo-app.service"}]}`; string(raw) != want {
		t.Fatalf("answer = %s", raw)
	}
}
