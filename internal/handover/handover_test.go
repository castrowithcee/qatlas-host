package handover

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

var office = Owner{UID: 4301, Station: "office"}

// fakeStacks is one stack of the host.
type fakeStacks struct {
	known, up bool
	mark      time.Time
	now       func() time.Time
	starts    int
	startErr  error
	// checkFails lets a start bring the containers up and then fail.
	checkFails bool
}

func (f *fakeStacks) Known(string) bool { return f.known }

func (f *fakeStacks) Running(context.Context, string) (bool, error) { return f.up, nil }

func (f *fakeStacks) StoppedAt(string) (time.Time, error) { return f.mark, nil }

func (f *fakeStacks) Stop(context.Context, string) error {
	f.up, f.mark = false, f.now()
	return nil
}

func (f *fakeStacks) Start(context.Context, string) error {
	f.starts++
	if f.startErr != nil {
		return f.startErr
	}
	f.up, f.mark = true, time.Time{}
	if f.checkFails {
		return errors.New("not healthy")
	}
	return nil
}

type fakeProposals struct {
	states  map[string]string
	content map[string]string
	err     error
}

func (f *fakeProposals) Submit(_ context.Context, _ Owner, kind string, content any) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	raw, _ := json.Marshal(content)
	id := fmt.Sprintf("p-%016x", len(f.states)+1)
	f.states[id], f.content[id] = control.ProposalOpen, kind+" "+string(raw)
	return id, nil
}

func (f *fakeProposals) State(id string) (string, error) { return f.states[id], nil }

func (f *fakeProposals) Close(id string) error {
	if f.states[id] == control.ProposalOpen {
		f.states[id] = control.ProposalWithdrawn
	}
	return nil
}

// side is one host of a handover.
type side struct {
	*Manager
	t      *testing.T
	stacks *fakeStacks
	props  *fakeProposals
	log    *bytes.Buffer
	clock  *time.Time
	free   uint64
}

func newSide(t *testing.T, clock *time.Time) *side {
	t.Helper()
	s := &side{t: t, clock: clock, log: &bytes.Buffer{}, free: 1 << 50,
		props: &fakeProposals{states: map[string]string{}, content: map[string]string{}}}
	s.stacks = &fakeStacks{known: true, up: true, now: func() time.Time { return *clock }}
	s.restart(t.TempDir())
	return s
}

// restart replaces the manager by a new one over the same folder, as a restart of the service does.
func (s *side) restart(dir string) {
	rootless := s.Manager != nil && s.Rootless
	s.Manager = New(Config{StateDir: dir, Rootless: rootless, Stacks: s.stacks, Proposals: s.props, Now: func() time.Time { return *s.clock },
		Free: func(string) (uint64, error) { return s.free, nil }, Log: slog.New(slog.NewTextHandler(s.log, nil))})
}

func (s *side) record(id string) record {
	s.t.Helper()
	r, err := s.store.load(id)
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

func (s *side) wantState(id, state string) record {
	s.t.Helper()
	r := s.record(id)
	if r.State != state {
		s.t.Fatalf("state %q (%s), want %q", r.State, r.Note, state)
	}
	return r
}

func (s *side) has(id, file string) bool {
	_, err := os.Lstat(filepath.Join(s.store.dir(id), file))
	return err == nil
}

func (s *side) approve(id string) control.HandoverArgs {
	p := s.record(id).Proposal
	s.props.states[p] = control.ProposalApproving
	return control.HandoverArgs{ID: id, Stack: "shop", Proposal: p}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var ce *control.Error
	if !errors.As(err, &ce) || ce.Code != code {
		t.Fatalf("error %v, want %s", err, code)
	}
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func randomBytes(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(rand.Uint32())
	}
	return out
}

// trip is a handover between two hosts, with what root does on each.
type trip struct {
	t       *testing.T
	a, b    *side
	clock   *time.Time
	id      string
	data    []byte
	receipt string
}

func newTrip(t *testing.T) *trip {
	t.Helper()
	clock := time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)
	return &trip{t: t, clock: &clock, a: newSide(t, &clock), b: newSide(t, &clock), data: randomBytes(control.HandoverPieceBytes*2 + 100), receipt: NewReceipt()}
}

func (x *trip) ok(err error) {
	x.t.Helper()
	if err != nil {
		x.t.Fatal(err)
	}
}

func (x *trip) pass(d time.Duration) { *x.clock = x.clock.Add(d) }

func (x *trip) propose() {
	x.t.Helper()
	h, err := x.b.Open(office, control.StationHandoverOpenArgs{Stack: "shop", SourceName: "old"})
	x.ok(err)
	x.id = h.ID
	if _, ok := h.Checked(control.EngineSystem, ""); !ok || h.State != control.HandoverOpen {
		x.t.Fatalf("open = %+v", h)
	}
	h, err = x.a.Export(context.Background(), office, control.StationHandoverExportArgs{ID: h.ID, Stack: "shop", Recipient: h.Recipient, TargetName: "new"})
	x.ok(err)
	if _, ok := h.Checked(control.EngineSystem, x.id); !ok || h.State != control.HandoverExportProposed {
		x.t.Fatalf("export = %+v", h)
	}
}

// export lets root write the archive, and report when report is set.
func (x *trip) export(report bool) control.HandoverDoneArgs {
	x.t.Helper()
	work, err := x.a.Begin(context.Background(), x.a.approve(x.id))
	x.ok(err)
	release, err := Hold(work.Dir)
	x.ok(err)
	if report {
		defer release()
	} else {
		x.t.Cleanup(release)
	}
	x.ok(x.a.stacks.Stop(context.Background(), "shop"))
	f, err := OpenArchive(work.Dir, os.O_WRONLY)
	x.ok(err)
	_, err = f.Write(x.data)
	x.ok(errors.Join(err, f.Close()))
	done := control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeDone, Size: int64(len(x.data)), SHA256: sumOf(x.data), ReceiptSHA256: ReceiptSum(x.receipt)}
	if report {
		_, err = x.a.Done(context.Background(), done)
		x.ok(err)
	}
	return done
}

func (x *trip) piece(offset int64) control.StationHandoverPiece {
	x.t.Helper()
	p, err := x.a.Read(office, control.StationHandoverReadArgs{ID: x.id, Offset: offset})
	x.ok(err)
	return p
}

func (x *trip) transfer() {
	x.t.Helper()
	for at := int64(0); at < int64(len(x.data)); {
		p := x.piece(at)
		h, err := x.b.Write(office, p)
		x.ok(err)
		if at += int64(len(p.Data)); h.Received != at {
			x.t.Fatalf("received %d, want %d", h.Received, at)
		}
	}
	x.b.wantState(x.id, control.HandoverComplete)
	x.a.wantState(x.id, control.HandoverDelivered)
}

// begin proposes the import and lets root begin it.
func (x *trip) begin() {
	x.t.Helper()
	_, err := x.b.Import(context.Background(), office, x.id)
	x.ok(err)
	_, err = x.b.Begin(context.Background(), x.b.approve(x.id))
	x.ok(err)
}

func (x *trip) importDone(outcome string) {
	x.t.Helper()
	a := control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: outcome}
	if outcome == control.HandoverOutcomeDone {
		a.Receipt = x.receipt
	}
	_, err := x.b.Done(context.Background(), a)
	x.ok(err)
}

func (x *trip) remove() error {
	x.t.Helper()
	h, err := x.b.Status(office, x.id)
	x.ok(err)
	if h.Receipt == "" {
		x.t.Fatalf("no receipt: %+v", h)
	}
	_, err = x.a.Remove(context.Background(), office, control.StationHandoverRemoveArgs{ID: x.id, Receipt: h.Receipt})
	return err
}

func TestAHandoverGoesFromTheSourceToTheTarget(t *testing.T) {
	x := newTrip(t)
	x.propose()
	key := string(readFileOf(t, x.b, x.id, identityFile))
	x.export(true)
	x.transfer()
	_, err := x.b.Import(context.Background(), office, x.id)
	x.ok(err)
	archive, err := x.b.Key(control.HandoverArgs{ID: x.id, Stack: "shop"})
	x.ok(err)
	if id, err := age.ParseX25519Identity(archive.Identity); err != nil || id.Recipient().String() != x.a.record(x.id).Recipient {
		t.Fatalf("the key does not fit the recipient: %v", err)
	}
	f, err := OpenArchive(archive.Dir, os.O_RDONLY)
	x.ok(err)
	defer f.Close()
	if got := readFileOf(t, x.b, x.id, ArchiveFile); !bytes.Equal(got, x.data) {
		t.Fatal("the target has another archive")
	}
	_, err = x.b.Begin(context.Background(), x.b.approve(x.id))
	x.ok(err)
	if h, err := x.b.Status(office, x.id); err != nil || h.Receipt != "" {
		t.Fatalf("a receipt before the import: %+v, %v", h, err)
	}
	x.importDone(control.HandoverOutcomeDone)
	if x.b.has(x.id, identityFile) || x.b.has(x.id, ArchiveFile) {
		t.Error("the key or the archive outlived the import")
	}
	x.ok(x.remove())
	if x.a.has(x.id, ArchiveFile) || x.a.stacks.starts != 0 {
		t.Error("the archive is left, or the stack was started")
	}
	_, err = x.a.Begin(context.Background(), x.a.approve(x.id))
	x.ok(err)
	_, err = x.a.Done(context.Background(), control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeDone})
	x.ok(err)
	x.a.wantState(x.id, control.HandoverRemoved)
	x.wantNoSecret(strings.TrimSpace(key), x.b.record(x.id).EndProof)
}

// wantNoSecret checks that neither the receipt nor one of the secrets, such as the key, is in a log, a proposal or a list.
func (x *trip) wantNoSecret(secrets ...string) {
	x.t.Helper()
	seen := x.a.log.String() + x.b.log.String()
	for _, s := range []*side{x.a, x.b} {
		list, err := s.List("")
		x.ok(err)
		raw, _ := json.Marshal(list)
		seen += string(raw)
		for _, c := range s.props.content {
			seen += c
		}
	}
	for _, s := range append(secrets, x.receipt) {
		if len(s) < 60 || strings.Contains(seen, s) {
			x.t.Errorf("a secret is shown: %s", seen)
		}
	}
}

func readFileOf(t *testing.T, s *side, id, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.store.dir(id), name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTheTransferGoesOnWhereItStopped(t *testing.T) {
	x := newTrip(t)
	x.propose()
	x.export(true)
	first, second := x.piece(0), x.piece(control.HandoverPieceBytes)
	_, err := x.b.Write(office, second)
	wantCode(t, err, control.CodeHandoverOffset)
	_, err = x.b.Write(office, first)
	x.ok(err)
	// A crash left bytes the record does not know of.
	f, err := x.b.store.archive(x.id, os.O_WRONLY)
	x.ok(err)
	_, err = f.WriteAt(randomBytes(len(x.data)), control.HandoverPieceBytes)
	x.ok(errors.Join(err, f.Close()))
	x.b.restart(x.b.StateDir)
	if h, err := x.b.Status(office, x.id); err != nil || h.Received != control.HandoverPieceBytes || h.State != control.HandoverOpen {
		t.Fatalf("after a restart: %+v, %v", h, err)
	}
	if h, err := x.b.Write(office, first); err != nil || h.Received != control.HandoverPieceBytes {
		t.Fatalf("the same piece again: %+v, %v", h, err)
	}
	other := first
	other.Data = randomBytes(len(first.Data))
	_, err = x.b.Write(office, other)
	wantCode(t, err, control.CodeHandoverOffset)
	x.ok(func() error { _, err := x.b.Write(office, second); return err }())
	last := x.piece(2 * control.HandoverPieceBytes)
	for range 2 { // the answer to the last piece may be lost, too
		h, err := x.b.Write(office, last)
		x.ok(err)
		if h.State != control.HandoverComplete || h.Received != h.Size {
			t.Fatalf("complete: %+v", h)
		}
	}
	if !bytes.Equal(readFileOf(t, x.b, x.id, ArchiveFile), x.data) {
		t.Fatal("the target has another archive")
	}
}

func TestAnArchiveWithAnotherChecksumIsWrittenFromTheStart(t *testing.T) {
	x := newTrip(t)
	x.propose()
	p := control.StationHandoverPiece{ID: x.id, Size: 100, SHA256: sumOf(randomBytes(100)), Data: randomBytes(100)}
	_, err := x.b.Write(office, p)
	wantCode(t, err, control.CodeHandoverChecksum)
	if h, err := x.b.Status(office, x.id); err != nil || h.Received != 0 || h.Size != 0 || h.State != control.HandoverOpen {
		t.Fatalf("%+v, %v", h, err)
	}
	p.SHA256 = sumOf(p.Data)
	if h, err := x.b.Write(office, p); err != nil || h.State != control.HandoverComplete {
		t.Fatalf("%+v, %v", h, err)
	}
}

func TestTheTargetTakesOnlyWhatFits(t *testing.T) {
	x := newTrip(t)
	x.propose()
	p := control.StationHandoverPiece{ID: x.id, Size: 100 << 20, SHA256: sumOf(nil), Data: randomBytes(10)}
	x.b.free = spareBytes + 100<<20 - 1
	_, err := x.b.Write(office, p)
	wantCode(t, err, control.CodeHandoverSpace)
	x.b.free = 1 << 50
	_, err = x.b.Write(office, p)
	x.ok(err)
	other, err := x.b.Open(office, control.StationHandoverOpenArgs{Stack: "blog", SourceName: "old"})
	x.ok(err)
	p.ID, p.Size = other.ID, control.HandoverMaxBytes
	_, err = x.b.Write(office, p)
	wantCode(t, err, control.CodeHandoverSpace)
	// The size and the checksum stay those of the first piece.
	_, err = x.b.Write(office, control.StationHandoverPiece{ID: x.id, Offset: 10, Size: 50, SHA256: sumOf(nil), Data: []byte("x")})
	wantCode(t, err, control.CodeHandoverOffset)
}

func TestAHandoverBelongsToItsStation(t *testing.T) {
	x := newTrip(t)
	x.propose()
	x.export(true)
	for _, by := range []Owner{{UID: office.UID, Station: "branch"}, {UID: 1, Station: office.Station}} {
		_, err := x.b.Status(by, x.id)
		wantCode(t, err, control.CodeNotFound)
		_, err = x.a.Read(by, control.StationHandoverReadArgs{ID: x.id})
		wantCode(t, err, control.CodeNotFound)
		_, err = x.b.Write(by, control.StationHandoverPiece{ID: x.id, Size: 1, Data: []byte("x")})
		wantCode(t, err, control.CodeNotFound)
		_, err = x.a.End(by, control.StationHandoverEndArgs{ID: x.id})
		wantCode(t, err, control.CodeNotFound)
		_, err = x.a.Export(context.Background(), by, control.StationHandoverExportArgs{ID: x.id, Stack: "blog", Recipient: x.a.record(x.id).Recipient, TargetName: "new"})
		wantCode(t, err, control.CodeHandoverState)
	}
	x.a.wantState(x.id, control.HandoverReady)
}

func TestAStationHasFewOpenHandovers(t *testing.T) {
	x := newTrip(t)
	open := func(by Owner) (control.StationHandover, error) {
		return x.b.Open(by, control.StationHandoverOpenArgs{Stack: "shop", SourceName: "old"})
	}
	var last control.StationHandover
	var err error
	for range maxActive {
		last, err = open(office)
		x.ok(err)
	}
	_, err = open(office)
	wantCode(t, err, control.CodeHandoverLimit)
	if _, err := open(Owner{UID: office.UID, Station: "branch"}); err != nil {
		t.Fatalf("the limit of one station binds another: %v", err)
	}
	_, err = x.b.End(office, control.StationHandoverEndArgs{ID: last.ID})
	x.ok(err)
	_, err = open(office)
	x.ok(err)
}

func TestTheSameExportIsProposedOnce(t *testing.T) {
	x := newTrip(t)
	x.propose()
	a := control.StationHandoverExportArgs{ID: x.id, Stack: "shop", Recipient: x.a.record(x.id).Recipient, TargetName: "new"}
	if h, err := x.a.Export(context.Background(), office, a); err != nil || h.State != control.HandoverExportProposed || len(x.a.props.states) != 1 {
		t.Fatalf("%+v, %v, %v", h, err, x.a.props.states)
	}
	a.ID = newID()
	_, err := x.a.Export(context.Background(), office, a)
	wantCode(t, err, control.CodeBusy)
	a.Stack = "gone"
	x.a.stacks.known = false
	_, err = x.a.Export(context.Background(), office, a)
	wantCode(t, err, control.CodeNoSuchStack)
	// The host that is the target of the id is not its source, too.
	a = control.StationHandoverExportArgs{ID: x.id, Stack: "shop", Recipient: a.Recipient, TargetName: "new"}
	_, err = x.b.Export(context.Background(), office, a)
	wantCode(t, err, control.CodeHandoverState)
}

func TestARecordOfAnotherFormatIsRefusedAndKept(t *testing.T) {
	x := newTrip(t)
	x.propose()
	path := filepath.Join(x.b.store.dir(x.id), recordFile)
	raw := string(readFileOf(t, x.b, x.id, recordFile))
	members := strings.Trim(strings.Replace(raw, `"format":1,`, "", 1), "{}")
	for name, doc := range formatnumtest.Cases("format", recordFormat, members) {
		formatnumtest.Seed(t, path, doc)
		_, err := x.b.store.load(x.id)
		formatnumtest.Refused(t, err, path)
		x.b.Sweep(context.Background())
		if list, err := x.b.List(""); err != nil || len(list.Handovers) != 0 || len(list.Unreadable) != 1 {
			t.Errorf("%s: %+v, %v", name, list, err)
		}
		formatnumtest.Unchanged(t, path, doc)
		if !x.b.has(x.id, identityFile) {
			t.Errorf("%s: the key is gone", name)
		}
	}
}
