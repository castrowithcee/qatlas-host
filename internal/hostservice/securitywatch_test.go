package hostservice

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// fingerprint is the SHA256 fingerprint of a key made for the test, so no test holds a key as text.
func fingerprint(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(pub)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

type secRig struct {
	now      time.Time
	events   []roothelper.AuthEvent
	pageSize int
	authErr  error
	keys     roothelper.SSHKeys
	admins   []string
	ports    []securityPort
	sent     []notifier.Event
}

func (r *secRig) hooks() securityHooks {
	return securityHooks{
		Auth: func(_ context.Context, since time.Time) (roothelper.AuthEvents, error) {
			var res roothelper.AuthEvents
			if r.authErr != nil {
				return res, r.authErr
			}
			for _, e := range r.events {
				if e.Time.Unix() < since.Unix() {
					continue
				}
				if r.pageSize > 0 && len(res.Events) == r.pageSize {
					res.Truncated = true
					break
				}
				res.Events = append(res.Events, e)
			}
			return res, nil
		},
		Keys:   func(context.Context) (roothelper.SSHKeys, error) { return r.keys, nil },
		Admins: func() ([]string, error) { return slices.Clone(r.admins), nil },
		Ports:  func() []securityPort { return r.ports },
	}
}

func (r *secRig) watch(t *testing.T, dir string) *securityWatch {
	t.Helper()
	store, err := securitystore.Open(filepath.Join(dir, securitystore.File))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &securityWatch{store: store, hooks: r.hooks(), now: func() time.Time { return r.now }, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		submit: func(ev notifier.Event) bool { r.sent = append(r.sent, ev); return true }}
}

func (r *secRig) types() (out []string) {
	for _, e := range r.sent {
		out = append(out, e.Type)
	}
	return out
}

func (r *secRig) login(ago time.Duration, user, from string, ok, root bool) {
	r.events = append(r.events, roothelper.AuthEvent{Time: r.now.Add(-ago), User: user, From: from, Success: ok, Root: root})
}

// advance moves the clock on, so the events a test adds afterwards come after the cursor of the first look.
func (r *secRig) advance() { r.now = r.now.Add(time.Hour) }

func newSecRig() *secRig {
	return &secRig{now: time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC),
		ports:  []securityPort{{"tcp", "0.0.0.0", 22}},
		admins: []string{"example-admin"}}
}

func (r *secRig) expect(t *testing.T, want ...string) {
	t.Helper()
	if got := r.types(); !slices.Equal(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	r.sent = nil
}

func TestSecurityWatchFirstLookRaisesNoAlarmAndLearnsTheBaseline(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	r.keys = roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "example-admin", Fingerprint: fingerprint(t)}}}
	// Everything a signal would report later is present before the first look.
	r.login(48*time.Hour, "example-admin", "192.0.2.10", true, false)
	r.login(47*time.Hour, "root", "192.0.2.11", true, true)
	for range failThreshold + 2 {
		r.login(time.Hour, "demo", "192.0.2.12", false, false)
	}
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.expect(t)
	if list, err := w.store.Recent(ctx, 10); err != nil || len(list) != 0 {
		t.Fatalf("history after the baseline: %v, %v", list, err)
	}
	// The origins of the baseline are known, so a login from them is nothing new.
	r.login(time.Minute, "example-admin", "192.0.2.10", true, false)
	w.look(ctx)
	r.expect(t)
}

func TestSecurityWatchBaselineSurvivesARestartAndReadsEveryPage(t *testing.T) {
	r, ctx, dir := newSecRig(), context.Background(), t.TempDir()
	r.pageSize = 2
	for i := range 5 {
		r.login(time.Duration(10-i)*time.Hour, "example-admin", "192.0.2."+string(rune('1'+i)), true, false)
	}
	r.watch(t, dir).look(ctx)
	r.expect(t)
	r.login(time.Minute, "example-admin", "192.0.2.5", true, false)
	r.watch(t, dir).look(ctx)
	r.expect(t)
}

func TestSecurityWatchWaitsForTheHelperBeforeItsBaseline(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	r.authErr = errors.New("no helper")
	r.login(time.Hour, "example-admin", "192.0.2.10", true, false)
	r.login(time.Hour, "root", "192.0.2.11", true, true)
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.authErr = nil
	w.look(ctx)
	r.expect(t)
}

func TestSecurityWatchReportsALoginFromAnUnknownOriginOnce(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	r.login(time.Hour, "example-admin", "192.0.2.10", true, false)
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.login(2*time.Minute, "example-admin", "2001:db8::7", true, false)
	r.login(time.Minute, "example-admin", "2001:DB8:0::7", true, false)
	w.look(ctx)
	w.look(ctx)
	r.expect(t, notifier.EventLoginNewOrigin)
	list, _ := w.store.Recent(ctx, 10)
	if len(list) != 1 || list[0].Address != "2001:db8::7" || list[0].User != "example-admin" || list[0].Known {
		t.Fatalf("history = %+v", list)
	}
}

func TestSecurityWatchReportsEveryLoginAsRoot(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	r.login(time.Hour, "root", "192.0.2.10", true, true)
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.login(2*time.Minute, "root", "192.0.2.10", true, true)
	r.login(time.Minute, "root", "192.0.2.10", true, true)
	w.look(ctx)
	r.expect(t, notifier.EventLoginRoot, notifier.EventLoginRoot)
}

func TestSecurityWatchReportsManyFailedLoginsFromOneAddressOncePerBurst(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.advance()
	for range failThreshold - 1 {
		r.login(5*time.Minute, "demo", "192.0.2.50", false, false)
	}
	w.look(ctx)
	r.expect(t) // below the threshold
	for range 5 {
		r.login(4*time.Minute, "demo", "192.0.2.50", false, false)
	}
	r.login(4*time.Minute, "demo", "192.0.2.51", false, false)
	w.look(ctx)
	r.expect(t, notifier.EventLoginFailures)
	if list, _ := w.store.Recent(ctx, 1); list[0].Count != failThreshold || list[0].Address != "192.0.2.50" {
		t.Fatalf("history = %+v", list)
	}
}

func TestSecurityWatchDoesNotCountFailuresThatAreFarApart(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.advance()
	for i := range failThreshold {
		r.login(time.Duration(i)*2*failWindow, "demo", "192.0.2.50", false, false)
	}
	w.look(ctx)
	r.expect(t)
}

func TestSecurityWatchReportsANewAdministrator(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.admins = append(r.admins, "example-newadmin")
	w.look(ctx)
	w.look(ctx)
	r.expect(t, notifier.EventAdminAdded)
	if r.sent = nil; true {
		r.admins = []string{"example-admin"}
		w.look(ctx)
		r.admins = append(r.admins, "example-newadmin")
		w.look(ctx) // an administrator who left and came back is new again
		r.expect(t, notifier.EventAdminAdded)
	}
}

func TestSecurityWatchReportsANewSSHKeyButNotOneOfAnUnreadableAccount(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	old, fresh := fingerprint(t), fingerprint(t)
	r.keys = roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "example-admin", Fingerprint: old}, {User: "example-other", Fingerprint: old}}}
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	// The account turns unreadable: its keys are not seen, and are not new when they are seen again.
	r.keys = roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "example-admin", Fingerprint: old}}, Unreadable: []string{"example-other"}}
	w.look(ctx)
	r.keys = roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "example-admin", Fingerprint: old}, {User: "example-other", Fingerprint: old}}}
	w.look(ctx)
	r.expect(t)
	r.keys.Keys = append(r.keys.Keys, roothelper.SSHKey{User: "example-admin", Fingerprint: fresh})
	w.look(ctx)
	r.expect(t, notifier.EventSSHKeyAdded)
	if list, _ := w.store.Recent(ctx, 1); list[0].User != "example-admin" || list[0].Detail != fresh {
		t.Fatalf("history = %+v", list)
	}
	// An incomplete list changes nothing.
	r.keys = roothelper.SSHKeys{Truncated: true}
	w.look(ctx)
	r.keys = roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "example-admin", Fingerprint: old}, {User: "example-other", Fingerprint: old}, {User: "example-admin", Fingerprint: fresh}}}
	w.look(ctx)
	r.expect(t)
}

func TestSecurityWatchReportsANewOpenPortOnlyOnce(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.ports = []securityPort{{"tcp", "0.0.0.0", 22}, {"tcp", "::", 22}, {"tcp", "127.0.0.1", 5432}, {"udp", "0.0.0.0", ephemeralUDPPort}, {"tcp", "0.0.0.0", 8080}}
	w.look(ctx)
	r.expect(t, notifier.EventPortOpened)
	if list, _ := w.store.Recent(ctx, 1); list[0].Detail != "tcp/8080" {
		t.Fatalf("history = %+v", list)
	}
	r.ports = r.ports[:1]
	w.look(ctx)
	r.ports = append(r.ports, securityPort{"tcp", "0.0.0.0", 8080})
	w.look(ctx)
	r.expect(t)
}

func TestSecurityWatchDoesNotReadAnEventTwiceAcrossRestartsInOneSecond(t *testing.T) {
	r, ctx, dir := newSecRig(), context.Background(), t.TempDir()
	r.watch(t, dir).look(ctx)
	r.advance()
	r.login(time.Minute, "root", "192.0.2.10", true, true)
	r.watch(t, dir).look(ctx)
	r.watch(t, dir).look(ctx)
	r.login(time.Minute, "root", "192.0.2.10", true, true) // a second login in the same second
	r.watch(t, dir).look(ctx)
	r.expect(t, notifier.EventLoginRoot, notifier.EventLoginNewOrigin, notifier.EventLoginRoot)
}

func TestSecurityEventsAreRecordedBeforeTheyAreSent(t *testing.T) {
	r, ctx := newSecRig(), context.Background()
	w := r.watch(t, t.TempDir())
	w.look(ctx)
	r.admins = append(r.admins, "example-newadmin")
	w.submit = func(ev notifier.Event) bool {
		if list, _ := w.store.Recent(ctx, 1); len(list) != 1 || list[0].Kind != ev.Type {
			t.Errorf("event %s was sent before it was stored: %+v", ev.Type, list)
		}
		return true
	}
	w.look(ctx)
}

// securityEnv starts the host service for peer with a security store that holds one anomaly of an unknown origin,
// a user name with an escape sequence in it, and no pending baseline work.
func securityEnv(t *testing.T, peer uint32) env {
	t.Helper()
	hooks := newSecRig().hooks()
	return startCfg(t, func(net.Conn) (uint32, error) { return peer, nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		store, err := securitystore.Open(filepath.Join(stateDir, securitystore.File))
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
		ctx := context.Background()
		if err := store.SeeOrigin(ctx, "192.0.2.77", at, false); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Add(ctx, securitystore.Anomaly{Time: at, Kind: securitystore.KindLoginNewOrigin, User: "demo\x1b[31m", Address: "192.0.2.77"}); err != nil {
			t.Fatal(err)
		}
		c.security = &hooks
	})
}

func TestSecurityCommandsReadAndMarkOrigins(t *testing.T) {
	e := securityEnv(t, 0)
	var res control.HostSecurityResult
	if err := e.do(control.HostSecurityCommand, nil, &res); err != nil || len(res.Anomalies) != 1 {
		t.Fatalf("read: %+v, %v", res, err)
	}
	if a := res.Anomalies[0]; a.Kind != notifier.EventLoginNewOrigin || a.User != "demo?[31m" || a.Address != "192.0.2.77" || a.Known {
		t.Fatalf("anomaly = %+v", a)
	}
	var out control.HostSecurityKnownResult
	if err := e.do(control.HostSecurityKnownCommand, control.HostSecurityKnownArgs{Address: "192.0.2.77"}, &out); err != nil || !out.Changed {
		t.Fatalf("mark: %+v, %v", out, err)
	}
	if err := e.do(control.HostSecurityKnownCommand, control.HostSecurityKnownArgs{Address: "192.0.2.77"}, &out); err != nil || out.Changed {
		t.Fatalf("mark again: %+v, %v", out, err)
	}
	res = control.HostSecurityResult{}
	if err := e.do(control.HostSecurityCommand, control.HostSecurityArgs{Limit: 1}, &res); err != nil || !res.Anomalies[0].Known {
		t.Fatalf("read after the mark: %+v, %v", res, err)
	}
	wantCode(t, e.do(control.HostSecurityKnownCommand, control.HostSecurityKnownArgs{Address: "example.test"}, &out), control.CodeInvalid)
	wantCode(t, e.do(control.HostSecurityCommand, control.HostSecurityArgs{Limit: control.HostSecurityMaxLimit + 1}, &res), control.CodeBadRequest)
	entries := e.entries(t)
	if last := entries[len(entries)-1].Entry; last.Action != auditlog.OperationSecurityRead {
		t.Fatalf("last entry = %+v", last)
	}
}

func TestSecurityCommandsRefuseWhoIsNotAnAdministrator(t *testing.T) {
	// Marking an origin changes what the watch reports, so it is a change: root only, as for every change of the
	// host service. An administrator may read, and a user outside the group may do neither.
	e := securityEnv(t, 4100)
	var res control.HostSecurityResult
	if err := e.do(control.HostSecurityCommand, nil, &res); err != nil || len(res.Anomalies) != 1 {
		t.Fatalf("read: %+v, %v", res, err)
	}
	var out control.HostSecurityKnownResult
	wantCode(t, e.do(control.HostSecurityKnownCommand, control.HostSecurityKnownArgs{Address: "192.0.2.77"}, &out), control.CodeNotRoot)
	e = securityEnv(t, 4102)
	wantCode(t, e.do(control.HostSecurityCommand, nil, &res), control.CodeNotAdmin)
	wantCode(t, e.do(control.HostSecurityKnownCommand, control.HostSecurityKnownArgs{Address: "192.0.2.77"}, &out), control.CodeNotAdmin)
}

func TestSecurityClearClosesASuspicionWithAReason(t *testing.T) {
	e := securityEnv(t, 0)
	var res control.HostSecurityResult
	var out control.HostSecurityClearResult
	wantCode(t, e.do(control.HostSecurityClearCommand, control.HostSecurityClearArgs{ID: 1, Reason: "  "}, &out), control.CodeInvalid)
	wantCode(t, e.do(control.HostSecurityClearCommand, control.HostSecurityClearArgs{ID: 1, Reason: "was me"}, &out), control.CodeInvalid)
	if err := e.do(control.HostSecurityCommand, nil, &res); err != nil || len(res.Suspicions) != 0 {
		t.Fatalf("read: %+v, %v", res, err)
	}
	wantCode(t, securityEnv(t, 4100).do(control.HostSecurityClearCommand, control.HostSecurityClearArgs{ID: 1, Reason: "was me"}, &out), control.CodeNotRoot)
}
