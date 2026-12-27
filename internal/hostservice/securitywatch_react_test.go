package hostservice

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/breakinrun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const (
	blockID = "20300102T030405.000000Z-000001"
	endID   = "20300102T030405.000000Z-000002"
)

// reactRig is an answerRig with the automatic reaction, whose answer is out or err.
type reactRig struct {
	*answerRig
	setting breakin.Setting
	setErr  error
	orders  []breakinrun.Order
	known   []string
	out     breakinrun.Outcome
	err     error
	changes []string
}

func newReactRig(t *testing.T, on bool) *reactRig {
	t.Helper()
	r := &reactRig{answerRig: newAnswerRig(t), setting: breakin.Setting{On: on, BlockTime: time.Hour}}
	r.w.knownPath = filepath.Join(t.TempDir(), breakinrun.KnownFile)
	r.w.hooks.Reaction = func() (breakin.Setting, error) { return r.setting, r.setErr }
	r.w.hooks.React = func(_ context.Context, o breakinrun.Order) (breakinrun.Outcome, error) {
		r.orders = append(r.orders, o)
		var err error
		if r.known, err = breakinrun.ReadKnown(r.w.knownPath); err != nil {
			t.Errorf("the known addresses: %v", err)
		}
		if n := len(r.sent); n == 0 || r.sent[n-1].Type != notifier.EventBreakInSuspicion || !r.sent[n-1].Reacting {
			t.Error("the reaction runs before the suspicion is reported")
		}
		return r.out, r.err
	}
	r.w.recordChange = func(f auditlog.Fields, _ time.Time, code string) {
		entry := f.Action
		if f.Host != nil {
			entry += " " + f.Host.ActionID + " " + f.Host.JournalID
		}
		r.changes = append(r.changes, strings.TrimSpace(entry+" "+code))
	}
	return r
}

// succeed lets the reaction do both for the session id of demo.
func (r *reactRig) succeed(id string) {
	begin := r.now.Add(-time.Minute + 123*time.Microsecond).UTC()
	r.out = breakinrun.Outcome{Block: breakinrun.Step{State: breakinrun.StateDone, JournalID: blockID}, Session: breakinrun.Step{State: breakinrun.StateDone, JournalID: endID},
		Seconds: 3600, Until: r.now.Add(time.Hour).UTC(), SessionArgs: hostproposal.EndSession("demo", id, begin).Args}
}

func TestSwitchedOffTheSuspicionIsOnlyReported(t *testing.T) {
	r := newReactRig(t, false)
	r.breakIn("demo", attacker, "42")
	r.look()
	r.expect(t, notifier.EventBreakInSuspicion)
	r.wantMade(1, "user.lock open", "address.block open", "session.end open")
	// A setting in doubt is off.
	r = newReactRig(t, true)
	r.setErr = errors.New("in doubt")
	r.breakIn("demo", attacker, "42")
	r.look()
	if len(r.orders) != 0 || len(r.sent) != 1 || r.sent[0].Reacting {
		t.Fatalf("orders %+v", r.orders)
	}
}

func TestTheReactionTakesThePlaceOfItsProposals(t *testing.T) {
	r := newReactRig(t, true)
	if _, err := r.w.store.MarkKnown(context.Background(), "192.0.2.1", r.now); err != nil {
		t.Fatal(err)
	}
	r.breakIn("demo", attacker, "42")
	r.succeed("42")
	r.look()
	if !slices.Equal(r.types(), []string{notifier.EventBreakInSuspicion, notifier.EventBreakInReaction}) {
		t.Fatalf("sent %q", r.types())
	}
	if len(r.orders) != 1 || r.orders[0] != (breakinrun.Order{User: "demo", Address: attacker, Time: r.now.Add(-time.Minute).Unix(), Session: "42"}) {
		t.Fatalf("orders %+v", r.orders)
	}
	if !slices.Contains(r.known, "192.0.2.1") || slices.Contains(r.known, attacker) {
		t.Errorf("known %v", r.known)
	}
	r.wantBothDone()
	r.wantMade(1, "user.lock open", "address.block withdrawn", "session.end withdrawn")
	// Neither later looks nor a further login of the same suspicion bring them back or react again.
	r.sessions = nil
	r.look()
	r.restart()
	r.look()
	r.wantMade(1, "user.lock open", "address.block withdrawn", "session.end withdrawn")
	r.wantGaps(1)
	if len(r.orders) != 1 {
		t.Errorf("%d orders", len(r.orders))
	}
}

// wantBothDone checks what is told and kept of a reaction that did both.
func (r *reactRig) wantBothDone() {
	t := r.t
	t.Helper()
	if got := r.sent[1].Reaction; got == nil || got.Block != "done" || got.Session != "done" || got.BlockID != blockID || !got.Until.Equal(r.now.Add(time.Hour)) || got.Reason != "" {
		t.Fatalf("event %+v", got)
	}
	if want := []string{"host.change address.block " + blockID, "host.change session.end " + endID}; !slices.Equal(r.changes, want) {
		t.Errorf("action log %q", r.changes)
	}
	done, err := r.w.reactions(context.Background())
	if err != nil || len(done[1]) != 2 {
		t.Fatalf("reactions %+v, %v", done, err)
	}
	for _, d := range done[1] {
		if d.Action == "address.block" && (d.JournalID != blockID || !d.Until.Equal(r.now.Add(time.Hour).Truncate(time.Second)) || !slices.Equal(d.Args, []string{attacker, "3600s"})) {
			t.Errorf("block %+v", d)
		}
	}
}

func TestWhatTheReactionDidNotDoStaysProposed(t *testing.T) {
	r := newReactRig(t, true)
	r.breakIn("demo", attacker, "42")
	r.succeed("42")
	r.out.Block, r.out.Until = breakinrun.Step{State: breakinrun.StateFailed, JournalID: blockID}, time.Time{}
	r.look()
	r.wantMade(1, "user.lock open", "address.block open", "session.end withdrawn")
	if r.changes[0] != "host.change address.block "+blockID+" "+codeChangeFailed {
		t.Errorf("action log %q", r.changes)
	}
	for err, reason := range map[error]string{
		&breakinrun.Error{Code: breakinrun.CodeLimit}:     breakinrun.CodeLimit,
		fmt.Errorf("%w: gone", breakinrun.ErrNotSent):     breakinrun.CodeUnavailable,
		errors.New("the connection broke off in the run"): notifier.ReactionUnclear,
	} {
		r := newReactRig(t, true)
		r.err = err
		r.breakIn("demo", attacker, "42")
		r.look()
		if !slices.Equal(r.types(), []string{notifier.EventBreakInSuspicion, notifier.EventBreakInReaction}) {
			t.Fatalf("sent %q", r.types())
		}
		if got := r.sent[1].Reaction; got.Reason != reason {
			t.Errorf("%v: reason %q", err, got.Reason)
		}
		if want := []string{"host.change reaction-" + reason}; !slices.Equal(r.changes, want) {
			t.Errorf("action log %q", r.changes)
		}
		r.wantMade(1, "user.lock open", "address.block open", "session.end open")
	}
}

// Only a suspicion after a login is answered, no other finding.
func TestNothingElseIsAnswered(t *testing.T) {
	r := newReactRig(t, true)
	r.success("demo", "192.0.2.99", "8")
	r.keys.Keys = append(r.keys.Keys, r.keys.Keys[0])
	r.keys.Keys[1].Fingerprint = fingerprint(t)
	r.admins = append(r.admins, r.admins[0])
	r.look()
	if len(r.orders) != 0 {
		t.Fatalf("orders %+v", r.orders)
	}
	for _, typ := range r.types() {
		if typ == notifier.EventBreakInReaction {
			t.Error("a reaction is reported")
		}
	}
}
