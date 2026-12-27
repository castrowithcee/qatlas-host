package hostchange

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// notCut are the reversible actions without an invented host in cutHosts, each with the reason.
var notCut = map[string]string{
	ActionCrowdSecUnban: "refuses a deadline; TestCrowdSecUnbanUndoThatStoppedRunsAgain stops its undo",
}

// TestEveryReversibleActionIsStoppedAnywhere keeps a new reversible action from coming without the proof that a deadline
// takes it back from every point at which its process can end: a host in cutHosts, or a reason in notCut.
func TestEveryReversibleActionIsStoppedAnywhere(t *testing.T) {
	covered := map[string]bool{}
	for name := range cutHosts() {
		action, _, _ := strings.Cut(name, ",")
		covered[action] = true
	}
	r := Default()
	var missing []string
	for _, id := range r.IDs() {
		d, _ := r.Lookup(id)
		reason, excepted := notCut[id]
		switch {
		case covered[id] && d.Inverse == nil:
			t.Errorf("%s has a host in cutHosts and is not reversible", id)
		case excepted && (covered[id] || d.Inverse == nil || reason == ""):
			t.Errorf("%s stands in notCut without need or without a reason", id)
		case d.Inverse != nil && !covered[id] && !excepted:
			missing = append(missing, id)
		}
		delete(covered, id)
	}
	if len(missing) > 0 {
		t.Errorf("reversible actions without a host in cutHosts: %s", strings.Join(missing, ", "))
	}
	if len(covered) > 0 {
		t.Errorf("cutHosts names unknown actions: %v", slices.Sorted(maps.Keys(covered)))
	}
}

var errMadeUp = errors.New("made-up failure")

// failing lets the commands with these numbers fail, without running them.
type failing struct {
	Executor
	at     []int
	passed int
}

func (f *failing) Run(ctx context.Context, c Command) ([]byte, error) {
	f.passed++
	if slices.Contains(f.at, f.passed-1) {
		return nil, errMadeUp
	}
	return f.Executor.Run(ctx, c)
}

// TestChangeThatFailedAnywhereIsTakenBackAtTheDeadline lets one command of each action fail and then one of its immediate
// take-back, so that a part of the change is back and the rest stands. The one more attempt at the deadline takes back the
// rest.
func TestChangeThatFailedAnywhereIsTakenBackAtTheDeadline(t *testing.T) {
	hostsInMemory(t)
	for name, build := range cutHosts() {
		t.Run(name, func(t *testing.T) {
			for at, more := 0, true; more; at++ {
				first, step := pairsOf(at)
				for back, again := first, true; again; back += step {
					h := build(t)
					before := h.state(t)
					e, passed := applyFailing(t, h, at, at+1+back)
					if more, again = passed > at, passed > at+1+back; !more {
						break
					}
					// A take-back that expects the whole change can also stop where the rest of it was never made.
					if e.NotRestored {
						h.r.Now = func() time.Time { return e.RevertAt.Add(time.Second) }
						takeBackNow(t, h.r, e.ID)
					}
					if after := h.state(t); after != before {
						t.Fatalf("command %d and command %d of the take-back failed (%s):\n%s", at, back, e.Result, changedLines(before, after))
					}
				}
			}
		})
	}
}

// applyFailing applies the action of h while the commands with the numbers at fail, and returns how many commands ran.
func applyFailing(t *testing.T, h cutHost, at ...int) (Entry, int) {
	t.Helper()
	exec := h.r.Exec
	defer func() { h.r.Exec = exec }()
	f := &failing{Executor: exec, at: at}
	h.r.Exec = f
	res, err := h.run(t)
	if err != nil {
		t.Fatal(err)
	}
	return res.Entry, f.passed
}
