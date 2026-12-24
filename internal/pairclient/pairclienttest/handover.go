package pairclienttest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/handover"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// HandoverStack is the stack a HandoverHost begins with.
const HandoverStack = "shop"

// HandoverHost is a fake coupled host of the role propose that keeps its handovers as the deploy service of its engine
// does. The test plays the administrator, who approves and does the work.
type HandoverHost struct {
	*Host
	Manager *handover.Manager
	// Down makes the host close each connection before the handshake.
	Down atomic.Bool
	// Older makes the host answer as one of a release that knows no handovers.
	Older atomic.Bool
	// Ignore, when set, is a question the host gives no answer to and does not do.
	Ignore atomic.Pointer[string]
	// Engine is the one engine of the host.
	Engine string

	t       testing.TB
	key     ssh.PublicKey
	receipt string

	mu        sync.Mutex
	stacks    map[string]*handoverStack
	proposals map[string]string
	asked     []string
	change    func(question string, answer []byte) []byte
}

// handoverStack is a stack of a HandoverHost. blocks are the codes of its move check.
type handoverStack struct {
	up     bool
	starts int
	mark   time.Time
	blocks []string
}

// BrokenAnswer is no answer: whoever gets it knows as little as after a lost one.
var BrokenAnswer = []byte("broken\n")

// StartHandoverHost runs a host that accepts key until the test ends. Its one stack, HandoverStack, runs.
func StartHandoverHost(t testing.TB, key ssh.PublicKey, engine string) *HandoverHost {
	t.Helper()
	h := &HandoverHost{t: t, Engine: engine, key: key, receipt: handover.NewReceipt(), stacks: map[string]*handoverStack{HandoverStack: {up: true}}, proposals: map[string]string{}}
	h.Manager = handover.New(handover.Config{StateDir: t.TempDir(), Rootless: engine != control.EngineSystem, Stacks: handoverStacks{h}, Proposals: handoverProposals{h},
		Free: func(string) (uint64, error) { return 1 << 50, nil }, Log: slog.New(slog.DiscardHandler)})
	h.Host = Start(t, Options{Invite: key, Down: h.Down.Load, Role: control.StationRolePropose, MaxLines: 1 << 20, Answer: h.answer})
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case <-h.Lines:
			case <-done:
				return
			}
		}
	}()
	return h
}

// Pairing is the pairing of a station with the host.
func (h *HandoverHost) Pairing(id string) pairings.Pairing {
	return pairings.Pairing{Address: h.Address, Port: h.Port, HostKeyType: h.KeyType, HostKeyFingerprint: h.Fingerprint, ID: id,
		Role: control.StationRolePropose, KeyFingerprint: ssh.FingerprintSHA256(h.key), PairedAt: time.Now().UTC()}
}

// Change has change replace each answer after the host did what the question asks; nil ends that.
func (h *HandoverHost) Change(change func(question string, answer []byte) []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.change = change
}

// Asked returns the questions so far.
func (h *HandoverHost) Asked() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.asked...)
}

// Stack reports whether the stack runs and how often the host started it.
func (h *HandoverHost) Stack() (up bool, starts int) { return h.StackOf(HandoverStack) }

// StackOf is Stack for the stack name.
func (h *HandoverHost) StackOf(name string) (up bool, starts int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stacks[name].up, h.stacks[name].starts
}

// AddStack gives the host another stack that runs, with blocks as the codes of its move check.
func (h *HandoverHost) AddStack(name string, blocks ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stacks[name] = &handoverStack{up: true, blocks: blocks}
}

// Handovers returns the ids of the handovers of stack, those that are over included.
func (h *HandoverHost) Handovers(stack string) (ids []string) {
	h.t.Helper()
	res, err := h.Manager.List("")
	if err != nil {
		h.t.Fatal(err)
	}
	for _, r := range res.Handovers {
		if r.Stack == stack {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

func (h *HandoverHost) answer(line string) []byte {
	var req struct {
		Question string          `json:"question"`
		Args     json.RawMessage `json:"args"`
	}
	if line == "" || json.Unmarshal([]byte(line), &req) != nil {
		return []byte("\n")
	}
	if h.Older.Load() {
		return []byte(NotAllowedAnswer)
	}
	if q := h.Ignore.Load(); q != nil && *q == req.Question {
		return BrokenAnswer
	}
	res, err := h.ask(req.Question, req.Args)
	out := []byte(nil)
	var refused *control.Error
	switch {
	case err == nil:
		out = result(res)
	case errors.As(err, &refused):
		out = refuse(refused.Code)
	default:
		out = refuse(control.CodeInternal)
	}
	h.mu.Lock()
	h.asked = append(h.asked, req.Question)
	change := h.change
	h.mu.Unlock()
	if change != nil {
		out = change(req.Question, out)
	}
	return out
}

func (h *HandoverHost) ask(question string, args json.RawMessage) (any, error) {
	switch question {
	case control.StatusCommand:
		return map[string]string{"version": control.StationMovePreviewSince}, nil
	case control.StationMovePreviewCommand:
		return h.preview(args)
	}
	call, ok := control.DecodeStationHandover(question, args)
	if !ok {
		return nil, control.NewError(control.CodeNotAllowed, "x")
	}
	engine, id := call.Target()
	if !call.Valid() {
		return nil, control.ErrHandover(control.CodeInvalid)
	}
	if engine != h.Engine {
		return nil, control.ErrHandover(control.CodeNotFound)
	}
	ctx, by := context.Background(), handover.Owner{UID: 4301, Station: "office"}
	switch a := call.(type) {
	case control.StationHandoverOpenArgs:
		return h.Manager.Open(by, a)
	case control.StationHandoverExportArgs:
		return h.Manager.Export(ctx, by, a)
	case control.StationHandoverReadArgs:
		return h.Manager.Read(by, a)
	case control.StationHandoverPiece:
		return h.Manager.Write(by, a)
	case control.StationHandoverRemoveArgs:
		return h.Manager.Remove(ctx, by, a)
	case control.StationHandoverEndArgs:
		return h.Manager.End(by, a)
	}
	switch question {
	case control.StationHandoverImportCommand:
		return h.Manager.Import(ctx, by, id)
	}
	return h.Manager.Status(by, id)
}

// preview answers what a control station asks before a move.
func (h *HandoverHost) preview(raw json.RawMessage) (any, error) {
	var a control.StationMovePreviewArgs
	if json.Unmarshal(raw, &a) != nil || a.Engine != h.Engine {
		return nil, control.NewError(control.CodeNotFound, "x")
	}
	if a.Stack == "" {
		return control.StationMovePreview{Engine: a.Engine, Host: &control.StationMoveHost{}}, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.stacks[a.Stack]
	if st == nil {
		return nil, control.NewError(control.CodeNoSuchStack, "x")
	}
	return control.StationMovePreview{Engine: a.Engine, Stack: &control.StationMoveStack{Name: a.Stack, Blocks: st.blocks, PortsComplete: true,
		Ports: []control.StationMovePort{{Protocol: "tcp", From: 443, To: 443}}}}, nil
}

// Decide sets the state of the proposal of the handover id, such as control.ProposalRejected.
func (h *HandoverHost) Decide(id, state string) {
	h.t.Helper()
	p := h.info(id).Proposal
	h.mu.Lock()
	h.proposals[p] = state
	h.mu.Unlock()
}

func (h *HandoverHost) info(id string) control.HandoverInfo {
	h.t.Helper()
	res, err := h.Manager.List(id)
	if err != nil || len(res.Handovers) != 1 {
		h.t.Fatalf("handover %s: %+v, %v", id, res, err)
	}
	return res.Handovers[0]
}

// Begin approves the proposal of the handover id and begins its work.
func (h *HandoverHost) Begin(id string) control.HandoverWork {
	h.t.Helper()
	h.Decide(id, control.ProposalApproving)
	work, err := h.Manager.Begin(context.Background(), control.HandoverArgs{ID: id, Stack: h.info(id).Stack, Proposal: h.info(id).Proposal})
	if err != nil {
		h.t.Fatal(err)
	}
	return work
}

// Export approves the export and writes archive in place of a real one.
func (h *HandoverHost) Export(id string, archive []byte) {
	h.t.Helper()
	work := h.Begin(id)
	if err := errors.Join(handoverStacks{h}.Stop(context.Background(), h.info(id).Stack), os.WriteFile(work.File, archive, 0o600)); err != nil {
		h.t.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	h.Done(id, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone, Size: int64(len(archive)), SHA256: hex.EncodeToString(sum[:]), ReceiptSHA256: handover.ReceiptSum(h.receipt)})
}

// Import approves the import and reports outcome, with the receipt a real import of the archive of source finds in it.
func (h *HandoverHost) Import(id, outcome string, source *HandoverHost) {
	h.t.Helper()
	h.Begin(id)
	a := control.HandoverDoneArgs{Outcome: outcome}
	if outcome == control.HandoverOutcomeDone {
		a.Receipt = source.receipt
	}
	h.Done(id, a)
}

// Done reports the end of the work on the handover id.
func (h *HandoverHost) Done(id string, a control.HandoverDoneArgs) {
	h.t.Helper()
	a.ID, a.Stack = id, h.info(id).Stack
	if _, err := h.Manager.Done(context.Background(), a); err != nil {
		h.t.Fatal(err)
	}
}

// Receipt is the secret of the archive of this host, which no station may show.
func (h *HandoverHost) Receipt() string { return h.receipt }

// handoverStacks are the stacks of the host.
type handoverStacks struct{ h *HandoverHost }

func (s handoverStacks) Known(stack string) bool {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	return s.h.stacks[stack] != nil
}

func (s handoverStacks) Running(_ context.Context, stack string) (bool, error) {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	return s.h.stacks[stack].up, nil
}

func (s handoverStacks) StoppedAt(stack string) (time.Time, error) {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	return s.h.stacks[stack].mark, nil
}

func (s handoverStacks) Stop(_ context.Context, stack string) error {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	st := s.h.stacks[stack]
	st.up, st.mark = false, time.Now().UTC().Truncate(time.Second)
	return nil
}

func (s handoverStacks) Start(_ context.Context, stack string) error {
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	st := s.h.stacks[stack]
	st.up, st.mark = true, time.Time{}
	st.starts++
	return nil
}

// handoverProposals are the proposals of the host.
type handoverProposals struct{ h *HandoverHost }

func (p handoverProposals) Submit(context.Context, handover.Owner, string, any) (string, error) {
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	id := fmt.Sprintf("p-%016x", len(p.h.proposals)+1)
	p.h.proposals[id] = control.ProposalOpen
	return id, nil
}

func (p handoverProposals) State(id string) (string, error) {
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	return p.h.proposals[id], nil
}

func (p handoverProposals) Close(id string) error {
	p.h.mu.Lock()
	defer p.h.mu.Unlock()
	if p.h.proposals[id] == control.ProposalOpen {
		p.h.proposals[id] = control.ProposalWithdrawn
	}
	return nil
}

// EndWithoutProof ends the handover id as a control station that sends no proof of the target does, and returns the state.
func (h *HandoverHost) EndWithoutProof(id string) string {
	h.t.Helper()
	got, err := h.Manager.End(handover.Owner{UID: 4301, Station: "office"}, control.StationHandoverEndArgs{ID: id, Engine: h.Engine})
	if err != nil {
		h.t.Fatal(err)
	}
	return got.State
}
