package roothelper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// revertHost is an invented host: demo-set sets a value, every other command is recorded only, and systemctl fails
// when failCtl names its verb.
type revertHost struct {
	values  map[string]string
	calls   []string
	failCtl string
	// failSet makes setting this value fail, and kill ends the process right after a value was set.
	failSet string
	kill    bool
}

func (h *revertHost) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	h.calls = append(h.calls, c.Display())
	switch c.Argv[0] {
	case "demo-set":
		if h.failSet == c.Argv[2] {
			return nil, errors.New("exit status 1")
		}
		h.values[c.Argv[1]] = c.Argv[2]
		if h.kill {
			panic("killed")
		}
	case "systemctl":
		if c.Argv[1] == h.failCtl {
			return []byte("simulated"), errors.New("exit status 1")
		}
	}
	return nil, nil
}

// revertFixture holds what survives a restart: the journal, the unit directory and the host. Each runner and
// helper it builds starts from these alone.
type revertFixture struct {
	host    *revertHost
	journal string
	units   string
	stamps  string
	clock   time.Time
	kept    [][]int
	log     bytes.Buffer
}

func newRevertFixture(t *testing.T) *revertFixture {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"system", "timers"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &revertFixture{host: &revertHost{values: map[string]string{"alpha": "old"}},
		journal: filepath.Join(dir, "qhost-host", "journal"), units: filepath.Join(dir, "system"),
		stamps: filepath.Join(dir, "timers"), clock: testNow}
}

func (f *revertFixture) orders() Orders {
	return Orders{Dir: f.units, StampDir: f.stamps, Exec: f.host}
}

func (f *revertFixture) runner(t *testing.T) *hostchange.Runner {
	t.Helper()
	j, err := hostchange.OpenJournal(f.journal, os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	reg := hostchange.NewRegistry()
	err = reg.Register(hostchange.Definition{
		ID: "demo.set",
		Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Set alpha.", Commands: []hostchange.Command{{Argv: []string{"demo-set", "alpha", args[0]}}},
				Capture: func(context.Context) (json.RawMessage, error) { return json.Marshal(f.host.values["alpha"]) }}, nil
		},
		Inverse: func(prev json.RawMessage) (hostchange.Plan, error) {
			var old string
			if err := json.Unmarshal(prev, &old); err != nil {
				return hostchange.Plan{}, err
			}
			return hostchange.Plan{Sentence: "Put alpha back.", Commands: []hostchange.Command{{Argv: []string{"demo-set", "alpha", old}}}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &hostchange.Runner{Registry: reg, Journal: j, Exec: f.host, Now: func() time.Time { return f.clock },
		OrderRevert: f.orders().Add, CancelRevert: f.orders().Remove}
}

func (f *revertFixture) helper(t *testing.T) *Helper {
	return &Helper{Log: &f.log, Orders: f.orders(),
		Restrict: func(keep []int) error { f.kept = append(f.kept, keep); return nil },
		Changes:  func() (*hostchange.Runner, error) { return f.runner(t), nil }}
}

// apply changes alpha to new with a deadline of ten minutes.
func (f *revertFixture) apply(t *testing.T) hostchange.Entry {
	t.Helper()
	r := f.runner(t)
	r.RevertAfter = 10 * time.Minute
	res, err := r.Apply(context.Background(), "demo.set", []string{"new"}, nil)
	if err != nil || res.Entry.Result != hostchange.ResultApplied {
		t.Fatalf("%+v %v", res, err)
	}
	return res.Entry
}

func (f *revertFixture) orderFiles(id string) []string {
	s, tm, w := f.orders().paths(id)
	var there []string
	for _, p := range []string{s, tm, w, f.orders().stamp(id)} {
		if _, err := os.Lstat(p); err == nil {
			there = append(there, p)
		}
	}
	return there
}

func TestOrderSurvivesARestartAndTakesTheChangeBack(t *testing.T) {
	f := newRevertFixture(t)
	e := f.apply(t)
	name := orderPrefix + e.ID
	service, timer, wants := f.orders().paths(e.ID)
	timerText, _ := os.ReadFile(timer)
	for _, line := range []string{"OnCalendar=2026-03-01 12:10:00 UTC", "Persistent=true", "WantedBy=timers.target"} {
		if !strings.Contains(string(timerText), line+"\n") {
			t.Errorf("the timer lacks %q:\n%s", line, timerText)
		}
	}
	if serviceText, _ := os.ReadFile(service); !strings.Contains(string(serviceText), "ExecStart=/usr/local/bin/qhost root-helper revert "+e.ID+"\n") {
		t.Errorf("service:\n%s", serviceText)
	}
	if target, err := os.Readlink(wants); err != nil || target != timer {
		t.Errorf("the timer is not started at boot: %q %v", target, err)
	}
	if got := strings.Join(f.host.calls, "|"); got != "systemctl daemon-reload|systemctl restart "+name+".timer|demo-set alpha new|systemctl daemon-reload|systemctl restart "+name+".timer" {
		t.Errorf("calls %s", got)
	}

	// The restart: nothing but the files is left, and the host was down when the deadline passed.
	f.host.calls = nil
	f.clock = testNow.Add(3 * time.Hour)
	if err := f.helper(t).Revert(context.Background(), e.ID); err != nil {
		t.Fatalf("%v; log %s", err, f.log.String())
	}
	if f.host.values["alpha"] != "old" {
		t.Errorf("not taken back: %v", f.host.values)
	}
	if left := f.orderFiles(e.ID); len(left) != 0 {
		t.Errorf("order files left: %v", left)
	}
	if got := strings.Join(f.host.calls, "|"); got != "demo-set alpha old|systemctl stop "+name+".timer|systemctl daemon-reload" {
		t.Errorf("calls %s", got)
	}
	if !reflect.DeepEqual(f.kept, [][]int{revertCaps}) {
		t.Errorf("restricted to %v", f.kept)
	}
}

func TestRevertRefusesAnEntryWithoutOpenDeadline(t *testing.T) {
	f := newRevertFixture(t)
	e := f.apply(t)
	r := f.runner(t)
	if _, err := r.Undo(context.Background(), e.ID); err != nil {
		t.Fatal(err)
	}
	f.host.values["alpha"] = "set by hand"
	f.clock = testNow.Add(time.Hour)
	if err := f.helper(t).Revert(context.Background(), e.ID); !errors.Is(err, hostchange.ErrNoOpenRevert) {
		t.Fatalf("undone entry: %v", err)
	}
	if f.host.values["alpha"] != "set by hand" || len(f.orderFiles(e.ID)) != 0 {
		t.Errorf("values %v, order files %v", f.host.values, f.orderFiles(e.ID))
	}
	if err := f.helper(t).Revert(context.Background(), "../../etc/passwd"); !errors.Is(err, errInvalid) || len(f.kept) != 1 {
		t.Errorf("invalid id: %v, restricted %d times", err, len(f.kept))
	}
}

func TestRevertBeforeTheDeadlineKeepsTheOrder(t *testing.T) {
	f := newRevertFixture(t)
	e := f.apply(t)
	if err := f.helper(t).Revert(context.Background(), e.ID); err != nil || !strings.Contains(f.log.String(), "stays: the deadline") {
		t.Fatalf("before the deadline: %v, log %s", err, f.log.String())
	}
	if f.host.values["alpha"] != "new" || len(f.orderFiles(e.ID)) != 3 {
		t.Errorf("values %v, order files %v", f.host.values, f.orderFiles(e.ID))
	}
}

func TestFailedOrderLeavesNoFilesAndRunsNothing(t *testing.T) {
	f := newRevertFixture(t)
	f.host.failCtl = "restart"
	r := f.runner(t)
	r.RevertAfter = 10 * time.Minute
	if _, err := r.Apply(context.Background(), "demo.set", []string{"new"}, nil); err == nil || f.host.values["alpha"] != "old" {
		t.Fatalf("%v, values %v", err, f.host.values)
	}
	if left, _ := filepath.Glob(f.units + "/*/*"); len(left) != 0 {
		t.Errorf("order files left: %v", left)
	}
	if left, _ := filepath.Glob(f.units + "/qhost*"); len(left) != 0 {
		t.Errorf("order files left: %v", left)
	}
}

// An order that is there still fires when it cannot be moved.
func TestOrderIsMovedAndStaysWhenMovingFails(t *testing.T) {
	f := newRevertFixture(t)
	const id = "20300102T030405.000000Z-abcdef"
	for _, failCtl := range []string{"", "", "restart"} {
		f.host.failCtl = failCtl
		if err := f.orders().Add(context.Background(), id, testNow.Add(time.Hour), true); (err != nil) != (failCtl != "") {
			t.Fatalf("%q: %v", failCtl, err)
		}
		if got := f.orderFiles(id); len(got) != 3 {
			t.Errorf("%q: order files %v", failCtl, got)
		}
	}
}

func TestFailedChangeLeavesNoOrder(t *testing.T) {
	f := newRevertFixture(t)
	f.host.failSet = "new"
	r := f.runner(t)
	r.RevertAfter = 10 * time.Minute
	res, err := r.Apply(context.Background(), "demo.set", []string{"new"}, nil)
	if err != nil || res.Entry.Result != hostchange.ResultFailed || res.Warning != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if left := f.orderFiles(res.Entry.ID); len(left) != 0 {
		t.Errorf("order files left: %v", left)
	}
}

// killed ends a change like the end of its process: after its command and before anything else.
func (f *revertFixture) killed(t *testing.T) hostchange.Entry {
	t.Helper()
	r := f.runner(t)
	r.RevertAfter = 10 * time.Minute
	f.host.kill = true
	func() {
		defer func() { _ = recover() }()
		_, _ = r.Apply(context.Background(), "demo.set", []string{"new"}, nil)
	}()
	f.host.kill = false
	list, err := r.Journal.List()
	if err != nil || len(list) != 1 || list[0].Result != hostchange.ResultPending || f.host.values["alpha"] != "new" {
		t.Fatalf("%+v %v, values %v", list, err, f.host.values)
	}
	return list[0]
}

func TestChangeWhoseProcessEndedIsTakenBackAlsoAfterARestart(t *testing.T) {
	f := newRevertFixture(t)
	e := f.killed(t)
	if left := f.orderFiles(e.ID); len(left) != 3 {
		t.Fatalf("order files %v", left)
	}
	f.clock = testNow.Add(3 * time.Hour)
	if err := f.helper(t).Revert(context.Background(), e.ID); err != nil || f.host.values["alpha"] != "old" {
		t.Fatalf("%v, values %v", err, f.host.values)
	}
	if left := f.orderFiles(e.ID); len(left) != 0 {
		t.Errorf("order files left: %v", left)
	}
}

// The deadline can pass while the change still runs. The order must then outlive this run of the helper, the end of the
// host included: the timer fires again, and its stamp no longer says that it fired.
func TestRevertWhileAChangeRunsKeepsTheOrder(t *testing.T) {
	f := newRevertFixture(t)
	e := f.killed(t)
	stamp := f.orders().stamp(e.ID)
	if err := os.WriteFile(stamp, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.clock = testNow.Add(time.Hour)
	unlock, err := f.runner(t).Journal.Lock()
	if err != nil {
		t.Fatal(err)
	}
	h := f.helper(t)
	h.Changes = func() (*hostchange.Runner, error) {
		r := f.runner(t)
		r.LockWait = time.Millisecond
		return r, nil
	}
	if err := h.Revert(context.Background(), e.ID); err != nil || f.host.values["alpha"] != "new" || len(f.orderFiles(e.ID)) != 4 {
		t.Fatalf("%v, values %v, order files %v", err, f.host.values, f.orderFiles(e.ID))
	}
	if fi, err := os.Stat(stamp); err != nil || !fi.ModTime().Before(e.Time) {
		t.Errorf("stamp %v %v", fi, err)
	}
	_, timer, _ := f.orders().paths(e.ID)
	if text, _ := os.ReadFile(timer); !strings.Contains(string(text), "\nOnUnitInactiveSec=5min\n") {
		t.Errorf("the timer fires only once:\n%s", text)
	}
	unlock()
	if err := h.Revert(context.Background(), e.ID); err != nil || f.host.values["alpha"] != "old" || len(f.orderFiles(e.ID)) != 0 {
		t.Fatalf("%v, values %v, order files %v", err, f.host.values, f.orderFiles(e.ID))
	}
}

func TestSocketDoesNotOfferRevert(t *testing.T) {
	f := newFixture(t)
	if resp, _ := f.serve(t, `{"task":"revert","args":{"id":"20300102T030405.000000Z-abcdef"}}`); resp.Error != CodeUnknownTask {
		t.Fatalf("answer %+v", resp)
	}
}

// The unit of an order must leave the helper every capability the task keeps, and CAP_SETPCAP to lower the rest.
func TestRevertUnitAllowsTheCapabilitiesOfTheTask(t *testing.T) {
	names := map[int]string{unix.CAP_AUDIT_WRITE: "CAP_AUDIT_WRITE", unix.CAP_CHOWN: "CAP_CHOWN",
		unix.CAP_DAC_OVERRIDE: "CAP_DAC_OVERRIDE", unix.CAP_DAC_READ_SEARCH: "CAP_DAC_READ_SEARCH", unix.CAP_FOWNER: "CAP_FOWNER",
		unix.CAP_FSETID: "CAP_FSETID", unix.CAP_KILL: "CAP_KILL", unix.CAP_NET_ADMIN: "CAP_NET_ADMIN", unix.CAP_NET_RAW: "CAP_NET_RAW"}
	want := []string{}
	for _, c := range taskCaps[TaskRevert] {
		want = append(want, names[c])
	}
	want = append(want, "CAP_SETPCAP")
	if !strings.Contains(revertService, "\nCapabilityBoundingSet="+strings.Join(want, " ")+"\n") {
		t.Fatalf("the unit does not allow exactly %v:\n%s", want, revertService)
	}
}

// The helper takes the firewall of the host back and must open no connection: the host's network, netlink only.
func TestRevertUnitReachesTheHostFirewallWithoutIPSockets(t *testing.T) {
	if !strings.Contains(revertService, "\nRestrictAddressFamilies=AF_UNIX AF_NETLINK\n") {
		t.Errorf("the unit allows other socket families:\n%s", revertService)
	}
	if strings.Contains(revertService, "PrivateNetwork") {
		t.Errorf("the unit must use the network of the host:\n%s", revertService)
	}
}

func TestRefreshServicesRenewsOnlyStaleServicesOfOpenOrders(t *testing.T) {
	f := newRevertFixture(t)
	o := f.orders()
	const id, gone = "20300102T030405.000000Z-abcdef", "20300102T030406.000000Z-123456"
	if err := o.Add(context.Background(), id, testNow.Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	service, timer, _ := o.paths(id)
	if stale, err := o.StaleServices(); err != nil || len(stale) != 0 {
		t.Fatalf("current service: %v %v", stale, err)
	}
	if err := os.WriteFile(service, []byte("[Service]\nPrivateNetwork=yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	timerBefore, _ := os.ReadFile(timer)
	// A service file without a timer is no open order.
	orphan, _, _ := o.paths(gone)
	if err := os.WriteFile(orphan, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if stale, err := o.StaleServices(); err != nil || !reflect.DeepEqual(stale, []string{service}) {
		t.Fatalf("stale %v %v", stale, err)
	}
	if err := o.RefreshServices(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(service); string(got) != fmt.Sprintf(revertService, id) {
		t.Errorf("service:\n%s", got)
	}
	if got, _ := os.ReadFile(timer); string(got) != string(timerBefore) {
		t.Errorf("the timer changed:\n%s", got)
	}
	if got, _ := os.ReadFile(orphan); string(got) != "old" {
		t.Errorf("a file without an order changed: %s", got)
	}
}

func TestRevertLeavesAConfirmedChangeAndRemovesItsOrder(t *testing.T) {
	f := newRevertFixture(t)
	e := f.apply(t)
	if _, err := f.runner(t).Confirm(e.ID, func() (time.Time, error) { return e.RevertOrderedAt.Add(time.Minute), nil }); err != nil {
		t.Fatal(err)
	}
	stamp := f.orders().stamp(e.ID)
	if err := os.WriteFile(stamp, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.clock = e.RevertAt.Add(time.Hour)
	if err := f.helper(t).Revert(context.Background(), e.ID); !errors.Is(err, hostchange.ErrNoOpenRevert) {
		t.Fatalf("confirmed entry: %v", err)
	}
	if f.host.values["alpha"] != "new" || len(f.orderFiles(e.ID)) != 0 {
		t.Errorf("values %v, order files %v", f.host.values, f.orderFiles(e.ID))
	}
}

func TestOrderNamesGiveTheJournalID(t *testing.T) {
	const id = "20300102T030405.000000Z-abcdef"
	files := OrderFiles(id)
	want := []string{"/etc/systemd/system/timers.target.wants/qhost-revert-" + id + ".timer", "/etc/systemd/system/qhost-revert-" + id + ".timer",
		"/etc/systemd/system/qhost-revert-" + id + ".service", "/var/lib/systemd/timers/stamp-qhost-revert-" + id + ".timer"}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files %q", files)
	}
	for _, f := range files {
		if got, ok := OrderID(filepath.Base(f)); !ok || got != id {
			t.Errorf("%s: %q %v", f, got, ok)
		}
	}
	for _, name := range []string{"qhost-revert-" + id, "qhost-revert-../x.timer", "qhost.service", "stamp-qhost-revert-x.timer", "qhost-revert-" + id + ".socket"} {
		if got, ok := OrderID(name); ok {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestReadOrdersListsTheTimersByDeadline(t *testing.T) {
	dir := t.TempDir()
	const early, late = "20300102T030405.000000Z-abcdef", "20300102T030406.000000Z-123456"
	o := Orders{Dir: dir, Exec: &revertHost{values: map[string]string{}}}
	at := time.Date(2030, 1, 2, 3, 20, 0, 0, time.UTC)
	for id, when := range map[string]time.Time{late: at.Add(time.Hour), early: at} {
		if err := o.Add(context.Background(), id, when, true); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"other.timer": "[Timer]\nOnCalendar=2030-01-02 03:00:00 UTC\n", "qhost-revert-bad.timer": "x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadOrders(dir)
	if err != nil || len(got) != 2 || got[0].ID != early || !got[0].At.Equal(at) || got[1].ID != late {
		t.Fatalf("orders %+v, err %v", got, err)
	}
	if want := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC); !got[0].Made.Equal(want) {
		t.Errorf("made %v, want %v", got[0].Made, want)
	}
	if none, err := ReadOrders(filepath.Join(dir, "missing")); err != nil || len(none) != 0 {
		t.Errorf("missing dir: %v, %v", none, err)
	}
}

// unfinished is what the one open order says of its change.
func (f *revertFixture) unfinished(t *testing.T) bool {
	t.Helper()
	got, err := ReadOrders(f.units)
	if err != nil || len(got) != 1 {
		t.Fatalf("orders %+v, %v", got, err)
	}
	return got[0].Unfinished
}

// The interface tells from the order alone whether a change can be confirmed.
func TestReadOrdersTellsWhetherTheChangeStands(t *testing.T) {
	t.Run("stands", func(t *testing.T) {
		f := newRevertFixture(t)
		f.apply(t)
		if f.unfinished(t) {
			t.Error("a change that stands reads as unfinished")
		}
	})
	t.Run("process ended", func(t *testing.T) {
		f := newRevertFixture(t)
		f.killed(t)
		if !f.unfinished(t) {
			t.Error("a change that was cut off reads as one that stands")
		}
	})
	t.Run("not restored", func(t *testing.T) {
		f := newRevertFixture(t)
		const id = "20300102T030405.000000Z-abcdef"
		for _, stands := range []bool{true, false} {
			if err := f.orders().Add(context.Background(), id, testNow, stands); err != nil {
				t.Fatal(err)
			}
		}
		if !f.unfinished(t) {
			t.Error("the moved order still says that the change stands")
		}
	})
	t.Run("deadline that cannot move", func(t *testing.T) {
		f := newRevertFixture(t)
		const id = "20300102T030405.000000Z-abcdef"
		if err := f.orders().Add(context.Background(), id, testNow, false); err != nil {
			t.Fatal(err)
		}
		f.host.failCtl = "restart"
		if err := f.orders().Add(context.Background(), id, testNow.Add(time.Hour), true); err == nil {
			t.Fatal("the order moved")
		}
		if !f.unfinished(t) {
			t.Error("a change that is taken back reads as one that stands")
		}
	})
	t.Run("order of an earlier release", func(t *testing.T) {
		f := newRevertFixture(t)
		e := f.killed(t)
		_, timer, _ := f.orders().paths(e.ID)
		text, err := os.ReadFile(timer)
		if err != nil {
			t.Fatal(err)
		}
		old := strings.Replace(string(text), stateUnfinished+"\n", "", 1)
		if err := os.WriteFile(timer, []byte(old), 0o644); err != nil || old == string(text) {
			t.Fatalf("%v, timer %s", err, text)
		}
		if f.unfinished(t) {
			t.Error("an order without a state does not read as before")
		}
	})
}
