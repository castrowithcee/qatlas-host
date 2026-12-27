package station

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// moving is a station that moves the stacks shop, blog and wiki from a to b, without a service: each pass is a call.
type moving struct {
	*move
	id string
	// late is what the clock of the station is ahead.
	late time.Duration
}

var movedStacks = []string{pairclienttest.HandoverStack, "blog", "wiki"}

func newMoving(t *testing.T, blocks ...string) *moving {
	t.Helper()
	m := &moving{move: newMove(t, control.EngineSystem)}
	m.a.AddStack("blog", blocks...)
	m.a.AddStack("wiki")
	m.s.Now = func() time.Time { return time.Now().Add(m.late) }
	st, err := m.s.StartMove(m.selection(), func(string) {})
	if err != nil || st.State != control.MoveRunning || len(st.Stacks) != 3 {
		t.Fatalf("start %+v, %v", st, err)
	}
	m.id = st.ID
	return m
}

func (m *moving) selection() control.ControlMovePreviewArgs {
	a := control.ControlMovePreviewArgs{Source: m.args.Source, Target: m.args.Target}
	for _, s := range movedStacks {
		a.Stacks = append(a.Stacks, control.ControlMoveStack{Stack: s})
	}
	return a
}

func (m *moving) pass() control.ControlMove {
	m.t.Helper()
	return m.done(m.s.ContinueMove(control.ControlMoveArgs{ID: m.id}, func(string) {}))
}

func (m *moving) stop() control.ControlMove {
	m.t.Helper()
	return m.done(m.s.CancelMove(control.ControlMoveArgs{ID: m.id}, func(string) {}))
}

func (m *moving) done(st control.ControlMove, err error) control.ControlMove {
	m.t.Helper()
	if err != nil {
		m.t.Fatal(err)
	}
	raw, _ := json.Marshal(st)
	m.seen.Write(raw)
	return st
}

// until goes on until the stack i is at step, and checks that no later one began.
func (m *moving) until(i int, step string) control.ControlMoveProgress {
	m.t.Helper()
	var st control.ControlMove
	testwait.Until(m.t, time.Minute, "the step "+step+" of "+movedStacks[i], func() bool {
		st = m.pass()
		for _, later := range st.Stacks[i+1:] {
			if st.Stacks[i].Result == "" && (later.Step != control.MoveStepWaiting && later.Result == "" || later.Handover != "") {
				m.t.Fatalf("%s began before the end of %s: %+v", later.Stack, movedStacks[i], later)
			}
		}
		if st.Stacks[i].Step == step {
			return true
		}
		if st.Stacks[i].Step == control.MoveStepBack {
			m.a.Manager.Sweep(context.Background()) // starts the stack
		}
		time.Sleep(10 * time.Millisecond) // leaves the transfer its share
		return false
	})
	return st.Stacks[i]
}

// moves leads the stack i to the target, with every approval.
func (m *moving) moves(i int) control.ControlMoveProgress {
	m.t.Helper()
	at := m.until(i, control.MoveStepApproveExport)
	if at.On != control.HandoverSource || at.Fingerprint == "" {
		m.t.Fatalf("export: %+v", at)
	}
	m.a.Export(at.Handover, m.archive)
	if at = m.until(i, control.MoveStepApproveImport); at.On != control.HandoverTarget || at.SHA256 == "" {
		m.t.Fatalf("import: %+v", at)
	}
	m.b.Import(at.Handover, control.HandoverOutcomeDone, m.a)
	if at = m.until(i, control.MoveStepApproveRemoval); at.On != control.HandoverSource {
		m.t.Fatalf("removal: %+v", at)
	}
	m.a.Begin(at.Handover)
	m.a.Done(at.Handover, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone})
	return m.until(i, control.MoveStepOver)
}

func (m *moving) wantResult(st control.ControlMoveProgress, result, reason, on string) {
	m.t.Helper()
	if st.Result != result || st.Reason != reason || st.ReasonOn != on || st.Step != control.MoveStepOver || st.Code != "" {
		m.t.Fatalf("got %+v, want %s because of %q on %q", st, result, reason, on)
	}
}

func (m *moving) wantRuns(stack string, starts int) {
	m.t.Helper()
	if up, n := m.a.StackOf(stack); !up || n != starts {
		m.t.Fatalf("%s runs on the source: %v after %d starts, want %d", stack, up, n, starts)
	}
}

func TestThreeStacksMoveInTurnAndTheOneThatFailsStays(t *testing.T) {
	m := newMoving(t)
	first := m.moves(0)
	m.wantResult(first, control.MoveResultMoved, "", "")
	if len(first.Todo) != 2 || first.Todo[0].Code != control.MoveTodoDNS || first.Todo[0].Values[0] != m.args.Target ||
		first.Todo[1].Code != control.MoveTodoPorts || !slices.Equal(first.Todo[1].Values, []string{"tcp/443"}) {
		t.Errorf("todo %+v", first.Todo)
	}
	at := m.until(1, control.MoveStepApproveExport)
	m.a.Export(at.Handover, m.archive)
	at = m.until(1, control.MoveStepApproveImport)
	m.b.Import(at.Handover, control.HandoverOutcomeFailed, m.a)
	at = m.until(1, control.MoveStepOver)
	m.wantResult(at, control.MoveResultStays, control.MoveReasonFailed, control.HandoverTarget)
	m.wantRuns("blog", 1)
	if len(at.Todo) != 0 {
		t.Errorf("todo of a stack that stays: %+v", at.Todo)
	}
	m.wantResult(m.moves(2), control.MoveResultMoved, "", "")
	if st := m.pass(); st.State != control.MoveOver {
		t.Fatalf("end %+v", st)
	}
	for where, text := range map[string]string{"an answer": m.seen.String(), "the log": m.log.String()} {
		if strings.Contains(text, m.a.Receipt()) || strings.Contains(text, "proof") {
			t.Errorf("%s names a secret", where)
		}
	}
}

func TestARejectionEndsOneStackAndTheNextBegins(t *testing.T) {
	m := newMoving(t)
	m.a.Decide(m.until(0, control.MoveStepApproveExport).Handover, control.ProposalRejected)
	m.wantResult(m.until(0, control.MoveStepOver), control.MoveResultStays, control.MoveReasonRejected, control.HandoverSource)
	m.wantRuns(movedStacks[0], 0)
	at := m.until(1, control.MoveStepApproveExport)
	m.a.Export(at.Handover, m.archive)
	m.b.Decide(m.until(1, control.MoveStepApproveImport).Handover, control.ProposalRejected)
	m.wantResult(m.until(1, control.MoveStepOver), control.MoveResultStays, control.MoveReasonRejected, control.HandoverTarget)
	m.wantRuns("blog", 1)
	// A rejected removal leaves the stack on the target, and an old copy.
	at = m.until(2, control.MoveStepApproveExport)
	m.a.Export(at.Handover, m.archive)
	m.b.Import(m.until(2, control.MoveStepApproveImport).Handover, control.HandoverOutcomeDone, m.a)
	m.a.Decide(m.until(2, control.MoveStepApproveRemoval).Handover, control.ProposalRejected)
	if at = m.until(2, control.MoveStepOver); at.Result != control.MoveResultMoved || !at.Kept {
		t.Fatalf("%+v", at)
	}
}

func TestAStackTheMoveCheckBlocksStaysWithoutAHandover(t *testing.T) {
	m := newMoving(t, control.StackMoveOutsideBind)
	m.moves(0)
	at := m.until(1, control.MoveStepOver)
	m.wantResult(at, control.MoveResultStays, control.MoveReasonBlocked, control.HandoverSource)
	if !slices.Equal(at.Blocks, []string{control.StackMoveOutsideBind}) || at.Handover != "" || len(m.a.Handovers("blog")) != 0 {
		t.Fatalf("%+v", at)
	}
	m.until(2, control.MoveStepApproveExport)
}

// one leads the first stack to its export and checks that the source has the one handover the station knows.
func (m *moving) one() {
	m.t.Helper()
	at := m.until(0, control.MoveStepApproveExport)
	if ids := m.a.Handovers(movedStacks[0]); len(ids) != 1 || ids[0] != at.Handover {
		m.t.Fatalf("the source has the handovers %v, the station knows %s", ids, at.Handover)
	}
}

// restart replaces the station by one that only has what was kept.
func (m *moving) restart() {
	m.s = &Station{Now: m.s.Now, Internal: m.s.Internal, Hosts: m.s.Hosts}
}

// TestACrashAtTheStartNeverLeadsToASecondHandover stops the station at each point between the first question and the
// answer of the source.
func TestACrashAtTheStartNeverLeadsToASecondHandover(t *testing.T) {
	t.Run("before the id was kept", func(t *testing.T) {
		m := newMoving(t)
		// What the crash leaves: a handover on the target nobody knows.
		h, err := m.s.handover(m.args, func(string) {})
		if err == nil {
			_, err = h.open(movedStacks[0])
		}
		if err != nil {
			t.Fatal(err)
		}
		m.restart()
		m.one()
	})
	t.Run("before the source was asked", func(t *testing.T) {
		m := newMoving(t)
		m.a.Ignore.Store(new(control.StationHandoverExportCommand))
		m.pass()
		m.a.Ignore.Store(nil)
		m.restart()
		m.one()
	})
	t.Run("before the answer of the source was kept", func(t *testing.T) {
		m := newMoving(t)
		m.a.Change(func(q string, answer []byte) []byte {
			if q == control.StationHandoverExportCommand {
				return pairclienttest.BrokenAnswer
			}
			return answer
		})
		if st := m.pass(); len(m.a.Handovers(movedStacks[0])) != 1 || st.Stacks[0].Handover == "" || st.Stacks[0].Code != control.CodeCoupledUnclear {
			t.Fatalf("%+v", st.Stacks[0])
		}
		m.a.Change(nil)
		m.restart()
		m.one()
	})
}

func TestTwoProcessesAtOnceBeginOneHandover(t *testing.T) {
	m := newMoving(t)
	kept, err := m.s.move(m.id)
	if err != nil {
		t.Fatal(err)
	}
	m.pass()
	// The second one read the move before the first one kept the id.
	if _, err := m.s.advance(kept); err != nil {
		t.Fatal(err)
	}
	m.one()
	if ids := m.b.Handovers(movedStacks[0]); len(ids) != 2 {
		t.Fatalf("the target has %v", ids)
	}
}

func TestAHostThatIsAwayIsNoFailure(t *testing.T) {
	m := newMoving(t)
	m.a.Down.Store(true)
	if st := m.pass().Stacks[0]; st.Result != "" || st.Handover != "" || st.Code != control.CodeCoupledUnreachable {
		t.Fatalf("before the start: %+v", st)
	}
	m.a.Down.Store(false)
	at := m.until(0, control.MoveStepApproveExport)
	m.a.Export(at.Handover, m.archive)
	m.b.Down.Store(true)
	m.late = 5 * time.Hour
	if st := m.pass().Stacks[0]; st.Result != "" || st.Step != control.MoveStepApproveExport || st.Code != control.CodeCoupledUnreachable || st.Message == "" {
		t.Fatalf("in between: %+v", st)
	}
	m.b.Down.Store(false)
	m.until(0, control.MoveStepApproveImport)
	m.a.Down.Store(true)
	m.pass()
	// Longer than a handover lasts, nobody can know any more what became of the stack.
	m.late += 73 * time.Hour
	m.wantResult(m.pass().Stacks[0], control.MoveResultDecide, control.MoveReasonNoAnswer, "")
}

func TestACancelTakesTheCurrentStackBackAndBeginsNoOther(t *testing.T) {
	m := newMoving(t)
	m.moves(0)
	at := m.until(1, control.MoveStepApproveExport)
	m.a.Export(at.Handover, m.archive)
	m.until(1, control.MoveStepApproveImport)
	if st := m.stop(); st.State != control.MoveCancelling || st.Stacks[2].Result != control.MoveResultNotBegun {
		t.Fatalf("%+v", st)
	}
	m.wantResult(m.until(1, control.MoveStepOver), control.MoveResultStays, control.MoveReasonCancelled, "")
	m.wantRuns("blog", 1)
	m.wantRuns("wiki", 0)
	if st := m.pass(); st.State != control.MoveOver || st.Stacks[0].Result != control.MoveResultMoved || len(m.a.Handovers("wiki")) != 0 {
		t.Fatalf("%+v", st)
	}
}

func TestACancelDuringTheImportLeadsThatStackToItsEnd(t *testing.T) {
	m := newMoving(t)
	at := m.until(0, control.MoveStepApproveExport)
	m.a.Export(at.Handover, m.archive)
	m.until(0, control.MoveStepApproveImport)
	m.b.Begin(at.Handover)
	m.stop()
	m.until(0, control.MoveStepImport)
	m.b.Done(at.Handover, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone, Receipt: m.a.Receipt()})
	m.until(0, control.MoveStepApproveRemoval)
	m.a.Begin(at.Handover)
	m.a.Done(at.Handover, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone})
	m.wantResult(m.until(0, control.MoveStepOver), control.MoveResultMoved, "", "")
}

func TestAStackNobodyKnowsThePlaceOfNeedsAnAdministrator(t *testing.T) {
	t.Run("the source holds it back", func(t *testing.T) {
		m := newMoving(t)
		at := m.until(0, control.MoveStepApproveExport)
		m.a.Export(at.Handover, m.archive)
		m.until(0, control.MoveStepApproveImport)
		m.a.EndWithoutProof(at.Handover)
		m.b.Begin(at.Handover)
		m.b.Done(at.Handover, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeFailed})
		m.b.Change(func(_ string, answer []byte) []byte { // a target that gives no proof
			var r struct {
				V      int            `json:"v"`
				OK     bool           `json:"ok"`
				Result map[string]any `json:"result"`
			}
			if json.Unmarshal(answer, &r) != nil || r.Result["end_proof"] == nil {
				return answer
			}
			delete(r.Result, "end_proof")
			raw, _ := json.Marshal(r)
			return append(raw, '\n')
		})
		m.wantResult(m.until(0, control.MoveStepOver), control.MoveResultDecide, control.MoveReasonHeldBack, control.HandoverSource)
		if up, _ := m.a.StackOf(movedStacks[0]); up {
			t.Fatal("the stack runs")
		}
		m.until(1, control.MoveStepApproveExport)
	})
	t.Run("the target forgot it", func(t *testing.T) {
		m := newMoving(t)
		at := m.until(0, control.MoveStepApproveExport)
		m.a.Export(at.Handover, m.archive)
		m.until(0, control.MoveStepApproveImport)
		if err := m.b.Manager.EndStations(func(string) bool { return true }); err != nil {
			t.Fatal(err)
		}
		m.wantResult(m.until(0, control.MoveStepOver), control.MoveResultDecide, control.MoveReasonForgotten, control.HandoverTarget)
	})
	t.Run("another handover holds it", func(t *testing.T) {
		m := newMoving(t)
		m.ok(m.start())
		m.wantResult(m.until(0, control.MoveStepOver), control.MoveResultDecide, control.MoveReasonOtherHandover, control.HandoverSource)
	})
}

func TestATargetWithoutRoomSendsTheStackBack(t *testing.T) {
	m := newMoving(t)
	m.archive = make([]byte, control.HandoverPieceBytes+1)
	at := m.until(0, control.MoveStepApproveExport)
	m.b.Change(func(q string, answer []byte) []byte {
		if q == control.StationHandoverWriteCommand {
			return []byte(`{"v":1,"ok":false,"error":{"code":"` + control.CodeHandoverSpace + `","message":"/srv/example is full"}}` + "\n")
		}
		return answer
	})
	m.a.Export(at.Handover, m.archive)
	at = m.until(0, control.MoveStepOver)
	m.wantResult(at, control.MoveResultStays, control.MoveReasonRefused, control.HandoverTarget)
	if at.ReasonCode != control.CodeHandoverSpace || strings.Contains(m.seen.String(), "/srv") {
		t.Fatalf("%+v", at)
	}
	m.wantRuns(movedStacks[0], 1)
}

func TestAMoveIsCheckedBeforeItIsKept(t *testing.T) {
	m := newMoving(t)
	refused := func(change func(a *control.ControlMovePreviewArgs), code, text string) {
		t.Helper()
		a := m.selection()
		change(&a)
		_, err := m.s.StartMove(a, func(string) {})
		wantCode(t, err, code, text)
	}
	refused(func(*control.ControlMovePreviewArgs) {}, control.CodeInvalid, m.id)
	refused(func(a *control.ControlMovePreviewArgs) { a.Stacks = nil }, control.CodeInvalid, "1 to 30")
	refused(func(a *control.ControlMovePreviewArgs) { a.Target = a.Source }, control.CodeInvalid, "the same one")
	m.b.Down.Store(true)
	refused(func(*control.ControlMovePreviewArgs) {}, control.CodeCoupledUnreachable, m.args.Target)
	m.b.Down.Store(false)
	m.b.Older.Store(true)
	refused(func(*control.ControlMovePreviewArgs) {}, control.CodeCoupledUnsupported, control.StationMovePreviewSince)
	_, err := m.s.ShowMove(control.ControlMoveArgs{ID: "mv-0123456789abcdef"})
	wantCode(t, err, control.CodeNotFound, "")
	m.areaOn = false
	_, err = m.s.CancelMove(control.ControlMoveArgs{ID: m.id}, func(string) {})
	wantCode(t, err, control.CodeControlAreaOff, "")
	if list, err := m.s.Moves(); err != nil || len(list.Moves) != 1 || list.Moves[0].State != control.MoveRunning {
		t.Fatalf("%+v, %v", list, err)
	}
}
