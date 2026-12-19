package handover

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	// sweepEvery is how often the service looks at what time, proposals and broken work did to the handovers.
	sweepEvery = 15 * time.Second
	// workGrace is how long begun work may go without its lock.
	workGrace = time.Minute
	// maxTries and triesEvery bound the starts of a stack that is given back, which can fail for a while after a boot.
	maxTries   = 20
	triesEvery = 30 * time.Second
)

// Run settles the handovers now, at every sweepEvery and as soon as one is given back, until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		m.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-m.wake:
		}
	}
}

// Sweep settles every handover once and starts the stacks that are given back.
func (m *Manager) Sweep(ctx context.Context) {
	for _, r := range m.settleAll() {
		if ctx.Err() != nil {
			return
		}
		m.bringBack(ctx, r)
	}
}

// settleAll settles every handover, deletes the old ones and returns those whose stack has to start.
func (m *Manager) settleAll() []record {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, _, err := m.store.all()
	if err != nil {
		m.Log.Warn("stack handover: the records cannot be read", "error", err.Error())
		return nil
	}
	var back []record
	for _, r := range all {
		if err := m.settle(&r); err != nil {
			continue
		}
		m.clean(&r)
		switch {
		case !r.Untidy && m.old(r):
			if err := m.store.remove(r.ID); err != nil {
				m.Log.Warn("stack handover: an old record cannot be deleted", "id", r.ID, "error", err.Error())
			}
		case r.State == control.HandoverReturning && !m.now().Before(r.Tried.Add(triesEvery)):
			back = append(back, r)
		}
	}
	return back
}

// old reports whether the record of r has no use any more: long after its end, or after the time of one that needed an
// administrator.
func (m *Manager) old(r record) bool {
	if r.State == control.HandoverNeedsAdmin {
		return m.now().After(r.Expires.Add(keepClosed))
	}
	return r.final() && m.now().After(r.Closed.Add(keepClosed))
}

// settle brings r up to what happened without a question: the decision on its proposal, work that broke off, an
// administrator who took the stack over, and the end of its time.
func (m *Manager) settle(r *record) error {
	for _, step := range []func(*record) error{m.decide, m.broken, m.takenOver, m.expire} {
		if err := step(r); err != nil {
			return err
		}
	}
	return nil
}

// decide follows the proposal r waits for once nobody can approve it any more.
func (m *Manager) decide(r *record) error {
	if proposed[r.State] == "" {
		return nil
	}
	st, err := m.Proposals.State(r.Proposal)
	if err != nil {
		return m.internal("read the proposal", err)
	}
	var to string
	switch st {
	case control.ProposalOpen, control.ProposalApproving:
		return nil
	case control.ProposalRejected:
		to, r.Note = control.HandoverRejected, "an administrator rejected the proposal"
	case control.ProposalExpired:
		to, r.Note = control.HandoverExpired, "nobody decided on the proposal in time"
	case control.ProposalWithdrawn:
		to, r.Note = control.HandoverEnded, "the proposal was withdrawn"
	default:
		to, r.Note = control.HandoverFailed, "the approval of the proposal failed"
	}
	if r.State == control.HandoverRemoveProposed {
		to, r.Note = control.HandoverKept, r.Note+"; the stack runs on the other host and stays here, stopped"
	}
	return m.move(r, to)
}

// broken ends work whose process is gone without a report.
func (m *Manager) broken(r *record) error {
	if !slices.Contains([]string{control.HandoverExporting, control.HandoverImporting, control.HandoverRemoving}, r.State) ||
		m.now().Before(r.Began.Add(workGrace)) {
		return nil
	}
	release, err := Hold(m.store.dir(r.ID))
	if err != nil {
		return nil // somebody works on it
	}
	release()
	switch r.State {
	case control.HandoverExporting:
		if r.StoppedAt, err = m.Stacks.StoppedAt(r.Stack); err != nil {
			return m.internal("look at the stack", err)
		}
		return m.giveBack(r, control.HandoverFailed, "the export broke off")
	case control.HandoverRemoving:
		r.Note = "the removal broke off; 'sudo qhost stack remove " + r.Stack + "' goes on with it"
		return m.move(r, control.HandoverKept)
	}
	if !m.Stacks.Known(r.Stack) {
		r.Note = "the import broke off before the stack was set up"
		return m.move(r, control.HandoverFailed)
	}
	r.Note = "the import broke off and left the stack here; nobody knows whether it runs rightly"
	return m.move(r, control.HandoverNeedsAdmin)
}

// takenOver ends a handover that needed an administrator of the source once that person started or removed the stack.
func (m *Manager) takenOver(r *record) error {
	if r.State != control.HandoverNeedsAdmin || r.Side != control.HandoverSource || r.StoppedAt.IsZero() {
		return nil
	}
	if at, err := m.Stacks.StoppedAt(r.Stack); err != nil || at.Equal(r.StoppedAt) {
		return nil
	}
	r.Note = "an administrator started or changed the stack"
	return m.move(r, control.HandoverEnded)
}

// expire ends a handover whose time is over or whose control station is no longer coupled. Work in progress goes on.
func (m *Manager) expire(r *record) error {
	if !r.Gone && m.now().Before(r.Expires) {
		return nil
	}
	note := "the handover did not end in time"
	if r.Gone {
		note = "the control station is no longer coupled to this host"
	}
	switch r.State {
	case control.HandoverOpen, control.HandoverComplete, control.HandoverImportProposed, control.HandoverExportProposed:
		r.Note = note
		return m.move(r, control.HandoverExpired)
	case control.HandoverReady:
		return m.giveBack(r, control.HandoverExpired, note)
	case control.HandoverDelivered:
		r.Note = note + ", and the other host may have the stack: start it here with 'sudo qhost stack start' only when it does not run there"
		return m.move(r, control.HandoverNeedsAdmin)
	}
	return nil
}

// giveBack ends the handover on the source in the state after. A stack that ran before the export starts first.
func (m *Manager) giveBack(r *record, after, note string) error {
	r.Note = note
	if !r.Ran {
		return m.move(r, after)
	}
	r.After, r.Tries, r.Tried = after, 0, time.Time{}
	if err := m.move(r, control.HandoverReturning); err != nil {
		return err
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return nil
}

// bringBack starts the stack of r, which can take minutes, so it holds no lock. A stack that an administrator started or
// stopped meanwhile is left alone.
func (m *Manager) bringBack(ctx context.Context, r record) {
	at, err := m.Stacks.StoppedAt(r.Stack)
	if err == nil && (r.StoppedAt.IsZero() || at.Equal(r.StoppedAt)) {
		err = m.Stacks.Start(ctx, r.Stack)
		// The start takes the mark away as soon as the containers started; what fails after that is the check of the stack.
		if now, serr := m.Stacks.StoppedAt(r.Stack); err != nil && serr == nil && !at.IsZero() && now.IsZero() {
			m.Log.Warn("stack handover: the stack started again, but its check failed", "id", r.ID, "stack", r.Stack, "error", err.Error())
			err = nil
		}
	}
	if err != nil && ctx.Err() != nil {
		return // the service stops; the next one goes on
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, lerr := m.store.load(r.ID)
	if lerr != nil || cur.State != control.HandoverReturning {
		return
	}
	if err == nil {
		_ = m.move(&cur, cur.After) // logged; the next sweep tries again
		return
	}
	m.Log.Warn("stack handover: the stack did not start again", "id", r.ID, "stack", r.Stack, "try", cur.Tries+1, "error", err.Error())
	cur.Tries, cur.Tried = cur.Tries+1, m.now()
	if cur.Tries >= maxTries {
		cur.Note += "; the stack did not start again: start it with 'sudo qhost stack start'"
		_ = m.move(&cur, control.HandoverNeedsAdmin)
		return
	}
	if err := m.store.save(cur); err != nil {
		_ = m.internal("store the record", err)
	}
}

// EndStations takes the handovers of every control station away that gone reports, so one that gets the same id later does
// not see them, and ends them as their time does.
func (m *Manager) EndStations(gone func(station string) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, _, err := m.store.all()
	for _, r := range all {
		if r.Gone || !gone(r.Station) {
			continue
		}
		r.Gone = true
		if serr := m.store.save(r); serr != nil {
			err = errors.Join(err, serr)
			continue
		}
		err = errors.Join(err, m.settle(&r))
	}
	return err
}

// Any reports whether a control station owns a handover.
func (m *Manager) Any() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, _, err := m.store.all()
	return err != nil || slices.ContainsFunc(all, func(r record) bool { return !r.Gone })
}
