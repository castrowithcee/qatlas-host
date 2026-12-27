package hostservice

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	kit "github.com/castrowithcee/qatlas-kit/auditlog"
	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
	"github.com/castrowithcee/qatlas-host/internal/stationrun/stationruntest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const (
	restartAction = "service.restart"
	orderNumber   = "0123456789abcdef0123456789abcdef"
)

// orderHost is a station runner and the user of the host service in front of it. The runner outlives a host service, as
// the one of systemd does.
type orderHost struct {
	*stationruntest.Host
	t    *testing.T
	peer atomic.Uint32
}

func newOrderHost(t *testing.T) *orderHost { return &orderHost{Host: stationruntest.New(t), t: t} }

// serve starts a host service with the stations office and lab in front of the runner. Its one channel selected events;
// afterwards its peer is the account of the role propose.
func (h *orderHost) serve(sender *fakeSender, tweak func(c *Config), events ...string) env {
	h.t.Helper()
	e := startCfg(h.t, func(net.Conn) (uint32, error) { return h.peer.Load(), nil }, func(_ string, c *Config) {
		helper, _ := fakeHelper(h.t, result(h.t, struct{}{}))
		c.helperSocket, c.stationRunnerSocket, c.orderPoll, c.notifySender = helper, h.Socket, 5*time.Millisecond, sender
		c.inviteTicker = func(time.Duration) (<-chan time.Time, func()) { return nil, func() {} }
		writeStationKeys(h.t, c.stationHomes[control.StationRolePropose], "office", "lab")
		if tweak != nil {
			tweak(c)
		}
	})
	if len(events) > 0 {
		h.peer.Store(0)
		if err := e.do(control.NotifyAddCommand, inventedWebhook("hook", events...), nil); err != nil {
			h.t.Fatal(err)
		}
	}
	h.peer.Store(proposeUID)
	return e
}

func order(t *testing.T, station, action string) control.StationOrderArgs {
	t.Helper()
	data, err := json.Marshal(stationorder.Order{Number: orderNumber, Host: "h", Station: station, Action: action, Args: []string{"demo-web.service"},
		Expires: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	return control.StationOrderArgs{Order: data}
}

func (h *orderHost) order(e env, id string, args control.StationOrderArgs) (res control.StationOrderResult, err error) {
	err = ask(context.Background(), e.endpoint, id, control.StationOrderCommand, args, &res)
	return res, err
}

func (h *orderHost) status(e env, id string) (res control.StationOrderResult, err error) {
	err = ask(context.Background(), e.endpoint, id, control.StationOrderStatusCommand, control.StationOrderStatusArgs{Number: orderNumber}, &res)
	return res, err
}

// changes waits for the entry of the change an order made and returns all of them.
func changes(t *testing.T, e env) (got []auditlog.Entry) {
	t.Helper()
	testwait.Until(t, 10*time.Second, "the entry of the change", func() bool {
		got = nil
		for _, r := range e.entries(t) {
			if r.Entry.Action == auditlog.OperationHostChange {
				got = append(got, r.Entry)
			}
		}
		return len(got) > 0
	})
	return got
}

func allReported(t *testing.T, h *orderHost) {
	t.Helper()
	testwait.Until(t, 10*time.Second, "the runner to know the outcome was told", func() bool {
		open, err := h.Records.Open()
		return err == nil && len(open) == 0
	})
}

func stationMessages(sender *fakeSender) (got []kitnotify.Message) {
	for _, m := range sender.messages() {
		if m.msg.Event == notifier.EventStationAction {
			got = append(got, m.msg)
		}
	}
	return got
}

func TestAnOrderRunsAndIsLoggedAndToldOnce(t *testing.T) {
	h, sender := newOrderHost(t), &fakeSender{}
	e := h.serve(sender, nil, notifier.EventStationAction)
	res, err := h.order(e, "office", order(t, "office", restartAction))
	if err != nil || !reflect.DeepEqual(res, control.StationOrderResult{Number: orderNumber, State: control.StationOrderRunning}) {
		t.Fatalf("%+v, %v", res, err)
	}
	entry := changes(t, e)[0]
	if entry.Station != "office" || *entry.ClientUID != proposeUID || entry.Result != auditlog.ResultSuccess || entry.Host == nil || entry.Host.ActionID != restartAction {
		t.Errorf("entry %+v", entry)
	}
	allReported(t, h)
	if m := stationMessages(sender); len(m) != 1 || !strings.Contains(m[0].Text, "office") {
		t.Errorf("messages %+v", m)
	}
	if n := len(changes(t, e)); n != 1 || h.Commands() != "systemctl restart -- demo-web.service" {
		t.Errorf("%d entries, ran %q", n, h.Commands())
	}
	if res, err := h.status(e, "office"); err != nil || res.State != control.StationOrderDone {
		t.Errorf("status %+v, %v", res, err)
	}
	if _, err := h.status(e, "lab"); err == nil {
		t.Error("another station saw the order")
	} else {
		wantCode(t, err, control.CodeOrderUnknown)
	}
	_, err = h.order(e, "office", order(t, "office", restartAction))
	wantCode(t, err, control.CodeOrderUsed)
}

func TestARefusedOrderCarriesItsCodeAndRunsNothing(t *testing.T) {
	h := newOrderHost(t)
	e := h.serve(&fakeSender{}, nil)
	for code, args := range map[string]control.StationOrderArgs{
		control.CodeOrderInvalid:      {Order: []byte("{")},
		control.CodeOrderNotPermitted: order(t, "office", "service.stop"),
	} {
		_, err := h.order(e, "office", args)
		wantCode(t, err, code)
	}
	// The id is that of the forced command, so an order of another station is none of this one.
	_, err := h.order(e, "lab", order(t, "office", restartAction))
	wantCode(t, err, control.CodeOrderInvalid)
	if h.Commands() != "" {
		t.Errorf("ran %q", h.Commands())
	}
	for _, r := range e.entries(t) {
		if r.Entry.Action != auditlog.OperationStationOrder || r.Entry.ErrorCode == "" {
			t.Errorf("entry %+v", r.Entry)
		}
	}
}

func TestWithoutARunnerAnOrderNeedsAnApproval(t *testing.T) {
	h := newOrderHost(t)
	e := h.serve(&fakeSender{}, func(c *Config) { c.stationRunnerSocket += "-none" })
	_, err := h.order(e, "office", order(t, "office", restartAction))
	wantCode(t, err, control.CodeOrderUnavailable)
	_, err = h.status(e, "office")
	wantCode(t, err, control.CodeInternal)
}

// The host service stops while the order runs, and the next one logs and tells how it ended.
func TestTheOutcomeOfAnOrderOutlivesTheHostService(t *testing.T) {
	h, sender := newOrderHost(t), &fakeSender{}
	release := h.Hold(errors.New("exit status 1"))
	first := h.serve(sender, nil, notifier.EventStationAction)
	if _, err := h.order(first, "office", order(t, "office", restartAction)); err != nil {
		t.Fatal(err)
	}
	first.stop()
	release()
	testwait.Until(t, 10*time.Second, "the end of the order", func() bool {
		open, err := h.Records.Open()
		return err == nil && len(open) == 1 && open[0].State != control.StationOrderRunning
	})
	if m := stationMessages(sender); len(m) != 0 {
		t.Fatalf("told before the end: %+v", m)
	}
	h.peer.Store(proposeUID)
	e := h.serve(sender, func(c *Config) { c.StateDir = first.stateDir })
	e.stateDir = first.stateDir
	if entry := changes(t, e)[0]; entry.Station != "office" || entry.Result != auditlog.ResultFailure || entry.ErrorCode != codeChangeFailed {
		t.Errorf("entry %+v", entry)
	}
	allReported(t, h)
	if m := stationMessages(sender); len(m) != 1 || !strings.Contains(string(m[0].JSON), notifier.CauseActionFailed) {
		t.Errorf("messages %+v", m)
	}
}

func TestAnOutcomeNoChannelWantsIsLoggedAndDone(t *testing.T) {
	h, sender := newOrderHost(t), &fakeSender{}
	e := h.serve(sender, nil, notifier.EventFailed)
	if _, err := h.order(e, "office", order(t, "office", restartAction)); err != nil {
		t.Fatal(err)
	}
	changes(t, e)
	allReported(t, h)
	if m := stationMessages(sender); len(m) != 0 {
		t.Errorf("messages %+v", m)
	}
}

// memoryAudit fails its first entry.
type memoryAudit struct {
	calls   atomic.Int32
	entries []auditlog.Fields
}

func (m *memoryAudit) Append(f auditlog.Fields) error {
	if m.calls.Add(1) == 1 {
		return errors.New("the disk is full")
	}
	m.entries = append(m.entries, f)
	return f.Validate()
}

func TestAnEntryThatCannotBeWrittenIsTriedAgainAndToldOnlyThen(t *testing.T) {
	h := newOrderHost(t)
	if _, err := (stationrun.Client{Socket: h.Socket}).Run(t.Context(), "office", order(t, "office", restartAction).Order, nil); err != nil {
		t.Fatal(err)
	}
	audit := &memoryAudit{}
	s := &server{log: slog.New(slog.DiscardHandler), audit: audit, now: time.Now, drift: &profileWatch{}}
	s.orders = newStationOrders(Config{stationRunnerSocket: h.Socket}, s)
	round := func() (next time.Duration) {
		running := true
		testwait.Until(t, 10*time.Second, "the end of the order", func() bool { next, running = s.orders.round(t.Context()); return !running })
		return next
	}
	if next := round(); next != orderRetry || len(audit.entries) != 0 {
		t.Fatalf("next %v, entries %v", next, audit.entries)
	}
	if open, _ := h.Records.Open(); len(open) != 1 || open[0].Logged {
		t.Fatalf("open %+v", open)
	}
	if next := round(); next != 0 || len(audit.entries) != 1 {
		t.Fatalf("next %v, entries %v", next, audit.entries)
	}
	round()
	if open, err := h.Records.Open(); err != nil || len(open) != 0 || len(audit.entries) != 1 {
		t.Fatalf("open %+v, %v, entries %v", open, err, audit.entries)
	}
}

// retentionAudit writes every entry and cannot remove an expired day file.
type retentionAudit struct{ entries int }

func (r *retentionAudit) Append(auditlog.Fields) error {
	r.entries++
	return &kit.RetentionError{Err: errors.New("permission denied")}
}

func TestAnEntryIsWrittenOnceWhenOnlyOldDayFilesStay(t *testing.T) {
	audit := &retentionAudit{}
	o := newStationOrders(Config{}, &server{log: slog.New(slog.DiscardHandler), audit: audit, now: time.Now, drift: &profileWatch{}})
	out := stationrun.Outcome{Number: "0123456789abcdef", Station: "office", State: control.StationOrderFailed}
	o.settle(t.Context(), out)
	o.settle(t.Context(), out)
	if audit.entries != 1 {
		t.Fatalf("%d entries for one outcome", audit.entries)
	}
}

func TestAStationSeesOnlyItsOwnValidPermissions(t *testing.T) {
	h := newOrderHost(t)
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	line := stationkeys.Key{ID: "office", Type: key.Type(), Key: base64.StdEncoding.EncodeToString(key.Marshal())}
	end := time.Date(2026, 1, 11, 0, 0, 0, 0, time.UTC)
	e := h.serve(&fakeSender{}, func(c *Config) {
		file := filepath.Join(writeStationKeys(t, c.stationHomes[control.StationRolePropose], "lab"))
		f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteString(line.Line() + "\n")
			_ = f.Close()
		}
		if err == nil {
			err = os.Chmod(filepath.Dir(c.stationPermissions), 0o755)
		}
		if err == nil {
			err = stationperms.Change(c.stationPermissions, uint32(os.Getuid()), func([]stationperms.Permission) []stationperms.Permission {
				return []stationperms.Permission{{Station: "office", Key: line.Fingerprint(), Group: stationperms.GroupServices, Expires: "2026-01-10"},
					{Station: "lab", Key: line.Fingerprint(), Group: stationperms.GroupServices}}
			})
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	for id, want := range map[string][]control.StationPermission{
		"office": {{Group: stationperms.GroupServices, Actions: []string{restartAction}, Expires: &end}},
		// The permission of lab is for another key than the one it has.
		"lab": {},
	} {
		var got control.StationPermissionsResult
		if err := ask(context.Background(), e.endpoint, id, control.StationPermissionsCommand, nil, &got); err != nil || !reflect.DeepEqual(got.Groups, want) {
			t.Errorf("%s: %+v, %v", id, got, err)
		}
	}
}

func TestTheChannelsNameNoSettingOfARecipe(t *testing.T) {
	for want, out := range map[string]stationrun.Outcome{
		"caddy":            {Action: "recipe.configure", Args: []string{"caddy", "acme-email=example"}},
		"":                 {Action: "packages.upgrade", Args: []string{}},
		"demo-web.service": {Action: restartAction, Args: []string{"demo-web.service"}},
		"role":             {Action: "profile.receive", Args: control.StationProfileOrderArgs("role", "format: 1\n")},
	} {
		if got := targetOf(out); got != want {
			t.Errorf("%s: %q, want %q", out.Action, got, want)
		}
	}
}

func TestAnOrderThatFoundNothingToDoIsNoChange(t *testing.T) {
	audit := &memoryAudit{}
	s := &server{log: slog.New(slog.DiscardHandler), audit: audit, now: time.Now, drift: &profileWatch{}}
	s.orders = newStationOrders(Config{}, s)
	out := stationrun.Outcome{Number: orderNumber, Station: "office", Action: "packages.upgrade-security", State: control.StationOrderDone,
		Reason: control.OrderReasonNothing, Logged: true}
	if !s.orders.settle(t.Context(), out) || audit.calls.Load() != 0 {
		t.Errorf("%d entries", audit.calls.Load())
	}
}

func TestAProfileIsLoggedWithEachChangeItMade(t *testing.T) {
	orders := newStationOrders(Config{}, &server{now: time.Now})
	const id = "20300102T030405.000000Z-abcde"
	start := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	out := stationrun.Outcome{Number: orderNumber, Station: "office", Action: "profile.receive", Args: control.StationProfileOrderArgs("role", "x"),
		State: control.StationOrderFailed, Started: start, Ended: start.Add(time.Minute), JournalID: id + "1", Result: control.HostResultApplied,
		Profile: &stationrun.ProfileRun{Steps: []stationrun.ProfileStep{{Action: "recipe.install", JournalID: id + "2", Result: control.HostResultApplied},
			{Action: "area.on", JournalID: id + "3", Result: control.HostResultRestored}}}}
	var got []string
	for _, e := range orders.entries(out) {
		if e.Validate() != nil || e.Host == nil || e.Station != "office" {
			t.Fatalf("entry %+v", e)
		}
		got = append(got, strings.TrimSpace(e.Host.ActionID+" "+strings.TrimPrefix(e.Host.JournalID, id)+" "+e.Duration.String()+" "+e.ErrorCode))
	}
	if want := []string{"profile.receive 1 1m0s", "recipe.install 2 0s", "area.on 3 0s " + codeChangeRestored}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestTheTextOfAProfileReachesTheRunner(t *testing.T) {
	h := newOrderHost(t)
	e := h.serve(&fakeSender{}, nil)
	args := order(t, "office", restartAction)
	args.Profile = "format: 1\n"
	var refused *control.Error
	// Only the runner refuses a restart that comes with a profile.
	if _, err := h.order(e, "office", args); !errors.As(err, &refused) || refused.Code != control.CodeOrderInvalid || h.Commands() != "" {
		t.Errorf("%v, ran %q", err, h.Commands())
	}
}
