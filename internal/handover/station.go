package handover

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"os"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The questions of a control station. Each takes arguments that passed their own check and answers only the station that
// began the handover.

// Open begins a handover on the target and makes the key of it.
func (m *Manager) Open(by Owner, a control.StationHandoverOpenArgs) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.room(by); err != nil {
		return control.StationHandover{}, err
	}
	key, err := age.GenerateX25519Identity()
	if err != nil {
		return control.StationHandover{}, m.internal("make a key", err)
	}
	r, err := m.add(record{ID: newID(), Side: control.HandoverTarget, State: control.HandoverOpen, UID: by.UID, Station: by.Station,
		Stack: a.Stack, Peer: a.SourceName, Recipient: key.Recipient().String()}, key.String())
	return r.answer(), err
}

// Export begins a handover on the source and proposes the export. The same question again answers how it stands.
func (m *Manager) Export(ctx context.Context, by Owner, a control.StationHandoverExportArgs) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, err := m.own(by, a.ID); err == nil {
		if r.Side != control.HandoverSource || r.Stack != a.Stack || r.Recipient != a.Recipient {
			return control.StationHandover{}, control.ErrHandover(control.CodeHandoverState)
		}
		return r.answer(), nil
	}
	if !m.Stacks.Known(a.Stack) {
		return control.StationHandover{}, control.ErrHandover(control.CodeNoSuchStack)
	}
	all, err := m.room(by)
	if err != nil {
		return control.StationHandover{}, err
	}
	for _, r := range all {
		// An id is random, so one that is taken belongs to this host as the target or to another station.
		if r.ID == a.ID {
			return control.StationHandover{}, control.ErrHandover(control.CodeHandoverState)
		}
		if r.Side == control.HandoverSource && r.Stack == a.Stack && r.active() {
			return control.StationHandover{}, control.ErrHandover(control.CodeBusy)
		}
	}
	r := record{ID: a.ID, Side: control.HandoverSource, State: control.HandoverExportProposed, UID: by.UID, Station: by.Station,
		Stack: a.Stack, Peer: a.TargetName, Recipient: a.Recipient}
	// The proposal comes first: without it the record would wait for nothing.
	if r.Proposal, err = m.Proposals.Submit(ctx, by, control.ProposalKindStackHandoverExport, r.content(control.ProposalKindStackHandoverExport)); err != nil {
		return control.StationHandover{}, err
	}
	stored, err := m.add(r, "")
	if err != nil {
		return control.StationHandover{}, errors.Join(err, m.Proposals.Close(r.Proposal))
	}
	return stored.answer(), nil
}

// Status answers how the handover stands.
func (m *Manager) Status(by Owner, id string) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.own(by, id)
	return r.answer(), err
}

// Read answers the piece of the archive at the offset. With the last piece the target may have all of it.
func (m *Manager) Read(by Owner, a control.StationHandoverReadArgs) (control.StationHandoverPiece, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.own(by, a.ID)
	if err != nil {
		return control.StationHandoverPiece{}, err
	}
	if r.State != control.HandoverReady && r.State != control.HandoverDelivered {
		return control.StationHandoverPiece{}, control.ErrHandover(control.CodeHandoverState)
	}
	if a.Offset >= r.Size {
		return control.StationHandoverPiece{}, control.ErrHandover(control.CodeHandoverOffset)
	}
	f, err := m.store.archive(r.ID, os.O_RDONLY)
	if err != nil {
		return control.StationHandoverPiece{}, m.internal("open the archive", err)
	}
	defer f.Close()
	data := make([]byte, min(control.HandoverPieceBytes, r.Size-a.Offset))
	if _, err := f.ReadAt(data, a.Offset); err != nil {
		return control.StationHandoverPiece{}, m.internal("read the archive", err)
	}
	if r.State == control.HandoverReady && a.Offset+int64(len(data)) == r.Size {
		if err := m.move(&r, control.HandoverDelivered); err != nil {
			return control.StationHandoverPiece{}, err
		}
	}
	return control.StationHandoverPiece{ID: r.ID, Offset: a.Offset, Size: r.Size, SHA256: r.SHA256, Data: data, EndSeal: r.EndSeal}, nil
}

// Write stores a piece of the archive, which must follow the last one. With the last piece the checksum must be right.
func (m *Manager) Write(by Owner, p control.StationHandoverPiece) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.own(by, p.ID)
	if err != nil {
		return control.StationHandover{}, err
	}
	if r.Side != control.HandoverTarget || !hasArchive(r.State) {
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverState)
	}
	if r.Size != 0 && (r.Size != p.Size || r.SHA256 != p.SHA256) {
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverOffset)
	}
	if err := m.fits(r, p); err != nil {
		return control.StationHandover{}, err
	}
	f, err := m.store.archive(r.ID, os.O_RDWR|os.O_CREATE)
	if err != nil {
		return control.StationHandover{}, m.internal("open the archive", err)
	}
	defer f.Close()
	if p.Offset+int64(len(p.Data)) <= r.Received {
		return r.answer(), repeated(f, p)
	}
	if p.Offset != r.Received {
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverOffset)
	}
	if r.EndProof == "" && len(p.EndSeal) > 0 {
		if r.EndProof, err = m.unseal(r.ID, p.EndSeal); err != nil {
			return control.StationHandover{}, err
		}
	}
	return m.take(f, r, p)
}

// fits checks the room for what is missing of the archive, and with the first piece also what all archives may have.
func (m *Manager) fits(r record, p control.StationHandoverPiece) error {
	if r.Size == 0 {
		all, _, err := m.store.all()
		if err != nil {
			return m.internal("read the records", err)
		}
		total := p.Size
		for _, o := range all {
			if o.Side == control.HandoverTarget && hasArchive(o.State) {
				total += o.Size
			}
		}
		if total > control.HandoverMaxBytes {
			return control.ErrHandover(control.CodeHandoverSpace)
		}
	}
	free, err := m.Free(m.store.dir(r.ID))
	if err != nil {
		return m.internal("measure the free space", err)
	}
	if missing := p.Size - r.Received; missing > 0 && free < uint64(missing)+spareBytes {
		return control.ErrHandover(control.CodeHandoverSpace)
	}
	return nil
}

// repeated accepts a piece the archive has already when it is the same.
func repeated(f io.ReaderAt, p control.StationHandoverPiece) error {
	have := make([]byte, len(p.Data))
	if _, err := f.ReadAt(have, p.Offset); err != nil || subtle.ConstantTimeCompare(have, p.Data) != 1 {
		return control.ErrHandover(control.CodeHandoverOffset)
	}
	return nil
}

// take appends the piece p to the archive f. The record names only what is flushed to disk, so a crash leaves at most
// bytes behind it that the next piece overwrites.
func (m *Manager) take(f *os.File, r record, p control.StationHandoverPiece) (control.StationHandover, error) {
	sum, err := resume(r.Sum)
	if err != nil {
		return control.StationHandover{}, m.internal("go on with the checksum", err)
	}
	if _, err = f.WriteAt(p.Data, p.Offset); err == nil {
		err = f.Sync()
	}
	if err != nil {
		return control.StationHandover{}, m.internal("write the archive", err)
	}
	_, _ = sum.Write(p.Data)
	r.Size, r.SHA256, r.Received = p.Size, p.SHA256, p.Offset+int64(len(p.Data))
	if r.Received < r.Size {
		if r.Sum, err = sum.(encoding.BinaryMarshaler).MarshalBinary(); err == nil {
			err = m.store.save(r)
		}
		if err != nil {
			return control.StationHandover{}, m.internal("store the record", err)
		}
		return r.answer(), nil
	}
	r.Sum = nil
	if hex.EncodeToString(sum.Sum(nil)) != r.SHA256 {
		r.Size, r.SHA256, r.Received = 0, "", 0
		if err := errors.Join(f.Truncate(0), m.store.save(r)); err != nil {
			return control.StationHandover{}, m.internal("drop a broken archive", err)
		}
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverChecksum)
	}
	if err := f.Truncate(r.Size); err != nil {
		return control.StationHandover{}, m.internal("write the archive", err)
	}
	err = m.move(&r, control.HandoverComplete)
	return r.answer(), err
}

func resume(state []byte) (hash.Hash, error) {
	sum := sha256.New()
	if len(state) == 0 {
		return sum, nil
	}
	return sum, sum.(encoding.BinaryUnmarshaler).UnmarshalBinary(state)
}

// Import proposes the import of the archive, which must be complete.
func (m *Manager) Import(ctx context.Context, by Owner, id string) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.own(by, id)
	if err != nil {
		return control.StationHandover{}, err
	}
	switch r.State {
	case control.HandoverImportProposed, control.HandoverImporting, control.HandoverImported:
		return r.answer(), nil
	}
	err = m.submit(ctx, by, &r, control.HandoverImportProposed)
	return r.answer(), err
}

// Remove takes the receipt of the target, after which the stack never starts here by itself, and proposes to remove it.
func (m *Manager) Remove(ctx context.Context, by Owner, a control.StationHandoverRemoveArgs) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.own(by, a.ID)
	if err != nil {
		return control.StationHandover{}, err
	}
	if r.Side != control.HandoverSource || r.ReceiptSHA256 == "" {
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverState)
	}
	if subtle.ConstantTimeCompare([]byte(ReceiptSum(a.Receipt)), []byte(r.ReceiptSHA256)) != 1 {
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverReceipt)
	}
	switch {
	case r.State == control.HandoverKept && m.Rootless:
		return control.StationHandover{}, control.ErrHandover(control.CodeOtherEngine)
	case r.State == control.HandoverRemoveProposed, r.State == control.HandoverRemoving, r.State == control.HandoverRemoved, r.State == control.HandoverKept:
		return r.answer(), nil
	case !r.allows(control.HandoverRemoveProposed):
		return control.StationHandover{}, control.ErrHandover(control.CodeHandoverState)
	case m.Rootless:
		return control.StationHandover{}, m.keep(&r, "the stack runs on the other host; qhost does not remove a stack of a rootless engine, so it stays here, stopped", control.CodeOtherEngine)
	}
	switch still, err := m.still(ctx, r); {
	case err != nil:
		return control.StationHandover{}, m.internal("look at the stack", err)
	case !still:
		return control.StationHandover{}, m.keep(&r, "the stack runs on the other host, but it was started or changed here since the export, so it is not removed", control.CodeHandoverStarted)
	}
	err = m.submit(ctx, by, &r, control.HandoverRemoveProposed)
	return r.answer(), err
}

// keep leaves the stack here for good and returns the refusal with code.
func (m *Manager) keep(r *record, note, code string) error {
	r.Note = note
	if err := m.move(r, control.HandoverKept); err != nil {
		return err
	}
	return control.ErrHandover(code)
}

// still reports whether the stack stands as the export left it.
func (m *Manager) still(ctx context.Context, r record) (bool, error) {
	at, err := m.Stacks.StoppedAt(r.Stack)
	if err != nil || at.IsZero() || !at.Equal(r.StoppedAt) {
		return false, err
	}
	up, err := m.Stacks.Running(ctx, r.Stack)
	return !up, err
}

// End ends the handover. The target refuses it once the import runs. The source starts the stack again when it ran, unless
// it has the receipt of the target, and once the target may have the whole archive only with the proof of the target.
func (m *Manager) End(by Owner, a control.StationHandoverEndArgs) (control.StationHandover, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.own(by, a.ID)
	if err != nil {
		return control.StationHandover{}, err
	}
	const note = "the control station ended the handover"
	switch r.State {
	case control.HandoverImporting:
		err = control.ErrHandover(control.CodeHandoverImporting)
	case control.HandoverImported:
		err = control.ErrHandover(control.CodeHandoverImported)
	case control.HandoverOpen, control.HandoverComplete, control.HandoverImportProposed, control.HandoverExportProposed:
		r.Note = note
		err = m.move(&r, control.HandoverEnded)
	case control.HandoverExporting:
		r.End = true
		if serr := m.store.save(r); serr != nil {
			err = m.internal("store the record", serr)
		}
	case control.HandoverRemoveProposed:
		r.Note = note + "; the stack runs on the other host and stays here, stopped"
		err = m.move(&r, control.HandoverKept)
	case control.HandoverNeedsAdmin:
		switch {
		case r.Side == control.HandoverTarget:
			err = control.ErrHandover(control.CodeHandoverImporting)
		case r.After != "": // the handover gave the stack back before, and it did not start
			err = m.giveBack(&r, control.HandoverEnded, note)
		default:
			err = m.endDelivered(&r, a.Proof, note)
		}
	case control.HandoverDelivered:
		err = m.endDelivered(&r, a.Proof, note)
	case control.HandoverReady:
		err = m.giveBack(&r, control.HandoverEnded, note)
	}
	if err != nil {
		return control.StationHandover{}, err
	}
	return r.answer(), nil
}
