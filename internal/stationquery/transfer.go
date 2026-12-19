package stationquery

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationdial"
)

// ReasonChanged: the two hosts, or two answers of one, name another size or checksum of the archive.
const ReasonChanged Reason = "archive-changed"

const (
	// pieceLimit bounds one question of a transfer, whose piece can take a while on a slow line.
	pieceLimit = time.Minute
	// maxTransferTries is how often a transfer goes on without any progress in between. With the waits of transferWait that
	// is about ten minutes.
	maxTransferTries = 12
	// maxBrokenArchives is how often the target may find another checksum at the end.
	maxBrokenArchives = 2
)

// HandoverEnd is one side of a transfer.
type HandoverEnd struct {
	Pairing pairings.Pairing
	Engine  string
}

// HandoverTransfer carries the archive of the handover ID from Source to Target.
type HandoverTransfer struct {
	ID             string
	Source, Target HandoverEnd
	// Keys are read again for every login, since a transfer outlives a swap of the key. An error ends the transfer.
	Keys func() (pairings.Keys, error)
	// Progress, when set, is told how much the target has. waiting says the transfer broke off and goes on after a while.
	Progress func(received, size int64, waiting bool)

	// wait replaces the waits between two tries in tests.
	wait func(ctx context.Context, d time.Duration) error
}

// TransferError says why a transfer ended before the target had the whole archive.
type TransferError struct {
	// Side is control.HandoverSource or control.HandoverTarget.
	Side string
	Err  *ProposalError
}

func (e *TransferError) Error() string { return e.Side + ": " + e.Err.Error() }
func (e *TransferError) Unwrap() error { return e.Err }

// Run transfers what the target does not have yet, with a session on both hosts at once, and returns nil once the target
// has the whole archive. The pieces pass through the memory alone. After a lost connection or the end of a session it asks
// the target how much it has and goes on there, after a growing wait. It ends at once with ctx, whose error it returns; every
// other error is a *TransferError or the one of Keys.
func (t HandoverTransfer) Run(ctx context.Context) error {
	if t.wait == nil {
		t.wait = sleep
	}
	r := transfer{HandoverTransfer: t}
	for tries := 0; ; {
		before := r.best
		err := r.session(ctx)
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil:
			return ctx.Err()
		}
		if r.best > before {
			tries = 0
		}
		if tries++; tries > maxTransferTries || r.broken >= maxBrokenArchives || !passing(err) {
			return err
		}
		r.progress(true)
		if err := t.wait(ctx, transferWait(tries)); err != nil {
			return err
		}
	}
}

func transferWait(tries int) time.Duration { return min(time.Second<<(tries-1), time.Minute) }

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// passing reports whether the reason of err may be gone after a while.
func passing(err error) bool {
	var e *TransferError
	if !errors.As(err, &e) {
		return false
	}
	switch e.Err.Reason {
	case ReasonNoConnection, ReasonTimeout, ReasonInvalidAnswer, ReasonRelayUnreachable:
		return true
	case ReasonRefused:
		switch e.Err.Code {
		// A deploy service that restarts makes a host say any of the first three.
		case controlserve.CodeUnavailable, control.CodeInternal, control.CodeNotFound, controlserve.CodeLimit, control.CodeHandoverOffset, control.CodeHandoverChecksum:
			return true
		}
	}
	return false
}

// transfer is one run of a HandoverTransfer.
type transfer struct {
	HandoverTransfer
	// size and sum are those of the first answer of the source, which no later answer may change.
	size int64
	sum  string
	// received is what the target has, best the most it had.
	received, best int64
	broken         int
}

func (r *transfer) progress(waiting bool) {
	if r.Progress != nil {
		r.Progress(r.received, r.size, waiting)
	}
}

func fault(side string, reason Reason) error {
	return &TransferError{Side: side, Err: &ProposalError{Reason: reason}}
}

func wrongState(side string) error {
	return &TransferError{Side: side, Err: &ProposalError{Reason: ReasonRefused, Code: control.CodeHandoverState}}
}

// session goes on with the transfer until it is done or one of the two sessions ends.
func (r *transfer) session(ctx context.Context) error {
	keys, err := r.Keys()
	if err != nil {
		return err
	}
	target, err := openPipe(ctx, control.HandoverTarget, r.Target, keys)
	if err != nil {
		return err
	}
	defer target.close()
	have, err := target.handover(control.StationHandoverStatusCommand, control.StationHandoverArgs{ID: r.ID, Engine: r.Target.Engine})
	if err != nil {
		return err
	}
	switch have.State {
	case control.HandoverOpen:
	case control.HandoverComplete, control.HandoverImportProposed, control.HandoverImporting, control.HandoverImported:
		r.received, r.size = have.Received, have.Size
		return nil
	default:
		return wrongState(control.HandoverTarget)
	}
	source, err := openPipe(ctx, control.HandoverSource, r.Source, keys)
	if err != nil {
		return err
	}
	defer source.close()
	gives, err := source.handover(control.StationHandoverStatusCommand, control.StationHandoverArgs{ID: r.ID, Engine: r.Source.Engine})
	if err != nil {
		return err
	}
	if gives.State != control.HandoverReady && gives.State != control.HandoverDelivered {
		return wrongState(control.HandoverSource)
	}
	if err := r.same(control.HandoverSource, gives.Size, gives.SHA256); err != nil {
		return err
	}
	if have.Size != 0 {
		if err := r.same(control.HandoverTarget, have.Size, have.SHA256); err != nil {
			return err
		}
	}
	r.took(have.Received)
	return r.carry(source, target)
}

// same checks size and sum, which side named, against the first answer of the source.
func (r *transfer) same(side string, size int64, sum string) error {
	if r.size == 0 && side == control.HandoverSource {
		r.size, r.sum = size, sum
	}
	if size == 0 || size != r.size || sum != r.sum {
		return fault(side, ReasonChanged)
	}
	return nil
}

func (r *transfer) took(received int64) {
	r.received, r.best = received, max(r.best, received)
	r.progress(false)
}

// carry reads and writes piece after piece until the target has the whole archive.
func (r *transfer) carry(source, target *pipe) error {
	for {
		p, err := source.piece(control.StationHandoverReadArgs{ID: r.ID, Engine: r.Source.Engine, Offset: r.received})
		if err != nil {
			return err
		}
		if err := r.same(control.HandoverSource, p.Size, p.SHA256); err != nil {
			return err
		}
		p.Engine = r.Target.Engine
		have, err := target.handover(control.StationHandoverWriteCommand, p)
		if err != nil {
			var e *ProposalError
			if errors.As(err, &e) && e.Code == control.CodeHandoverChecksum {
				r.broken++
				r.received = 0
			}
			return err
		}
		if err := r.same(control.HandoverTarget, have.Size, have.SHA256); err != nil {
			return err
		}
		if have.Received <= r.received || have.Received == r.size && have.State == control.HandoverOpen {
			return fault(control.HandoverTarget, ReasonInvalidAnswer)
		}
		r.took(have.Received)
		if have.Received == r.size {
			return nil
		}
	}
}

// pipe is an open session on one side of a transfer.
type pipe struct {
	side   string
	conn   *stationdial.Conn
	sh     *shell
	ctx    context.Context
	cancel context.CancelFunc
}

// openPipe logs in to the host of end. The session ends with ctx, or when a question takes longer than it may.
func openPipe(ctx context.Context, side string, end HandoverEnd, keys pairings.Keys) (*pipe, error) {
	p := &pipe{side: side}
	p.ctx, p.cancel = context.WithCancel(ctx)
	limit := time.AfterFunc(Limit, p.cancel)
	defer limit.Stop()
	var err error
	if p.conn, _, err = login(p.ctx, end.Pairing, keys); err == nil {
		if p.sh, err = openShell(p.conn.Client); err != nil {
			p.conn.Close()
		}
	}
	if err != nil {
		reason, said := failed(p.ctx, err)
		p.cancel()
		return nil, &TransferError{Side: side, Err: &ProposalError{Reason: reason, Message: said}}
	}
	return p, nil
}

func (p *pipe) close() {
	p.sh.close()
	p.conn.Close()
	p.cancel()
}

func (p *pipe) ask(question string, call control.StationHandoverCall) (json.RawMessage, error) {
	limit := time.AfterFunc(pieceLimit, p.cancel)
	defer limit.Stop()
	raw, err := json.Marshal(call)
	if err != nil {
		return nil, err
	}
	resp, err := exchange(p.sh.in, p.sh.br, controlserve.Request{V: control.Version, Question: question, Args: raw})
	switch {
	case err != nil:
		return nil, fault(p.side, reasonOf(p.ctx, err))
	case resp.OK && resp.Error == nil && len(resp.Result) > 0:
		return resp.Result, nil
	case !resp.OK && resp.Error != nil && len(resp.Result) == 0:
		var e *ProposalError
		if errors.As(refusedProposal(resp.Error, false), &e) {
			return nil, &TransferError{Side: p.side, Err: e}
		}
	}
	return nil, fault(p.side, ReasonInvalidAnswer)
}

func (p *pipe) handover(question string, call control.StationHandoverCall) (control.StationHandover, error) {
	raw, err := p.ask(question, call)
	if err != nil {
		return control.StationHandover{}, err
	}
	h, ok := readHandover(raw, call)
	if !ok {
		return h, fault(p.side, ReasonInvalidAnswer)
	}
	return h, nil
}

func (p *pipe) piece(call control.StationHandoverReadArgs) (control.StationHandoverPiece, error) {
	raw, err := p.ask(control.StationHandoverReadCommand, call)
	if err != nil {
		return control.StationHandoverPiece{}, err
	}
	var in control.StationHandoverPiece
	out, ok := in, json.Unmarshal(raw, &in) == nil
	if ok {
		out, ok = in.Checked(call.Engine, call)
	}
	if !ok {
		return out, fault(p.side, ReasonInvalidAnswer)
	}
	return out, nil
}
