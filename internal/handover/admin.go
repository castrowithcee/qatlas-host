package handover

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// The commands of root, which does the work of an approved proposal, and the list for the administrators.

// List answers the handover id, all of them when it is empty.
func (m *Manager) List(id string) (control.HandoverListResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	res := control.HandoverListResult{Handovers: []control.HandoverInfo{}}
	if id != "" {
		r, err := m.find(id)
		if err == nil {
			res.Handovers = append(res.Handovers, r.info())
		}
		return res, err
	}
	all, bad, err := m.store.all()
	if err != nil {
		return res, m.internal("read the records", err)
	}
	for _, r := range all {
		res.Handovers = append(res.Handovers, r.info())
	}
	res.Unreadable = bad
	return res, nil
}

// work is find for root, which names the stack of the handover as well.
func (m *Manager) work(id, stack string) (record, error) {
	r, err := m.find(id)
	if err == nil && r.Stack != stack {
		return record{}, control.ErrHandover(control.CodeNotFound)
	}
	return r, err
}

func wrongState(r record) error {
	return control.NewError(control.CodeHandoverState, "the state of the handover does not allow this: it is "+r.State)
}

// Key answers the private key of the target as long as there is an archive to open.
func (m *Manager) Key(a control.HandoverArgs) (control.HandoverArchive, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.work(a.ID, a.Stack)
	if err == nil {
		err = m.settle(&r)
	}
	if err != nil {
		return control.HandoverArchive{}, err
	}
	if r.State != control.HandoverImportProposed && r.State != control.HandoverImporting {
		return control.HandoverArchive{}, wrongState(r)
	}
	key, err := m.store.identity(r.ID)
	if err != nil {
		return control.HandoverArchive{}, m.internal("read the key", err)
	}
	dir := m.store.dir(r.ID)
	return control.HandoverArchive{HandoverInfo: r.info(), Dir: dir, File: filepath.Join(dir, ArchiveFile), Identity: key}, nil
}

// Begin begins the work of the proposal that is being approved.
func (m *Manager) Begin(ctx context.Context, a control.HandoverArgs) (control.HandoverWork, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.work(a.ID, a.Stack)
	if err == nil {
		err = m.settle(&r)
	}
	if err != nil {
		return control.HandoverWork{}, err
	}
	to := working[r.State]
	if to == "" || a.Receipt != "" && to != control.HandoverImporting {
		return control.HandoverWork{}, wrongState(r)
	}
	if st, err := m.Proposals.State(r.Proposal); err != nil || a.Proposal != r.Proposal || st != control.ProposalApproving {
		return control.HandoverWork{}, control.NewError(control.CodeHandoverState, "the proposal of the handover is not being approved")
	}
	switch to {
	case control.HandoverExporting:
		err = m.beginExport(ctx, &r)
	case control.HandoverRemoving:
		var still bool
		if still, err = m.still(ctx, r); err == nil && !still {
			return control.HandoverWork{}, control.ErrHandover(control.CodeHandoverStarted)
		}
	}
	if err != nil {
		return control.HandoverWork{}, m.internal("begin the work", err)
	}
	r.Began, r.Receipt = m.now(), a.Receipt
	if err := m.move(&r, to); err != nil {
		return control.HandoverWork{}, err
	}
	dir := m.store.dir(r.ID)
	return control.HandoverWork{HandoverInfo: r.info(), Recipient: r.Recipient, Dir: dir, File: filepath.Join(dir, ArchiveFile),
		MaxBytes: control.HandoverMaxBytes}, nil
}

// beginExport notes whether the stack runs, makes the secret of the end and the empty archive, so that it belongs to the
// user of the service.
func (m *Manager) beginExport(ctx context.Context, r *record) error {
	at, err := m.Stacks.StoppedAt(r.Stack)
	if err != nil {
		return err
	}
	up, err := m.Stacks.Running(ctx, r.Stack)
	if err != nil {
		return err
	}
	r.Ran = up && at.IsZero()
	if r.EndSHA256, r.EndSeal, err = newEndSeal(r.Recipient); err != nil {
		return err
	}
	f, err := m.store.archive(r.ID, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	return f.Close()
}

// Done takes the report of the work that Begin began.
func (m *Manager) Done(ctx context.Context, a control.HandoverDoneArgs) (control.HandoverInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.work(a.ID, a.Stack)
	if err != nil {
		return control.HandoverInfo{}, err
	}
	if a.Outcome != control.HandoverOutcomeDone && a.Outcome != control.HandoverOutcomeFailed && a.Outcome != control.HandoverOutcomeRetry {
		return control.HandoverInfo{}, control.NewError(control.CodeInvalid, "the outcome must be done, failed or retry")
	}
	switch {
	case r.State == control.HandoverExporting:
		err = m.exported(ctx, &r, a)
	case r.State == control.HandoverImporting, r.State == control.HandoverNeedsAdmin && r.Side == control.HandoverTarget:
		err = m.imported(&r, a)
	case r.State == control.HandoverRemoving:
		err = m.removed(&r, a)
	case !r.reported(a):
		err = wrongState(r)
	}
	return r.info(), err
}

// reported reports whether a is the report that led to the state of r, sent again because its answer was lost.
func (r *record) reported(a control.HandoverDoneArgs) bool {
	switch a.Outcome {
	case control.HandoverOutcomeRetry:
		return proposed[r.State] != ""
	case control.HandoverOutcomeFailed:
		return r.State == control.HandoverFailed || r.State == control.HandoverKept || r.State == control.HandoverReturning
	}
	switch r.State {
	case control.HandoverReady, control.HandoverDelivered:
		return a.SHA256 == r.SHA256
	case control.HandoverImported:
		return a.Receipt == r.Receipt
	}
	return r.State == control.HandoverRemoved
}

func (m *Manager) exported(ctx context.Context, r *record, a control.HandoverDoneArgs) error {
	at, err := m.Stacks.StoppedAt(r.Stack)
	if err != nil {
		return m.internal("look at the stack", err)
	}
	switch a.Outcome {
	case control.HandoverOutcomeRetry:
		return m.move(r, control.HandoverExportProposed)
	case control.HandoverOutcomeFailed:
		r.StoppedAt, r.Ran = at, r.Ran && !a.Restarted
		return m.giveBack(r, control.HandoverFailed, proposals.Printable(a.Message))
	}
	if a.Size <= 0 || a.Size > control.HandoverMaxBytes || !control.ValidHandoverSum(a.SHA256) || !control.ValidHandoverSum(a.ReceiptSHA256) {
		return control.NewError(control.CodeInvalid, "a finished export names the size and the checksum of the archive and the checksum of its receipt")
	}
	f, err := m.store.archive(r.ID, os.O_RDONLY)
	if err != nil {
		return m.internal("open the archive", err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() != a.Size {
		return control.NewError(control.CodeInvalid, "the archive has another size than reported")
	}
	if at, err = m.stopped(ctx, *r, at); err != nil {
		return err
	}
	r.StoppedAt, r.Size, r.SHA256, r.ReceiptSHA256 = at, a.Size, a.SHA256, a.ReceiptSHA256
	if r.End {
		return m.giveBack(r, control.HandoverEnded, "the control station ended the handover")
	}
	if err := m.move(r, control.HandoverReady); err != nil {
		return err
	}
	return m.expire(r)
}

// stopped returns the time of the stopped mark of the stack, given the one it has now. One that did not run before the
// export may have none and gets it, so that nothing starts it while the archive is on its way.
func (m *Manager) stopped(ctx context.Context, r record, at time.Time) (time.Time, error) {
	if !at.IsZero() {
		return at, nil
	}
	if r.Ran {
		return at, control.NewError(control.CodeHandoverStarted, "the stack was started while it was exported, so the archive is not its last state")
	}
	err := m.Stacks.Stop(ctx, r.Stack)
	if err == nil {
		at, err = m.Stacks.StoppedAt(r.Stack)
	}
	if err == nil && at.IsZero() {
		err = fmt.Errorf("the stack %s has no stopped mark", r.Stack)
	}
	if err != nil {
		return at, m.internal("stop the stack", err)
	}
	return at, nil
}

func (m *Manager) imported(r *record, a control.HandoverDoneArgs) error {
	switch a.Outcome {
	case control.HandoverOutcomeRetry:
		r.Receipt = ""
		return m.move(r, control.HandoverImportProposed)
	case control.HandoverOutcomeFailed:
		r.Receipt, r.Note = "", proposals.Printable(a.Message)
		return m.move(r, control.HandoverFailed)
	}
	if a.Receipt == "" {
		a.Receipt = r.Receipt
	}
	if !control.ValidHandoverSum(a.Receipt) {
		return control.NewError(control.CodeInvalid, "a finished import names the receipt of the archive, and the service has none")
	}
	r.Receipt, r.Note = a.Receipt, ""
	return m.move(r, control.HandoverImported)
}

func (m *Manager) removed(r *record, a control.HandoverDoneArgs) error {
	switch a.Outcome {
	case control.HandoverOutcomeRetry:
		return m.move(r, control.HandoverRemoveProposed)
	case control.HandoverOutcomeFailed:
		r.Note = proposals.Printable(a.Message)
		return m.move(r, control.HandoverKept)
	}
	return m.move(r, control.HandoverRemoved)
}
