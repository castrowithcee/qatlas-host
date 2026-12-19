package station

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// logText is a log several goroutines write.
type logText struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logText) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logText) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// move is a station coupled to two hosts, a with a stack for b.
type move struct {
	t       *testing.T
	s       *Station
	a, b    *pairclienttest.HandoverHost
	args    control.ControlHandoverArgs
	archive []byte
	log     *logText
	areaOn  bool
	// seen is every answer of the station.
	seen strings.Builder
}

func newMove(t *testing.T, engine string) *move {
	t.Helper()
	files := pairings.Folder(t.TempDir())
	key, err := pairings.LoadOrCreateKey(files)
	if err != nil {
		t.Fatal(err)
	}
	m := &move{t: t, a: pairclienttest.StartHandoverHost(t, key.PublicKey(), engine), b: pairclienttest.StartHandoverHost(t, key.PublicKey(), engine),
		archive: make([]byte, 1000), log: &logText{}, areaOn: true}
	_, _ = rand.Read(m.archive)
	for _, h := range []*pairclienttest.HandoverHost{m.a, m.b} {
		if err := pairings.Open(files).Add(h.Pairing("office")); err != nil {
			t.Fatal(err)
		}
	}
	m.s = &Station{Now: time.Now, Internal: func(_ string, err error) error { return err }, Hosts: &hostwatch.Watch{Files: files,
		AreaOn: func() bool { return m.areaOn }, Log: slog.New(slog.NewTextHandler(m.log, nil)), KeyMu: &sync.Mutex{}}}
	ctx, cancel := context.WithCancel(context.Background())
	wait := m.s.Hosts.Attach(ctx)
	t.Cleanup(func() { cancel(); wait() })
	m.args = control.ControlHandoverArgs{Source: stationquery.Name(m.a.Pairing("")), SourceEngine: engine, Target: stationquery.Name(m.b.Pairing("")), TargetEngine: engine}
	return m
}

func (m *move) saw(st control.ControlHandover, err error) (control.ControlHandover, error) {
	raw, _ := json.Marshal(st)
	m.seen.Write(raw)
	return st, err
}

func (m *move) start() (control.ControlHandover, error) {
	st, err := m.saw(m.s.StartHandover(control.ControlHandoverStartArgs{Stack: pairclienttest.HandoverStack, Source: m.args.Source, SourceEngine: m.args.SourceEngine,
		Target: m.args.Target, TargetEngine: m.args.TargetEngine}, func(string) {}))
	m.args.ID = st.ID
	return st, err
}

func (m *move) ok(st control.ControlHandover, err error) control.ControlHandover {
	m.t.Helper()
	if _, err := m.saw(st, err); err != nil {
		m.t.Fatal(err)
	}
	return st
}

func (m *move) step() control.ControlHandover {
	m.t.Helper()
	return m.ok(m.s.ContinueHandover(m.args, func(string) {}))
}

func (m *move) show() control.ControlHandover {
	m.t.Helper()
	return m.ok(m.s.ShowHandover(m.args, func(string) {}))
}

func (m *move) cancel() control.ControlHandover {
	m.t.Helper()
	return m.ok(m.s.CancelHandover(m.args, func(string) {}))
}

// want checks what st needs next, with the states of both sides.
func (m *move) want(st control.ControlHandover, next, on, source, target string) {
	m.t.Helper()
	if st.Next != next || st.On != on || st.Source.State != source || st.Target.State != target {
		m.t.Fatalf("got %s %q with %s and %s (%s %s %s), want %s %q with %s and %s", st.Next, st.On, st.Source.State, st.Target.State, st.Code, st.Message, st.Reason, next, on, source, target)
	}
}

func (m *move) wantStack(up bool, starts int) {
	m.t.Helper()
	m.a.Manager.Sweep(context.Background())
	if isUp, n := m.a.Stack(); isUp != up || n != starts {
		m.t.Fatalf("the stack of the source runs: %v after %d starts, want %v after %d", isUp, n, up, starts)
	}
}

// exported brings the handover to the archive on the source.
func (m *move) exported() {
	m.t.Helper()
	m.want(m.ok(m.start()), control.HandoverNextApprove, control.HandoverSource, control.HandoverExportProposed, control.HandoverOpen)
	m.a.Export(m.args.ID, m.archive)
}

// transferred runs the transfer to its end.
func (m *move) transferred() control.ControlHandover {
	m.t.Helper()
	if st := m.step(); !st.Transferring || st.Next != control.HandoverNextWait {
		m.t.Fatalf("no transfer: %+v", st)
	}
	var st control.ControlHandover
	testwait.Until(m.t, time.Minute, "the end of the transfer", func() bool { st = m.show(); return !st.Transferring })
	return st
}

// proposed brings the handover to the proposal of the import.
func (m *move) proposed() {
	m.t.Helper()
	m.exported()
	m.want(m.transferred(), control.HandoverNextProposeImport, control.HandoverTarget, control.HandoverDelivered, control.HandoverComplete)
	m.want(m.step(), control.HandoverNextApprove, control.HandoverTarget, control.HandoverDelivered, control.HandoverImportProposed)
}

func count(list []string, what string) int {
	n := 0
	for _, s := range list {
		if s == what {
			n++
		}
	}
	return n
}

func wantCode(t *testing.T, err error, code, text string) {
	t.Helper()
	var ce *control.Error
	if !errors.As(err, &ce) || ce.Code != code || !strings.Contains(ce.Message, text) {
		t.Fatalf("error %v, want %s with %q", err, code, text)
	}
}

func TestAStackMovesWithOneApprovalForEachStep(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.exported()
	st := m.show()
	m.want(st, control.HandoverNextTransfer, "", control.HandoverReady, control.HandoverOpen)
	if st.Fingerprint == "" || st.SHA256 == "" || st.Size != int64(len(m.archive)) || st.Expires == nil {
		t.Errorf("stand %+v", st)
	}
	m.transferred()
	m.want(m.step(), control.HandoverNextApprove, control.HandoverTarget, control.HandoverDelivered, control.HandoverImportProposed)
	// Another call has nothing to do and does nothing.
	m.want(m.step(), control.HandoverNextApprove, control.HandoverTarget, control.HandoverDelivered, control.HandoverImportProposed)
	m.wantStack(false, 0)
	m.b.Import(m.args.ID, control.HandoverOutcomeDone, m.a)
	m.want(m.show(), control.HandoverNextProposeRemove, control.HandoverSource, control.HandoverDelivered, control.HandoverImported)
	m.want(m.step(), control.HandoverNextApprove, control.HandoverSource, control.HandoverRemoveProposed, control.HandoverImported)
	m.a.Begin(m.args.ID)
	m.want(m.step(), control.HandoverNextWait, control.HandoverSource, control.HandoverRemoving, control.HandoverImported)
	m.a.Done(m.args.ID, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone})
	if st = m.step(); !st.Moved() || st.Next != control.HandoverNextDone {
		t.Fatalf("end %+v", st)
	}
	m.wantStack(false, 0)
	for where, text := range map[string]string{"an answer": m.seen.String(), "the log": m.log.String()} {
		if strings.Contains(text, m.a.Receipt()) || !strings.Contains(text, m.args.ID) {
			t.Errorf("%s names the receipt or not the id", where)
		}
	}
	if n := count(m.b.Asked(), control.StationHandoverImportCommand); n != 1 {
		t.Errorf("the import was proposed %d times", n)
	}
}

func TestAStackOfARootlessEngineMovesAndStaysStoppedOnTheSource(t *testing.T) {
	m := newMove(t, "rootless:alice")
	m.proposed()
	m.b.Import(m.args.ID, control.HandoverOutcomeDone, m.a)
	st := m.step()
	m.want(st, control.HandoverNextDone, "", control.HandoverKept, control.HandoverImported)
	if !st.Moved() || st.Code != "" || !strings.Contains(st.Reason, "rootless") {
		t.Errorf("stand %+v", st)
	}
	m.wantStack(false, 0)
}

func TestAnAnswerLostAtAnyStepChangesNothingForTheNextCall(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	lose := func(h *pairclienttest.HandoverHost, question string) {
		var once sync.Once
		h.Change(func(q string, answer []byte) []byte {
			if q == question {
				once.Do(func() { answer = pairclienttest.BrokenAnswer })
			}
			return answer
		})
	}
	lose(m.b, control.StationHandoverOpenCommand)
	_, err := m.start()
	wantCode(t, err, control.CodeCoupledUnclear, "may have arrived")
	lose(m.a, control.StationHandoverExportCommand)
	m.exported()
	lose(m.a, control.StationHandoverReadCommand)
	lose(m.b, control.StationHandoverWriteCommand)
	m.want(m.transferred(), control.HandoverNextProposeImport, control.HandoverTarget, control.HandoverDelivered, control.HandoverComplete)
	lose(m.b, control.StationHandoverImportCommand)
	if st := m.step(); st.Next != control.HandoverNextApprove || st.Code != "" {
		t.Fatalf("import: %+v", st)
	}
	m.b.Import(m.args.ID, control.HandoverOutcomeDone, m.a)
	lose(m.a, control.StationHandoverRemoveCommand)
	if st := m.step(); st.Source.State != control.HandoverRemoveProposed || st.Code != "" {
		t.Fatalf("remove: %+v", st)
	}
	lose(m.b, control.StationHandoverStatusCommand)
	m.want(m.show(), control.HandoverNextApprove, control.HandoverSource, control.HandoverRemoveProposed, "")
}

func TestAFailedHandoverEndsOnTheTargetFirstAndTheSourceStartsTheStack(t *testing.T) {
	for name, tc := range map[string]struct {
		until  func(m *move)
		fail   func(m *move)
		states [2]string
		starts int
	}{
		"rejected on the source": {func(m *move) { m.ok(m.start()) }, func(m *move) { m.a.Decide(m.args.ID, control.ProposalRejected) },
			[2]string{control.HandoverRejected, control.HandoverEnded}, 0},
		"rejected on the target": {(*move).proposed, func(m *move) { m.b.Decide(m.args.ID, control.ProposalRejected) },
			[2]string{control.HandoverReturning, control.HandoverRejected}, 1},
		"failed import": {(*move).proposed, func(m *move) { m.b.Import(m.args.ID, control.HandoverOutcomeFailed, m.a) },
			[2]string{control.HandoverReturning, control.HandoverFailed}, 1},
		"failed export": {func(m *move) { m.ok(m.start()) }, func(m *move) {
			m.a.Begin(m.args.ID)
			m.a.Done(m.args.ID, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeFailed, Restarted: true})
		}, [2]string{control.HandoverFailed, control.HandoverEnded}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMove(t, control.EngineSystem)
			tc.until(m)
			tc.fail(m)
			st := m.step()
			if st.Source.State != tc.states[0] || st.Target.State != tc.states[1] || st.Code != "" || st.Reason == "" {
				t.Fatalf("stand %+v", st)
			}
			m.wantStack(true, tc.starts)
			if st = m.step(); st.Next != control.HandoverNextDone || st.Moved() {
				t.Fatalf("end %+v", st)
			}
		})
	}
}

func TestTheSourceIsLeftAloneWhileTheTargetMayHaveTheStack(t *testing.T) {
	ended := func(m *move) int { return count(m.a.Asked(), control.StationHandoverEndCommand) }
	t.Run("no answer", func(t *testing.T) {
		m := newMove(t, control.EngineSystem)
		m.proposed()
		m.b.Down.Store(true)
		st := m.cancel()
		if st.Next != control.HandoverNextRetry || st.Code == "" || ended(m) != 0 {
			t.Fatalf("%+v, %d ends", st, ended(m))
		}
		m.want(m.step(), control.HandoverNextRetry, "", control.HandoverDelivered, "")
		m.wantStack(false, 0)
		m.b.Down.Store(false)
		m.want(m.cancel(), control.HandoverNextWait, control.HandoverSource, control.HandoverReturning, control.HandoverEnded)
		m.wantStack(true, 1)
	})
	t.Run("a question that did not arrive", func(t *testing.T) {
		m := newMove(t, control.EngineSystem)
		m.proposed()
		m.b.Ignore.Store(new(control.StationHandoverEndCommand))
		st := m.cancel()
		m.want(st, control.HandoverNextApprove, control.HandoverTarget, control.HandoverDelivered, control.HandoverImportProposed)
		if st.Code != control.CodeCoupledUnclear || ended(m) != 0 {
			t.Fatalf("%+v", st)
		}
	})
	t.Run("importing and imported", func(t *testing.T) {
		m := newMove(t, control.EngineSystem)
		m.proposed()
		m.b.Begin(m.args.ID)
		st := m.cancel()
		m.want(st, control.HandoverNextWait, control.HandoverTarget, control.HandoverDelivered, control.HandoverImporting)
		if st.Code != control.CodeCoupledRefused || ended(m) != 0 {
			t.Fatalf("%+v", st)
		}
		m.b.Done(m.args.ID, control.HandoverDoneArgs{Outcome: control.HandoverOutcomeDone, Receipt: m.a.Receipt()})
		m.want(m.cancel(), control.HandoverNextProposeRemove, control.HandoverSource, control.HandoverDelivered, control.HandoverImported)
		if ended(m) != 0 {
			t.Fatal("the source was told to end")
		}
		m.wantStack(false, 0)
	})
	t.Run("an answer to the end that was lost", func(t *testing.T) {
		m := newMove(t, control.EngineSystem)
		m.proposed()
		m.b.Change(func(q string, answer []byte) []byte {
			if q == control.StationHandoverEndCommand {
				return pairclienttest.BrokenAnswer
			}
			return answer
		})
		// The target ended all the same, which the next look shows.
		m.want(m.cancel(), control.HandoverNextWait, control.HandoverSource, control.HandoverReturning, control.HandoverEnded)
	})
}

func TestASourceThatNeverGaveTheArchiveOutEndsWithoutTheTarget(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.exported()
	m.b.Down.Store(true)
	if st := m.cancel(); st.Source.State != control.HandoverReturning {
		t.Fatalf("%+v", st)
	}
	m.wantStack(true, 1)
	// The target comes back with a handover that can no longer get its archive.
	m.b.Down.Store(false)
	m.want(m.step(), control.HandoverNextDone, "", control.HandoverEnded, control.HandoverEnded)
}

func TestACancelDuringTheExportEndsItWhenTheExportEnds(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.ok(m.start())
	m.a.Begin(m.args.ID)
	m.want(m.cancel(), control.HandoverNextWait, control.HandoverSource, control.HandoverExporting, control.HandoverEnded)
}

func TestASecondCallStartsNoSecondTransferAndACancelEndsIt(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.exported()
	m.b.Change(func(q string, answer []byte) []byte {
		if q == control.StationHandoverWriteCommand {
			return nil // silent until the test ends
		}
		return answer
	})
	for range 3 {
		if st := m.step(); !st.Transferring {
			t.Fatalf("%+v", st)
		}
	}
	testwait.Until(t, time.Minute, "the first piece", func() bool { return count(m.b.Asked(), control.StationHandoverWriteCommand) > 0 })
	if n := count(m.a.Asked(), control.StationHandoverReadCommand); n != 1 {
		t.Errorf("%d pieces were read", n)
	}
	st := m.cancel()
	if st.Transferring || !control.HandoverOver(st.Target.State) || st.Source.State != control.HandoverReturning {
		t.Fatalf("%+v", st)
	}
	m.wantStack(true, 1)
}

func TestAFailedTransferSaysWhyAndCanBeRepeated(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.archive = make([]byte, control.HandoverPieceBytes+1)
	m.exported()
	m.b.Change(func(q string, answer []byte) []byte {
		if q == control.StationHandoverWriteCommand {
			return []byte(`{"v":1,"ok":false,"error":{"code":"` + control.CodeHandoverSpace + `","message":"/srv/example is full"}}` + "\n")
		}
		return answer
	})
	st := m.transferred()
	if st.Next != control.HandoverNextTransfer || st.Code != control.CodeCoupledRefused || strings.Contains(st.Message, "/srv") || !strings.Contains(st.Message, m.args.Target) {
		t.Fatalf("%+v", st)
	}
	m.wantStack(false, 0)
	m.b.Change(nil)
	m.want(m.transferred(), control.HandoverNextProposeImport, control.HandoverTarget, control.HandoverDelivered, control.HandoverComplete)
}

func TestAHandoverThatCannotBeginLeavesNothingOpen(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.a.Older.Store(true)
	_, err := m.start()
	wantCode(t, err, control.CodeCoupledUnsupported, m.args.Source)
	if !slices.Equal(m.b.Asked(), []string{control.StationHandoverOpenCommand, control.StationHandoverEndCommand}) {
		t.Errorf("the target was asked %v", m.b.Asked())
	}
	m.a.Older.Store(false)
	m.ok(m.start())
	// The source takes one handover of a stack at a time, so the second one ends on the target.
	first := m.args.ID
	_, err = m.start()
	wantCode(t, err, control.CodeCoupledRefused, "another handover")
	m.args.ID = first
	m.want(m.show(), control.HandoverNextApprove, control.HandoverSource, control.HandoverExportProposed, control.HandoverOpen)
}

func TestWhatNamesNoHandoverIsRefusedBeforeAnyHostIsAsked(t *testing.T) {
	m := newMove(t, control.EngineSystem)
	m.args.ID = "m-" + strings.Repeat("0a", 16)
	try := func(change func(a *control.ControlHandoverArgs)) error {
		a := m.args
		change(&a)
		_, err := m.s.ContinueHandover(a, func(string) {})
		return err
	}
	wantCode(t, try(func(a *control.ControlHandoverArgs) { a.Target = a.Source }), control.CodeInvalid, "the same one")
	wantCode(t, try(func(a *control.ControlHandoverArgs) { a.TargetEngine = "rootless:alice" }), control.CodeInvalid, "rootless engine only")
	wantCode(t, try(func(a *control.ControlHandoverArgs) { a.TargetEngine = "alice" }), control.CodeInvalid, "engine is not valid")
	wantCode(t, try(func(a *control.ControlHandoverArgs) { a.ID = "p-1" }), control.CodeInvalid, "id of a handover")
	wantCode(t, try(func(a *control.ControlHandoverArgs) { a.Target = "192.0.2.1" }), control.CodeNotCoupled, "")
	m.areaOn = false
	wantCode(t, try(func(*control.ControlHandoverArgs) {}), control.CodeControlAreaOff, "")
	m.areaOn = true
	if len(m.a.Asked())+len(m.b.Asked()) != 0 {
		t.Error("a host was asked")
	}
	wantCode(t, try(func(*control.ControlHandoverArgs) {}), control.CodeNotFound, "neither host")
	m.ok(m.start())
	wantCode(t, try(func(a *control.ControlHandoverArgs) { a.Source, a.Target = a.Target, a.Source }), control.CodeInvalid, "gives the stack away")
}

// statesOf are the states next can get for side.
func statesOf(side string) []string {
	return slices.DeleteFunc(append(control.HandoverStates(), "", control.HandoverUnknownToHost), func(s string) bool {
		return s != "" && s != control.HandoverUnknownToHost && !control.ValidHandoverSide(side, s)
	})
}

// TestNoPairOfStatesLetsTheSourceStartWhileTheTargetMayImport walks every pair of states two hosts can answer.
func TestNoPairOfStatesLetsTheSourceStartWhileTheTargetMayImport(t *testing.T) {
	for _, a := range statesOf(control.HandoverSource) {
		for _, b := range statesOf(control.HandoverTarget) {
			checkPair(t, a, b)
		}
	}
}

func checkPair(t *testing.T, a, b string) {
	t.Helper()
	what, on := next(a, b)
	over := control.HandoverOver(b)
	if what == "" || what == control.HandoverNextEnd && on == control.HandoverSource && !over {
		t.Errorf("%q and %q: %s %s", a, b, what, on)
	}
	never := neverDelivered(a) && (b == "" || b == control.HandoverUnknownToHost)
	if sourceMayEnd(a, b) && !over && !never {
		t.Errorf("%q may end with %q", a, b)
	}
	if what == control.HandoverNextProposeImport && a != control.HandoverDelivered {
		t.Errorf("an import is proposed with the source %q", a)
	}
}
