package handover

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	// lifetime is how long a handover waits for its end. Both sides count from their own beginning, the target first.
	lifetime = 48 * time.Hour
	// keepClosed is how long the record of a handover stays after its end, so the station can still ask for it.
	keepClosed = 14 * 24 * time.Hour
	// maxActive bounds the open handovers of one control station, maxKept all records of it, the closed ones included.
	maxActive = 4
	maxKept   = 100
	// spareBytes stays free on the disk of the target.
	spareBytes = 1 << 30
)

// Owner is the control station that asks: the user ID of its account and its id.
type Owner struct {
	UID     uint32
	Station string
}

func (o Owner) owns(r record) bool { return r.UID == o.UID && r.Station == o.Station && !r.Gone }

// Stacks is what a handover needs of the stacks of the deploy service.
type Stacks interface {
	Known(stack string) bool
	// Running reports whether a container of the stack is up.
	Running(ctx context.Context, stack string) (bool, error)
	// StoppedAt is the time of the stopped mark of the stack, zero when it has none.
	StoppedAt(stack string) (time.Time, error)
	// Stop stops the stack and marks it, Start takes the mark away and starts it.
	Stop(ctx context.Context, stack string) error
	Start(ctx context.Context, stack string) error
}

// Proposals is what a handover needs of the proposals of the deploy service.
type Proposals interface {
	// Submit submits a proposal of the station or finds the open one with the same content.
	Submit(ctx context.Context, by Owner, kind string, content any) (id string, err error)
	// State is the state of a proposal as it is shown, empty for one that is gone.
	State(id string) (string, error)
	// Close withdraws a proposal that is still open.
	Close(id string) error
}

// Config is what a Manager needs.
type Config struct {
	StateDir string
	// Rootless says that the service belongs to a rootless engine, whose stacks qhost does not remove.
	Rootless  bool
	Stacks    Stacks
	Proposals Proposals
	// Now is the clock, nil for that of the system, and Free the bytes left below a folder, nil for the real ones.
	Now  func() time.Time
	Free func(dir string) (uint64, error)
	Log  *slog.Logger
}

// Manager keeps the handovers of one deploy service.
type Manager struct {
	Config
	store store
	wake  chan struct{}
	// mu guards every file of the store.
	mu sync.Mutex
}

// New returns the manager of the handovers below c.StateDir.
func New(c Config) *Manager {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Free == nil {
		c.Free = realFree
	}
	return &Manager{Config: c, store: store{c.StateDir}, wake: make(chan struct{}, 1)}
}

func realFree(dir string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

func (m *Manager) now() time.Time { return m.Now().UTC().Truncate(time.Second) }

func (m *Manager) internal(what string, err error) error {
	m.Log.Error("stack handover: "+what, "error", err.Error())
	return control.NewError(control.CodeInternal, "internal error")
}

// find returns the handover id; one that cannot be read is an internal error.
func (m *Manager) find(id string) (record, error) {
	r, err := m.store.load(id)
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, control.ErrHandover(control.CodeNotFound)
	}
	if err != nil {
		return record{}, m.internal("read the record", err)
	}
	return r, nil
}

// own is find for the station by, up to date with its proposal and its time. One of another station does not exist for it.
func (m *Manager) own(by Owner, id string) (record, error) {
	r, err := m.find(id)
	if err != nil {
		return record{}, err
	}
	if !by.owns(r) {
		return record{}, control.ErrHandover(control.CodeNotFound)
	}
	return r, m.settle(&r)
}

// move takes r to the state to, stores it and cleans up what that state has no use for. r keeps its state when it is not
// stored.
func (m *Manager) move(r *record, to string) error {
	if !r.allows(to) {
		return control.ErrHandover(control.CodeHandoverState)
	}
	next := *r
	next.State, next.Untidy = to, true
	if next.final() {
		next.Closed = m.now()
	}
	if err := m.store.save(next); err != nil {
		return m.internal("store the record", err)
	}
	*r = next
	level := slog.LevelInfo
	if to == control.HandoverNeedsAdmin {
		level = slog.LevelWarn
	}
	m.Log.Log(context.Background(), level, "stack handover", "id", r.ID, "side", r.Side, "state", to, "stack", r.Stack, "station", r.Station, "note", r.Note)
	m.clean(r)
	return nil
}

// clean deletes the files and closes the proposal the state of r has no use for. What fails is tried again by the next
// sweep.
func (m *Manager) clean(r *record) {
	if !r.Untidy {
		return
	}
	var err error
	if !hasArchive(r.State) {
		err = m.store.drop(r.ID)
	}
	if r.Proposal != "" && proposed[r.State] == "" && working[r.State] == "" {
		err = errors.Join(err, m.Proposals.Close(r.Proposal))
	}
	if err == nil {
		next := *r
		next.Untidy = false
		if err = m.store.save(next); err == nil {
			*r = next
			return
		}
	}
	m.Log.Warn("stack handover: the files of a handover could not be cleaned up yet", "id", r.ID, "error", err.Error())
}

// add stores r as a new handover, with the private key identity when it is a target.
func (m *Manager) add(r record, identity string) (record, error) {
	if err := m.store.create(r.ID, identity); err != nil {
		return record{}, m.internal("make the folder of a handover", err)
	}
	r.Created = m.now()
	r.Expires = r.Created.Add(lifetime)
	if err := m.store.save(r); err != nil {
		return record{}, m.internal("store the record", errors.Join(err, m.store.remove(r.ID)))
	}
	m.Log.Info("stack handover", "id", r.ID, "side", r.Side, "state", r.State, "stack", r.Stack, "station", r.Station)
	return r, nil
}

// room refuses another handover of by when it has as many as one station may have, and returns all there are.
func (m *Manager) room(by Owner) ([]record, error) {
	all, _, err := m.store.all()
	if err != nil {
		return nil, m.internal("read the records", err)
	}
	active, kept := 0, 0
	for _, r := range all {
		if !by.owns(r) {
			continue
		}
		kept++
		if r.active() {
			active++
		}
	}
	if active >= maxActive || kept >= maxKept {
		return nil, control.ErrHandover(control.CodeHandoverLimit)
	}
	return all, nil
}

// submit proposes what the state to waits for and takes r there.
func (m *Manager) submit(ctx context.Context, by Owner, r *record, to string) error {
	if !r.allows(to) {
		return control.ErrHandover(control.CodeHandoverState)
	}
	id, err := m.Proposals.Submit(ctx, by, proposed[to], r.content(proposed[to]))
	if err != nil {
		return err
	}
	r.Proposal = id
	return m.move(r, to)
}

// content is the content of the proposal of kind.
func (r *record) content(kind string) any {
	switch kind {
	case control.ProposalKindStackHandoverExport:
		return control.ProposalHandoverExport{ID: r.ID, Stack: r.Stack, TargetName: r.Peer, Recipient: r.Recipient}
	case control.ProposalKindStackHandoverImport:
		return control.ProposalHandoverImport{ID: r.ID, Stack: r.Stack, SourceName: r.Peer, Recipient: r.Recipient, Size: r.Size, SHA256: r.SHA256}
	}
	return control.ProposalHandoverRemove{ID: r.ID, Stack: r.Stack, TargetName: r.Peer}
}

// answer is r as its station sees it.
func (r *record) answer() control.StationHandover {
	out := control.StationHandover{ID: r.ID, State: r.State, Recipient: r.Recipient, Size: r.Size, SHA256: r.SHA256, Received: r.Received, Expires: r.Expires}
	if r.State == control.HandoverImported {
		out.Receipt = r.Receipt
	}
	if control.HandoverOver(r.State) {
		out.EndProof = r.EndProof
	}
	return out
}

// info is r as an administrator sees it.
func (r *record) info() control.HandoverInfo {
	return control.HandoverInfo{ID: r.ID, Side: r.Side, State: r.State, Stack: r.Stack, Station: r.Station, Peer: r.Peer,
		Fingerprint: control.HandoverFingerprint(r.Recipient), Size: r.Size, SHA256: r.SHA256, Received: r.Received,
		Created: r.Created, Expires: r.Expires, Proposal: r.Proposal, Note: r.Note}
}

// NewReceipt makes the receipt of one archive, for the field of that name in its manifest.
func NewReceipt() string { return randomHex(32) }

// ReceiptSum is the checksum of a receipt, all the source keeps of it.
func ReceiptSum(receipt string) string {
	sum := sha256.Sum256([]byte(receipt))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) string {
	b := make([]byte, n)
	// It never fails (crypto/rand).
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newID() string { return fmt.Sprintf("m-%s", randomHex(16)) }
