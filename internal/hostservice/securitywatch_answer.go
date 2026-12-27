package hostservice

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// The watch answers each open suspicion with proposals of its own: end the session, lock the account, block the address
// and remove every SSH key that is new since. Each is proposed once for a suspicion, whatever became of it. What is not
// proposed has a gap that says why and is looked at again at every look.

const (
	// maxOpenSessions bounds the open proposals that end a session of one suspicion, maxNewKeys the keys it proposes to
	// remove at all, so that one suspicion leaves room for others below control.ProposalMaxOpen.
	maxOpenSessions = 5
	maxNewKeys      = 5
	// newKeysRead bounds the new keys that are read for one suspicion.
	newKeysRead = 1000
)

const (
	noteCleared   = "the suspicion of a break-in was cleared"
	noteLoggedOut = "the session has ended already"
)

// answerRound is one pass over the open suspicions.
type answerRound struct {
	w *securityWatch
	// own are the proposals of qhost as the pass found them, kept the countermeasures of the open suspicions.
	own  []proposals.Owned
	kept []securitystore.Countermeasure
	// present are the SSH keys that are on the host now.
	present map[string]bool
	// admins is read when a suspicion needs it; adminsErr says that it cannot be read now.
	admins    []roothelper.Admin
	adminsErr error
	gaps      map[int64][]control.HostCountermeasureGap
	found     []candidate
}

// candidate is a countermeasure to propose, with the reason that its proposal shows.
type candidate struct {
	suspicion int64
	measure   hostproposal.Measure
	reason    string
}

// answer proposes what the open suspicions still lack and takes back what a cleared one or a session that is over left
// behind. Only the goroutine of the watch calls it.
func (w *securityWatch) answer(ctx context.Context) {
	if w.proposals == nil {
		return
	}
	open, err := w.store.OpenSuspicions(ctx)
	if err != nil || len(open) == 0 && w.settled {
		w.warn("store", "the security store cannot be read", err)
		return
	}
	r := &answerRound{w: w, gaps: map[int64][]control.HostCountermeasureGap{}}
	if r.own, err = w.proposals.ListOwn(proposals.Qhost(0)); err != nil {
		return // the store logged it
	}
	for _, o := range r.own {
		if !slices.ContainsFunc(open, func(x securitystore.Suspicion) bool { return x.ID == o.Suspicion }) {
			w.retire(o, noteCleared)
		}
	}
	w.settled = len(open) == 0
	if err := r.read(ctx); err != nil {
		w.warn("store", "the security store cannot be read", err)
		return
	}
	r.endedSessions(ctx)
	for _, x := range open {
		r.sessions(x)
		r.block(x)
		r.lockAndKeys(ctx, x)
	}
	r.propose(ctx)
	w.gapMu.Lock()
	w.gaps = r.gaps
	w.gapMu.Unlock()
}

func (r *answerRound) read(ctx context.Context) (err error) {
	if r.kept, err = r.w.store.Countermeasures(ctx); err != nil {
		return err
	}
	r.present, err = r.w.store.Items(ctx, "state."+srcKeys)
	return err
}

// retire takes an open proposal of qhost back.
func (w *securityWatch) retire(o proposals.Owned, why string) {
	if o.State != control.ProposalOpen {
		return
	}
	start := time.Now()
	if done, err := w.proposals.Retire(o.ID, why); err == nil && done {
		w.log.Info("a proposal of qhost was taken back", "id", o.ID, "reason", why)
		w.recordOwn(auditlog.OperationProposalOwnWithdraw, start)
	}
}

// retireOf takes the open proposals of a suspicion back that was just cleared. A proposal that the watch makes at the
// same moment is taken back at its next look.
func (w *securityWatch) retireOf(suspicion int64) {
	if w.proposals == nil {
		return
	}
	own, _ := w.proposals.ListOwn(proposals.Qhost(0))
	for _, o := range own {
		if o.Suspicion == suspicion {
			w.retire(o, noteCleared)
		}
	}
}

func (r *answerRound) gap(x int64, action, reason string) {
	r.gaps[x] = append(r.gaps[x], control.HostCountermeasureGap{Action: action, Reason: reason})
}

func (r *answerRound) add(x securitystore.Suspicion, m hostproposal.Measure, why string) {
	r.found = append(r.found, candidate{x.ID, m, "Suspicion of a break-in: " + x.User + " logged in from " + x.Address + " after " + x.Reason() + ". " + why})
}

// decided tells whether the suspicion x has a countermeasure of the action, with these arguments unless they are nil,
// that was proposed or cannot be. One that cannot be is a gap.
func (r *answerRound) decided(x int64, action string, args []string) bool {
	for _, c := range r.kept {
		if c.Suspicion != x || c.Action != action || c.Proposal == "" || args != nil && !slices.Equal(c.Args, args) {
			continue
		}
		if c.Proposal == securitystore.NotProposable {
			r.gap(x, action, control.GapNotPossible)
		}
		return true
	}
	return false
}

// measureOf is the change that a proposal of qhost holds.
func measureOf(o proposals.Owned) hostproposal.Measure {
	var c control.ProposalHostChange
	_ = json.Unmarshal(o.Content, &c)
	return hostproposal.Measure{Action: c.Action, Args: c.Args}
}

// endedSessions forgets the sessions to end that are over and takes their open proposals back. While the sessions cannot
// be read everything stays, since the action checks its session itself.
func (r *answerRound) endedSessions(ctx context.Context) {
	open := slices.DeleteFunc(slices.Clone(r.own), func(o proposals.Owned) bool {
		return o.State != control.ProposalOpen || measureOf(o).Action != hostproposal.EndSessionAction
	})
	waits := func(c securitystore.Countermeasure) bool {
		return c.Action == hostproposal.EndSessionAction && c.Proposal == ""
	}
	if r.w.hooks.Sessions == nil || len(open) == 0 && !slices.ContainsFunc(r.kept, waits) {
		return
	}
	list, err := r.w.hooks.Sessions(ctx)
	r.w.warn("sessions", "the login sessions cannot be read", err)
	if err != nil {
		return
	}
	over := func(args []string) bool {
		return !slices.ContainsFunc(list, func(s loginsession.Session) bool {
			return slices.Equal(hostproposal.EndSession(s.User, s.ID, s.Start).Args, args)
		})
	}
	for _, o := range open {
		if over(measureOf(o).Args) {
			r.w.retire(o, noteLoggedOut)
		}
	}
	r.kept = slices.DeleteFunc(r.kept, func(c securitystore.Countermeasure) bool {
		if !waits(c) || !over(c.Args) {
			return false
		}
		r.w.warn("store", "the security store cannot be written", r.w.store.DropCountermeasure(ctx, c.ID))
		return true
	})
}

// sessions takes the sessions of the logins behind the suspicion that wait for a proposal.
func (r *answerRound) sessions(x securitystore.Suspicion) {
	known, open := false, 0
	for _, c := range r.kept {
		if c.Suspicion != x.ID || c.Action != hostproposal.EndSessionAction {
			continue
		}
		known = true
		if c.Proposal == securitystore.NotProposable {
			r.gap(x.ID, c.Action, control.GapNotPossible)
		} else if i := slices.IndexFunc(r.own, func(o proposals.Owned) bool { return o.ID == c.Proposal }); i >= 0 && r.own[i].State == control.ProposalOpen {
			open++
		}
	}
	if !known {
		r.gap(x.ID, hostproposal.EndSessionAction, control.GapNoSession)
	}
	for _, c := range r.kept {
		switch {
		case c.Suspicion != x.ID || c.Action != hostproposal.EndSessionAction || c.Proposal != "":
		case open >= maxOpenSessions:
			r.gap(x.ID, c.Action, control.GapLimit)
			return
		default:
			open++
			r.add(x, hostproposal.Measure{Action: c.Action, Args: c.Args}, "This ends the session of that account.")
		}
	}
}

// block proposes the block of the address where a tool runs that can hold it. Whether the tool blocks here, such as
// CrowdSec with a firewall bouncer, only root can tell, so the action checks it.
func (r *answerRound) block(x securitystore.Suspicion) {
	if r.decided(x.ID, hostproposal.BlockAddressAction, nil) {
		return
	}
	fail2ban, crowdsec := r.w.banTools[control.BanToolFail2ban], r.w.banTools[control.BanToolCrowdSec]
	runs := func(state string) bool {
		return state == control.BanStateOK || state == control.BanStateNoReadKey || state == control.BanStateVaultLocked
	}
	switch {
	case runs(fail2ban) || runs(crowdsec):
		r.add(x, hostproposal.BlockAddress(x.Address), "This keeps the address out for 24 hours.")
	case fail2ban == "" || crowdsec == "": // not read
	case fail2ban == control.BanStateNotInstalled && crowdsec == control.BanStateNotInstalled:
		r.gap(x.ID, hostproposal.BlockAddressAction, control.GapNoBlockingTool)
	default:
		r.gap(x.ID, hostproposal.BlockAddressAction, control.GapBlockingToolOff)
	}
}
