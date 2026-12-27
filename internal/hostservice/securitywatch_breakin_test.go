package hostservice

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const attacker = "192.0.2.50"

// breakInRig returns a watch after its baseline, at a time the events of the test come after.
func breakInRig(t *testing.T) (*secRig, *securityWatch, string) {
	t.Helper()
	r, dir := newSecRig(), t.TempDir()
	w := r.watch(t, dir)
	w.look(context.Background())
	r.now = r.now.Add(48 * time.Hour)
	return r, w, dir
}

// failures adds n failed logins hours before now, spread so they make no burst.
func (r *secRig) failures(n int, ago time.Duration, from string) {
	for i := range n {
		r.login(ago-time.Duration(i)*15*time.Minute, "demo", from, false, false)
	}
}

func openSuspicions(t *testing.T, w *securityWatch) []securitystore.Suspicion {
	t.Helper()
	list, err := w.store.OpenSuspicions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestBreakInNeedsTenFailuresInTheDayBefore(t *testing.T) {
	for name, c := range map[string]struct {
		n    int
		ago  time.Duration
		want bool
	}{
		"nine":          {9, 5 * time.Hour, false},
		"ten":           {10, 5 * time.Hour, true},
		"older than it": {10, 30 * time.Hour, false},
	} {
		t.Run(name, func(t *testing.T) {
			r, w, _ := breakInRig(t)
			r.failures(c.n, c.ago, attacker)
			r.login(time.Minute, "demo", attacker, true, false)
			begin := r.now.Add(-time.Minute + 123*time.Microsecond).UTC()
			last := &r.events[len(r.events)-1]
			last.Session, last.SessionStart = "42", begin
			w.look(context.Background())
			list := openSuspicions(t, w)
			if !c.want {
				r.expect(t, notifier.EventLoginNewOrigin)
				if len(list) != 0 {
					t.Fatalf("suspicions = %+v", list)
				}
				return
			}
			// The new origin of the same login is not reported on its own.
			r.expect(t, notifier.EventBreakInSuspicion)
			if len(list) != 1 || list[0].User != "demo" || list[0].Address != attacker || list[0].Failures != 10 ||
				list[0].Reason() != "10 failed logins in the 24 hours before" || list[0].Session != "42" || !list[0].SessionStart.Equal(begin) {
				t.Fatalf("suspicions = %+v", list)
			}
		})
	}
}

func TestBreakInFollowsABanOfTheAddressAndReportsOnce(t *testing.T) {
	r, w, _ := breakInRig(t)
	ctx := context.Background()
	w.hooks.Bans = func(context.Context) (control.SoftwareBansResult, error) {
		return control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: control.BanToolCrowdSec, State: control.BanStateOK}},
			Bans: []control.SoftwareBan{{Tool: control.BanToolCrowdSec, Jail: "cscli", Address: "192.0.2.0/28"}}}, nil
	}
	w.look(ctx)
	r.advance()
	r.login(time.Minute, "demo", "192.0.2.5", true, false)
	w.look(ctx)
	r.expect(t, notifier.EventBreakInSuspicion)
	if got := openSuspicions(t, w)[0].Reason(); got != "a ban by crowdsec in the 24 hours before" {
		t.Fatalf("reason = %q", got)
	}
	// A further login of the account from there opens nothing new while the first is open.
	r.login(30*time.Second, "demo", "192.0.2.5", true, false)
	w.look(ctx)
	r.expect(t)
	if len(openSuspicions(t, w)) != 1 {
		t.Fatal("a second suspicion was opened")
	}
}

func TestBreakInIsNotRaisedForAKnownAddress(t *testing.T) {
	r, w, _ := breakInRig(t)
	ctx := context.Background()
	if _, err := w.store.MarkKnown(ctx, attacker, r.now); err != nil {
		t.Fatal(err)
	}
	r.failures(12, 5*time.Hour, attacker)
	r.login(time.Minute, "demo", attacker, true, false)
	w.look(ctx)
	r.expect(t)
}

func TestBreakInOfAnAddressThatLoggedInBeforeAndSurvivesRestarts(t *testing.T) {
	r, w, dir := breakInRig(t)
	ctx := context.Background()
	r.login(20*time.Hour, "demo", attacker, true, false)
	w.look(ctx)
	r.expect(t, notifier.EventLoginNewOrigin)
	r.failures(10, 5*time.Hour, attacker)
	w.look(ctx)
	r.sent = nil
	r.login(time.Minute, "demo", attacker, true, false)
	r.watch(t, dir).look(ctx)
	r.expect(t, notifier.EventBreakInSuspicion)
	r.watch(t, dir).look(ctx)
	r.expect(t)
}

func TestBreakInBaselineOfAnUpdatedHostIsSilentAndLearnsTheFailures(t *testing.T) {
	r, ctx, dir := newSecRig(), context.Background(), t.TempDir()
	// A host that watched the logins before it kept the failed ones: only that baseline and the cursor exist.
	w := r.watch(t, dir)
	for key, v := range map[string]int64{"baseline.auth": 1, "auth.sec": r.now.Unix()} {
		if err := w.store.SetMeta(ctx, key, v); err != nil {
			t.Fatal(err)
		}
	}
	r.failures(10, 5*time.Hour, attacker)
	r.advance()
	r.login(time.Minute, "demo", attacker, true, false) // happened before the first look of the new version
	w.look(ctx)
	r.expect(t, notifier.EventLoginNewOrigin)
	if len(openSuspicions(t, w)) != 0 {
		t.Fatal("the first look raised a suspicion")
	}
	r.login(30*time.Second, "other", attacker, true, false)
	w.look(ctx)
	r.expect(t, notifier.EventBreakInSuspicion)
}
