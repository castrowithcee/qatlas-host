package hostservice

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/breakinrun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostproposal"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

const (
	noteBlocked = "Qatlas Host blocked the address by itself"
	noteEnded   = "Qatlas Host ended the session by itself"
)

// readReaction reads the setting of the automatic reaction, which only root writes.
func readReaction() (breakin.Setting, error) { return breakin.ReadSetting(breakin.SettingFile, 0) }

// reacts says whether an administrator switched the automatic reaction on.
func (w *securityWatch) reacts() bool {
	if w.hooks.Reaction == nil || w.hooks.React == nil {
		return false
	}
	set, err := w.hooks.Reaction()
	w.warn("reaction", "the setting of the automatic reaction cannot be read, so it counts as off", err)
	return err == nil && set.On
}

// react lets the reaction, which runs as root, answer the suspicion that was just opened. The order only names the login;
// the reaction proves the suspicion itself. What it did takes the place of the proposals for it, those for the account and
// its keys stay.
func (w *securityWatch) react(ctx context.Context, suspicion int64) {
	open, err := w.store.OpenSuspicions(ctx)
	w.warn("store", "the security store cannot be read", err)
	i := slices.IndexFunc(open, func(x securitystore.Suspicion) bool { return x.ID == suspicion })
	if i < 0 {
		return
	}
	x := open[i]
	w.shareKnown(ctx)
	start := time.Now()
	out, err := w.hooks.React(ctx, breakinrun.Order{User: x.User, Address: x.Address, Time: x.Time.Unix(), Session: x.Session})
	info := notifier.ReactionInfo{Block: out.Block.State, Session: out.Session.State, Until: out.Until, BlockID: out.Block.JournalID}
	if err != nil {
		info.Reason = reactionReason(err)
		w.log.Warn("a suspicion of a break-in was not answered by itself", "reason", info.Reason, "error", err)
		w.recordChange(auditlog.Fields{Action: auditlog.OperationHostChange}, start, "reaction-"+info.Reason)
	} else {
		w.recordStep(hostproposal.BlockAddressAction, out.Block, start)
		w.recordStep(hostproposal.EndSessionAction, out.Session, start)
		w.reacted(ctx, x, out)
	}
	if w.submit != nil {
		w.submit(notifier.Event{Type: notifier.EventBreakInReaction, User: x.User, Address: x.Address, Time: w.now(), Reaction: &info,
			Subject: notifier.Subject{Area: "security", Name: notifier.EventBreakInReaction + " " + strconv.FormatInt(x.ID, 10)}})
	}
}

func reactionReason(err error) string {
	var refused *breakinrun.Error
	switch {
	case errors.As(err, &refused):
		return refused.Code
	case errors.Is(err, breakinrun.ErrNotSent):
		return breakinrun.CodeUnavailable
	}
	return notifier.ReactionUnclear
}

// recordStep writes one change of the reaction to the action log. A step that found nothing to do made none.
func (w *securityWatch) recordStep(action string, s breakinrun.Step, start time.Time) {
	if s.State != breakinrun.StateDone && s.State != breakinrun.StateFailed {
		return
	}
	f, code := auditlog.Fields{Action: auditlog.OperationHostChange}, ""
	if change := (auditlog.Host{ActionID: action, JournalID: s.JournalID}); change.Validate() == nil {
		f.Host = &change
	}
	if s.State == breakinrun.StateFailed || f.Host == nil {
		code = codeChangeFailed
	}
	w.recordChange(f, start, code)
}

// reacted notes what the reaction did and takes the open proposals for it back. Proposals for other sessions stay.
func (w *securityWatch) reacted(ctx context.Context, x securitystore.Suspicion, out breakinrun.Outcome) {
	done := func(s breakinrun.Step, until time.Time, m hostproposal.Measure, note string, same func(hostproposal.Measure) bool) {
		if s.State != breakinrun.StateDone {
			return
		}
		w.warn("store", "the security store cannot be written", w.store.KeepCountermeasure(ctx, securitystore.Countermeasure{Suspicion: x.ID,
			Action: m.Action, Args: m.Args, Proposal: securitystore.Reacted(s.JournalID, until)}))
		if w.proposals == nil {
			return
		}
		own, _ := w.proposals.ListOwn(proposals.Qhost(0))
		for _, o := range own {
			if p := measureOf(o); o.Suspicion == x.ID && p.Action == m.Action && same(p) {
				w.retire(o, note)
			}
		}
	}
	done(out.Block, out.Until, hostproposal.Measure{Action: hostproposal.BlockAddressAction, Args: []string{x.Address, strconv.FormatInt(out.Seconds, 10) + "s"}},
		noteBlocked, func(hostproposal.Measure) bool { return true })
	end := hostproposal.Measure{Action: hostproposal.EndSessionAction, Args: out.SessionArgs}
	done(out.Session, time.Time{}, end, noteEnded, func(p hostproposal.Measure) bool { return slices.Equal(p.Args, end.Args) })
}

// shareKnown writes the known addresses where the reaction reads them. Without the list it does nothing at all, so a
// failure only costs the reaction.
func (w *securityWatch) shareKnown(ctx context.Context) {
	if w.knownPath == "" {
		return
	}
	// Mark runs beside the watch, and an older list must not take the place of a newer one.
	w.knownMu.Lock()
	defer w.knownMu.Unlock()
	known, err := w.store.KnownOrigins(ctx)
	if err == nil {
		err = breakinrun.WriteKnown(w.knownPath, known)
	}
	if err != nil {
		w.log.Warn("the known addresses cannot be written for the automatic reaction", "error", err)
		if err := os.Remove(w.knownPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			w.log.Warn("the old list of the known addresses stays", "error", err)
		}
	}
}

// reactions are what qhost did by itself for each open suspicion.
func (w *securityWatch) reactions(ctx context.Context) (map[int64][]control.HostReaction, error) {
	kept, err := w.store.Countermeasures(ctx)
	if err != nil {
		return nil, err
	}
	out := map[int64][]control.HostReaction{}
	for _, c := range kept {
		id, until, ok := c.Reaction()
		if !ok {
			continue
		}
		r := control.HostReaction{Action: c.Action, JournalID: id, Until: until}
		for _, a := range c.Args {
			r.Args = append(r.Args, maskText(a))
		}
		out[c.Suspicion] = append(out[c.Suspicion], r)
	}
	return out, nil
}

// reactionSetting is the switch as an answer shows it; nil while it cannot be read.
func (w *securityWatch) reactionSetting() *control.HostReactionSetting {
	if w.hooks.Reaction == nil {
		return nil
	}
	set, err := w.hooks.Reaction()
	if err != nil {
		return nil
	}
	return &control.HostReactionSetting{On: set.On, BlockSeconds: int64(set.BlockTime / time.Second)}
}
