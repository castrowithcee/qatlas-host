package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// answerRig is a watch that keeps its proposals in a store. demo is an administrator with a password, anna one with a key.
type answerRig struct {
	*secRig
	t        *testing.T
	dir      string
	w        *securityWatch
	store    *proposals.Store
	sessions []loginsession.Session
	admins   []roothelper.Admin
	adminErr error
	tools    map[string]string
	audited  []string
}

func newAnswerRig(t *testing.T) *answerRig {
	t.Helper()
	r := &answerRig{secRig: newSecRig(), t: t, dir: t.TempDir(), tools: map[string]string{control.BanToolFail2ban: control.BanStateOK, control.BanToolCrowdSec: control.BanStateNotInstalled},
		admins: []roothelper.Admin{{Name: "demo", Password: true}, {Name: "anna", Keys: []string{fingerprint(t)}}}}
	r.keys = roothelper.SSHKeys{Keys: []roothelper.SSHKey{{User: "anna", Fingerprint: r.admins[1].Keys[0]}}}
	r.restart()
	r.look()
	r.now = r.now.Add(48 * time.Hour)
	return r
}

// restart is a new process of the service with the state of the last one.
func (r *answerRig) restart() {
	r.w = r.watch(r.t, r.dir)
	r.store = proposals.New(r.dir, "", func() time.Time { return r.now }, slog.New(slog.NewTextHandler(io.Discard, nil)),
		normalizeProposal(hostproposal.Default(), nil, nil, nil, nil), proposals.IDPrefix(control.HostProposalIDPrefix))
	r.w.proposals = r.store
	r.w.recordOwn = func(action string, _ time.Time) { r.audited = append(r.audited, action) }
	r.w.hooks.Sessions = func(context.Context) ([]loginsession.Session, error) { return r.sessions, nil }
	r.w.hooks.WaysIn = func(context.Context) (roothelper.Admins, error) {
		return roothelper.Admins{Admins: r.admins}, r.adminErr
	}
	r.w.hooks.Bans = func(context.Context) (control.SoftwareBansResult, error) {
		var res control.SoftwareBansResult
		for tool, state := range r.tools {
			res.Tools = append(res.Tools, control.SoftwareBanTool{Tool: tool, State: state})
		}
		return res, nil
	}
}

func (r *answerRig) look() { r.w.look(context.Background()) }

// breakIn is a login of user from the address after ten failed ones, with the session id where it is set.
func (r *answerRig) breakIn(user, from, id string) {
	for i := range failThreshold {
		r.login(5*time.Hour-time.Duration(i)*15*time.Minute, user, from, false, false)
	}
	r.success(user, from, id)
}

func (r *answerRig) success(user, from, id string) {
	r.login(time.Minute, user, from, true, false)
	begin := r.now.Add(-time.Minute + 123*time.Microsecond).UTC()
	if last := &r.events[len(r.events)-1]; id != "" {
		last.Session, last.SessionStart = id, begin
	}
	slices.SortStableFunc(r.events, func(a, b roothelper.AuthEvent) int { return a.Time.Compare(b.Time) })
	if id == "" {
		return
	}
	r.sessions = append(r.sessions, loginsession.Session{ID: id, User: user, Start: begin, Class: "user"})
}

// made lists the proposals of qhost as "action state", in the order they are best applied.
func (r *answerRig) made(suspicion int64) (out []string) {
	r.t.Helper()
	made, _, err := r.w.countermeasures()
	if err != nil {
		r.t.Fatal(err)
	}
	for _, c := range made[suspicion] {
		out = append(out, c.Action+" "+c.State)
	}
	return out
}

func (r *answerRig) wantMade(suspicion int64, want ...string) {
	r.t.Helper()
	if got := r.made(suspicion); !slices.Equal(got, want) {
		r.t.Fatalf("proposals = %q, want %q", got, want)
	}
}

func (r *answerRig) wantGaps(suspicion int64, want ...string) {
	r.t.Helper()
	_, gaps, _ := r.w.countermeasures()
	var got []string
	for _, g := range gaps[suspicion] {
		got = append(got, g.Action+" "+g.Reason)
	}
	if slices.Sort(got); !slices.Equal(got, want) {
		r.t.Fatalf("gaps = %q, want %q", got, want)
	}
}

// find is the first proposal of qhost with the action.
func (r *answerRig) find(action string) proposals.Owned {
	r.t.Helper()
	own, err := r.store.ListOwn(proposals.Qhost(0))
	if err != nil {
		r.t.Fatal(err)
	}
	for _, o := range own {
		if measureOf(o).Action == action {
			return o
		}
	}
	r.t.Fatalf("no proposal %s", action)
	return proposals.Owned{}
}

func (r *answerRig) reject(id string) {
	r.t.Helper()
	raw, _ := json.Marshal(control.ProposalRejectArgs{ID: id})
	if _, err := r.store.Reject(context.Background(), raw); err != nil {
		r.t.Fatal(err)
	}
}

func TestASuspicionIsAnsweredWithProposalsBeforeItIsReported(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("demo", attacker, "42")
	r.look()
	r.wantMade(1, "user.lock open", "address.block open", "session.end open")
	r.wantGaps(1)
	if len(r.sent) != 1 || r.sent[0].Type != notifier.EventBreakInSuspicion || r.sent[0].Proposals != 3 || r.sent[0].NoBlockingTool {
		t.Fatalf("sent = %+v", r.sent)
	}
	lock, block, end := r.find("user.lock"), measureOf(r.find("address.block")), measureOf(r.find("session.end"))
	if lock.Origin != control.ProposalOriginQhost || lock.Suspicion != 1 || !strings.Contains(lock.Reason, "demo logged in from "+attacker) ||
		!strings.Contains(lock.Reason, "still log in: anna (SSH key).") {
		t.Fatalf("lock = %+v", lock)
	}
	if !slices.Equal(block.Args, []string{attacker, "24h"}) || end.Args[0] != "demo" || end.Args[1] != "42" {
		t.Fatalf("block = %v, end = %v", block.Args, end.Args)
	}
	if !slices.Equal(r.audited, slices.Repeat([]string{auditlog.OperationProposalOwnSubmit}, 3)) {
		t.Fatalf("audited = %v", r.audited)
	}
}

func TestAnAnswerIsProposedOnceAlsoAfterARestartAndARejection(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("demo", attacker, "42")
	r.look()
	r.reject(r.find("user.lock").ID)
	r.look()
	r.restart()
	r.look()
	r.wantMade(1, "user.lock rejected", "address.block open", "session.end open")
	// Also when the service ended before it noted the proposal, and after the proposals are gone.
	list, err := r.w.store.Countermeasures(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if err := r.w.store.DropCountermeasure(context.Background(), c.ID); err != nil {
			t.Fatal(err)
		}
	}
	r.look()
	r.wantMade(1, "user.lock rejected", "address.block open", "session.end open")
	r.now = r.now.Add(3 * control.ProposalLifetime)
	if _, err := r.store.Cleanup(); err != nil {
		t.Fatal(err)
	}
	r.look()
	r.wantMade(1)
}

func TestClearingASuspicionTakesItsOpenProposalsBack(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("demo", attacker, "42")
	r.breakIn("ben", "192.0.2.60", "")
	r.look()
	r.reject(r.find("address.block").ID)
	if err := r.w.store.ClearSuspicion(context.Background(), 1, "was me", r.now); err != nil {
		t.Fatal(err)
	}
	r.w.retireOf(1)
	if o := r.find("session.end"); o.State != control.ProposalWithdrawn || o.Message != noteCleared {
		t.Fatalf("session.end = %+v", o)
	}
	if got := r.made(2); !slices.Contains(got, "user.lock open") {
		t.Fatalf("the other suspicion lost its proposals: %q", got)
	}
	// A service that ended between the two steps takes them back at its next look.
	if err := r.w.store.ClearSuspicion(context.Background(), 2, "was me", r.now); err != nil {
		t.Fatal(err)
	}
	r.restart()
	r.look()
	for _, state := range append(r.made(1), r.made(2)...) {
		if strings.HasSuffix(state, " open") {
			t.Fatalf("still open: %s", state)
		}
	}
	if n := len(r.audited); r.audited[n-1] != auditlog.OperationProposalOwnWithdraw {
		t.Fatalf("audited = %v", r.audited)
	}
}

func TestAFurtherLoginOfTheAttackerIsProposedToBeEnded(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("demo", attacker, "42")
	r.look()
	r.sent = nil
	// The first login is over; the second comes two days later, without a new reason for a suspicion.
	r.now, r.sessions = r.now.Add(48*time.Hour), nil
	r.success("demo", attacker, "43")
	r.look()
	r.expect(t)
	if x := openSuspicions(t, r.w); len(x) != 1 || x[0].Session != "43" {
		t.Fatalf("suspicions = %+v", x)
	}
	r.wantMade(1, "user.lock open", "address.block open", "session.end withdrawn", "session.end open")
	if end := measureOf(r.find("session.end")); end.Args[1] != "43" {
		t.Fatalf("end = %v", end.Args)
	}
	for i := range 2 * maxOpenSessions {
		r.success("demo", attacker, "9"+strconv.Itoa(i))
	}
	r.look()
	open := 0
	for _, s := range r.made(1) {
		if s == "session.end open" {
			open++
		}
	}
	if open != maxOpenSessions {
		t.Fatalf("%d sessions proposed", open)
	}
	r.wantGaps(1, "session.end limit")
}

func TestWithoutASessionOrABlockingToolTheSuspicionSaysSo(t *testing.T) {
	r := newAnswerRig(t)
	r.tools[control.BanToolFail2ban] = control.BanStateNotInstalled
	r.breakIn("demo", attacker, "")
	r.look()
	r.wantMade(1, "user.lock open")
	r.wantGaps(1, "address.block no-blocking-tool", "session.end no-session")
	if len(r.sent) != 1 || r.sent[0].Proposals != 1 || !r.sent[0].NoBlockingTool {
		t.Fatalf("sent = %+v", r.sent)
	}
	r.tools[control.BanToolFail2ban] = control.BanStateNotRunning
	r.look()
	r.wantGaps(1, "address.block blocking-tool-off", "session.end no-session")
	// The recipe that the suspicion names was installed.
	r.tools[control.BanToolFail2ban] = control.BanStateOK
	r.look()
	r.wantMade(1, "user.lock open", "address.block open")
}

func TestNoProposalLocksTheLastAdministratorOut(t *testing.T) {
	r := newAnswerRig(t)
	planted := fingerprint(t)
	r.breakIn("demo", attacker, "")
	// The only other administrator has a key of the attacker and nothing else.
	r.admins[1].Keys = []string{planted}
	r.keys.Keys = []roothelper.SSHKey{{User: "anna", Fingerprint: planted}}
	r.look()
	r.wantMade(1, "user.remove-key open", "address.block open")
	r.wantGaps(1, "session.end no-session", "user.lock last-admin")
	// Without a password of demo the planted key is the only way in, so it stays too.
	r = newAnswerRig(t)
	r.admins = []roothelper.Admin{{Name: "demo", Keys: []string{planted}}}
	r.keys.Keys = []roothelper.SSHKey{{User: "demo", Fingerprint: planted}}
	r.breakIn("demo", attacker, "")
	r.look()
	r.wantMade(1, "address.block open")
	r.wantGaps(1, "session.end no-session", "user.lock last-admin", "user.remove-key last-admin")
	// As long as nobody can tell, nothing is proposed that could lock somebody out.
	r = newAnswerRig(t)
	r.adminErr = errors.New("no helper")
	r.breakIn("demo", attacker, "")
	r.look()
	r.wantMade(1, "address.block open")
	r.adminErr = nil
	r.look()
	r.wantMade(1, "user.lock open", "address.block open")
}

func TestRootIsLockedOnlyBesideAnAdministratorWithKeyAndPassword(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("root", attacker, "")
	r.look()
	r.wantGaps(1, "session.end no-session", "user.lock last-admin")
	r.admins[1].Password = true
	r.look()
	if lock := r.find("user.lock"); !strings.Contains(lock.Reason, "its SSH keys still work") || !strings.Contains(lock.Reason, "anna") || strings.Contains(lock.Reason, "demo") {
		t.Fatalf("lock = %+v", lock)
	}
}

func TestAKeyThatIsNewAfterTheSuspicionIsProposedToBeRemoved(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("demo", attacker, "")
	r.look()
	r.now = r.now.Add(time.Hour)
	planted := fingerprint(t)
	r.keys.Keys = append(r.keys.Keys, roothelper.SSHKey{User: "backup", Fingerprint: planted})
	r.look()
	r.wantMade(1, "user.lock open", "user.remove-key open", "address.block open")
	if m := measureOf(r.find("user.remove-key")); !slices.Equal(m.Args, []string{"backup", planted}) {
		t.Fatalf("args = %v", m.Args)
	}
	for range 2 * maxNewKeys {
		r.keys.Keys = append(r.keys.Keys, roothelper.SSHKey{User: "backup", Fingerprint: fingerprint(t)})
	}
	r.look()
	keys := 0
	for _, s := range r.made(1) {
		if s == "user.remove-key open" {
			keys++
		}
	}
	if keys != maxNewKeys {
		t.Fatalf("%d keys proposed", keys)
	}
	r.wantGaps(1, "session.end no-session", "user.remove-key more-keys")
}

func TestManySuspicionsStayWithinTheLimitOfProposals(t *testing.T) {
	r := newAnswerRig(t)
	for i := range 30 {
		r.breakIn("user"+strconv.Itoa(i), "192.0.2."+strconv.Itoa(100+i), "")
	}
	r.look()
	open := func() (n int) {
		own, err := r.store.ListOwn(proposals.Qhost(0))
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range own {
			if o.State == control.ProposalOpen {
				n++
			}
		}
		return n
	}
	if n := open(); n != control.ProposalMaxOpen {
		t.Fatalf("%d open", n)
	}
	// The newest suspicion goes first.
	r.wantGaps(1, "address.block limit", "session.end no-session", "user.lock limit")
	// One decided makes room for one that waits.
	r.reject(r.find("user.lock").ID)
	r.look()
	if n := open(); n != control.ProposalMaxOpen {
		t.Fatalf("%d open after a decision", n)
	}
}

func TestAnAccountThatTheActionsDoNotTakeIsNamedAndNotTriedAgain(t *testing.T) {
	r := newAnswerRig(t)
	r.breakIn("EXAMPLE+demo", attacker, "42")
	r.look()
	r.look()
	r.wantMade(1, "address.block open")
	r.wantGaps(1, "session.end not-possible", "user.lock not-possible")
}
