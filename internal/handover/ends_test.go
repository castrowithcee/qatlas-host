package handover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The ends of a handover other than its success, and what they leave on both hosts.

// delivered is a trip whose target has the whole archive.
func delivered(t *testing.T) *trip {
	t.Helper()
	x := newTrip(t)
	x.propose()
	x.export(true)
	x.transfer()
	return x
}

func (x *trip) wantBack(state string, starts int) {
	x.t.Helper()
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, state)
	if x.a.stacks.starts != starts || x.a.stacks.up != (starts > 0) {
		x.t.Fatalf("starts %d, up %v; want %d", x.a.stacks.starts, x.a.stacks.up, starts)
	}
	if x.a.has(x.id, ArchiveFile) {
		x.t.Error("the archive is left on the source")
	}
}

func TestTheSourceStartsTheStackWhenTheHandoverEnds(t *testing.T) {
	x := delivered(t)
	h, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	if h.State != control.HandoverEnded || h.EndProof == "" || x.b.has(x.id, identityFile) || x.b.has(x.id, ArchiveFile) {
		t.Fatalf("the target: %+v", h)
	}
	_, err = x.b.Import(context.Background(), office, x.id)
	wantCode(t, err, control.CodeHandoverState)
	h, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: h.EndProof})
	x.ok(err)
	if h.State != control.HandoverReturning {
		t.Fatalf("the source: %+v", h)
	}
	// The service restarts before the stack did.
	x.a.restart(x.a.StateDir)
	x.wantBack(control.HandoverEnded, 1)
	x.wantBack(control.HandoverEnded, 1)
	if h, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id}); err != nil || h.State != control.HandoverEnded {
		t.Fatalf("a second end: %+v, %v", h, err)
	}
	_, err = x.a.Remove(context.Background(), office, control.StationHandoverRemoveArgs{ID: x.id, Receipt: x.receipt})
	wantCode(t, err, control.CodeHandoverState)
}

func TestAStackThatDidNotRunIsNotStarted(t *testing.T) {
	x := newTrip(t)
	x.a.stacks.up = false
	x.propose()
	work, err := x.a.Begin(context.Background(), x.a.approve(x.id))
	x.ok(err)
	x.ok(os.WriteFile(work.File, x.data, 0o600))
	_, err = x.a.Done(context.Background(), control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeDone, Size: int64(len(x.data)), SHA256: sumOf(x.data), ReceiptSHA256: ReceiptSum(x.receipt)})
	x.ok(err)
	if x.a.stacks.mark.IsZero() {
		t.Error("the stack has no stopped mark while its archive is on the way")
	}
	_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.wantBack(control.HandoverEnded, 0)
}

func TestTheEndOfAProposalEndsTheHandover(t *testing.T) {
	for state, want := range map[string]string{
		control.ProposalRejected: control.HandoverRejected, control.ProposalWithdrawn: control.HandoverEnded,
		control.ProposalExpired: control.HandoverExpired, control.ProposalFailed: control.HandoverFailed, "": control.HandoverFailed,
	} {
		x := newTrip(t)
		x.propose()
		x.a.props.states[x.a.record(x.id).Proposal] = state
		if h, err := x.a.Status(office, x.id); err != nil || h.State != want {
			t.Errorf("export %q: %+v, %v", state, h, err)
		}
		x.wantUp(0)

		x = delivered(t)
		_, err := x.b.Import(context.Background(), office, x.id)
		x.ok(err)
		x.b.props.states[x.b.record(x.id).Proposal] = state
		x.b.Sweep(context.Background())
		x.b.wantState(x.id, want)
		if x.b.has(x.id, identityFile) || x.b.has(x.id, ArchiveFile) {
			t.Errorf("import %q: the key or the archive is left", state)
		}

		x = delivered(t)
		x.begin()
		x.importDone(control.HandoverOutcomeDone)
		x.ok(x.remove())
		x.a.props.states[x.a.record(x.id).Proposal] = state
		x.wantBack(control.HandoverKept, 0)
	}
}

// wantUp checks that the stack runs on the source after starts starts by the handover.
func (x *trip) wantUp(starts int) {
	x.t.Helper()
	if !x.a.stacks.up || x.a.stacks.starts != starts {
		x.t.Errorf("up %v after %d starts", x.a.stacks.up, x.a.stacks.starts)
	}
}

func TestTheEndOfAHandoverClosesItsProposal(t *testing.T) {
	x := newTrip(t)
	x.propose()
	_, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	r := x.a.wantState(x.id, control.HandoverEnded)
	if x.a.props.states[r.Proposal] != control.ProposalWithdrawn {
		t.Errorf("the proposal is %s", x.a.props.states[r.Proposal])
	}
	// An approval that was accepted just before begins nothing any more.
	_, err = x.a.Begin(context.Background(), x.a.approve(x.id))
	wantCode(t, err, control.CodeHandoverState)
}

func TestWorkBeginsOnlyWithItsApprovedProposal(t *testing.T) {
	x := newTrip(t)
	x.propose()
	p := x.a.record(x.id).Proposal
	for name, a := range map[string]control.HandoverArgs{
		"open": {ID: x.id, Stack: "shop", Proposal: p}, "other": {ID: x.id, Stack: "shop", Proposal: "p-0"}, "none": {ID: x.id, Stack: "shop"},
	} {
		_, err := x.a.Begin(context.Background(), a)
		wantCode(t, err, control.CodeHandoverState)
		_ = name
	}
	a := x.a.approve(x.id)
	a.Stack = "blog"
	_, err := x.a.Begin(context.Background(), a)
	wantCode(t, err, control.CodeNotFound)
	_, err = x.b.Key(control.HandoverArgs{ID: x.id, Stack: "shop"})
	wantCode(t, err, control.CodeHandoverState)
}

func TestAFailedExportGivesTheStackBack(t *testing.T) {
	for name, tc := range map[string]struct {
		restarted bool
		starts    int
	}{"left stopped": {false, 1}, "started by the export": {true, 0}} {
		x := newTrip(t)
		x.propose()
		_, err := x.a.Begin(context.Background(), x.a.approve(x.id))
		x.ok(err)
		if !tc.restarted {
			x.ok(x.a.stacks.Stop(context.Background(), "shop"))
		}
		a := control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeFailed, Restarted: tc.restarted, Message: "disk full"}
		for range 2 {
			_, err = x.a.Done(context.Background(), a)
			x.ok(err)
		}
		x.a.Sweep(context.Background())
		if r := x.a.wantState(x.id, control.HandoverFailed); r.Note != "disk full" {
			t.Errorf("%s: note %q", name, r.Note)
		}
		x.wantUp(tc.starts)
	}
}

func TestARefusedWorkWaitsForAnotherApproval(t *testing.T) {
	x := newTrip(t)
	x.propose()
	_, err := x.a.Begin(context.Background(), x.a.approve(x.id))
	x.ok(err)
	_, err = x.a.Done(context.Background(), control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeRetry})
	x.ok(err)
	x.a.wantState(x.id, control.HandoverExportProposed)
	x.export(true)
	x.transfer()
	x.begin()
	x.importDone(control.HandoverOutcomeRetry)
	x.b.wantState(x.id, control.HandoverImportProposed)
	if !x.b.has(x.id, identityFile) || !x.b.has(x.id, ArchiveFile) {
		t.Error("the key or the archive is gone")
	}
}

func TestAnExportThatDoesNotFitItsReportIsRefused(t *testing.T) {
	x := newTrip(t)
	x.propose()
	good := x.export(false)
	for name, change := range map[string]func(*control.HandoverDoneArgs){
		"size":     func(a *control.HandoverDoneArgs) { a.Size-- },
		"checksum": func(a *control.HandoverDoneArgs) { a.SHA256 = "x" },
		"receipt":  func(a *control.HandoverDoneArgs) { a.ReceiptSHA256 = "" },
		"outcome":  func(a *control.HandoverDoneArgs) { a.Outcome = "maybe" },
	} {
		a := good
		change(&a)
		if _, err := x.a.Done(context.Background(), a); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	x.ok(x.a.stacks.Start(context.Background(), "shop"))
	_, err := x.a.Done(context.Background(), good)
	wantCode(t, err, control.CodeHandoverStarted)
	x.a.wantState(x.id, control.HandoverExporting)
}

func TestAnEndDuringTheExportTakesEffectAfterIt(t *testing.T) {
	x := newTrip(t)
	x.propose()
	done := x.export(false)
	if h, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id}); err != nil || h.State != control.HandoverExporting {
		t.Fatalf("%+v, %v", h, err)
	}
	info, err := x.a.Done(context.Background(), done)
	x.ok(err)
	if info.State != control.HandoverReturning {
		t.Fatalf("state %s", info.State)
	}
	x.wantBack(control.HandoverEnded, 1)
}

func TestTheTargetDoesNotEndWhileItImports(t *testing.T) {
	x := delivered(t)
	x.begin()
	_, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	wantCode(t, err, control.CodeHandoverImporting)
	x.pass(lifetime + time.Hour)
	release, err := Hold(x.b.store.dir(x.id))
	x.ok(err)
	x.b.Sweep(context.Background())
	x.b.wantState(x.id, control.HandoverImporting)
	x.importDone(control.HandoverOutcomeDone)
	release()
	_, err = x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	wantCode(t, err, control.CodeHandoverImported)
	// The source waited longer than the handover lives, and the receipt still counts.
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverNeedsAdmin)
	x.ok(x.remove())
	x.a.wantState(x.id, control.HandoverRemoveProposed)
}

func TestAFailedImportLetsBothSidesEnd(t *testing.T) {
	x := delivered(t)
	x.begin()
	x.importDone(control.HandoverOutcomeFailed)
	h, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	if err != nil || h.State != control.HandoverFailed || h.Receipt != "" || h.EndProof == "" {
		t.Fatalf("%+v, %v", h, err)
	}
	_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: h.EndProof})
	x.ok(err)
	x.wantBack(control.HandoverEnded, 1)
}

func TestTheTimeOfAHandoverRunsOut(t *testing.T) {
	// Nobody read all of the archive, so the stack starts again.
	x := newTrip(t)
	x.propose()
	x.export(true)
	x.piece(0)
	x.pass(lifetime)
	x.b.Sweep(context.Background())
	x.b.wantState(x.id, control.HandoverExpired)
	if x.b.has(x.id, identityFile) {
		t.Error("the key outlived the handover")
	}
	x.wantBack(control.HandoverExpired, 1)

	// All of it was read, so the stack may run on the target: an administrator decides.
	x = delivered(t)
	x.pass(lifetime)
	x.wantBack(control.HandoverNeedsAdmin, 0)
	if !strings.Contains(x.a.log.String(), "level=WARN") || x.a.record(x.id).Note == "" {
		t.Errorf("the log does not warn: %s", x.a.log.String())
	}
	x.ok(x.a.stacks.Start(context.Background(), "shop"))
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverEnded)

	// The station still learns from the target that it ended, and tells the source.
	x = delivered(t)
	x.pass(lifetime)
	x.a.Sweep(context.Background())
	h, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: h.EndProof})
	x.ok(err)
	x.wantBack(control.HandoverEnded, 1)
}

func TestARemovedStationLosesItsHandovers(t *testing.T) {
	gone := func(string) bool { return true }
	x := newTrip(t)
	x.propose()
	x.export(true)
	x.ok(x.a.EndStations(func(string) bool { return false }))
	x.a.wantState(x.id, control.HandoverReady)
	x.ok(x.a.EndStations(gone))
	x.ok(x.b.EndStations(gone))
	x.wantBack(control.HandoverExpired, 1)
	x.b.wantState(x.id, control.HandoverExpired)
	if x.a.Any() {
		t.Error("the station still has a handover")
	}
	for _, s := range []*side{x.a, x.b} {
		_, err := s.Status(office, x.id)
		wantCode(t, err, control.CodeNotFound)
	}

	x = delivered(t)
	x.ok(x.a.EndStations(gone))
	x.wantBack(control.HandoverNeedsAdmin, 0)

	// Work in progress ends on its own.
	x = newTrip(t)
	x.propose()
	done := x.export(false)
	x.ok(x.a.EndStations(gone))
	x.a.wantState(x.id, control.HandoverExporting)
	_, err := x.a.Done(context.Background(), done)
	x.ok(err)
	x.wantBack(control.HandoverExpired, 1)
}

func TestTheRemovalNeedsTheReceiptAndTheStackAsItWas(t *testing.T) {
	x := delivered(t)
	_, err := x.a.Remove(context.Background(), office, control.StationHandoverRemoveArgs{ID: x.id, Receipt: NewReceipt()})
	wantCode(t, err, control.CodeHandoverReceipt)
	x.a.wantState(x.id, control.HandoverDelivered)
	x.begin()
	x.importDone(control.HandoverOutcomeDone)
	// Stopped again after a start is another state as well.
	x.ok(x.a.stacks.Start(context.Background(), "shop"))
	x.pass(time.Minute)
	x.ok(x.a.stacks.Stop(context.Background(), "shop"))
	wantCode(t, x.remove(), control.CodeHandoverStarted)
	x.a.wantState(x.id, control.HandoverKept)
	if len(x.a.props.states) != 1 || x.a.has(x.id, ArchiveFile) {
		t.Errorf("a removal was proposed or the archive is left: %v", x.a.props.states)
	}
}

func TestTheStackStartedBeforeTheRemovalIsApprovedStays(t *testing.T) {
	x := delivered(t)
	x.begin()
	x.importDone(control.HandoverOutcomeDone)
	x.ok(x.remove())
	x.a.stacks.up = true
	a := x.a.approve(x.id)
	_, err := x.a.Begin(context.Background(), a)
	wantCode(t, err, control.CodeHandoverStarted)
	x.a.props.states[a.Proposal] = control.ProposalFailed
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverKept)
}

func TestAStationThatEndsTheRemovalKeepsTheStackStopped(t *testing.T) {
	x := delivered(t)
	x.begin()
	x.importDone(control.HandoverOutcomeDone)
	x.ok(x.remove())
	_, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.wantBack(control.HandoverKept, 0)
}

func TestARootlessStackIsNotRemoved(t *testing.T) {
	x := newTrip(t)
	x.a.Rootless = true
	x.propose()
	x.export(true)
	x.transfer()
	x.begin()
	x.importDone(control.HandoverOutcomeDone)
	for range 2 {
		wantCode(t, x.remove(), control.CodeOtherEngine)
		x.wantBack(control.HandoverKept, 0)
	}
}

func TestWorkThatBrokeOffIsEnded(t *testing.T) {
	// The export: the process is gone, the stack stands.
	x := newTrip(t)
	x.propose()
	_, err := x.a.Begin(context.Background(), x.a.approve(x.id))
	x.ok(err)
	x.ok(x.a.stacks.Stop(context.Background(), "shop"))
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverExporting)
	x.pass(workGrace)
	release, err := Hold(x.a.store.dir(x.id))
	x.ok(err)
	x.a.restart(x.a.StateDir)
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverExporting)
	release()
	x.wantBack(control.HandoverFailed, 1)

	// The import: whether the stack runs is only certain when there is none.
	for known, want := range map[bool]string{false: control.HandoverFailed, true: control.HandoverNeedsAdmin} {
		x = delivered(t)
		x.begin()
		x.b.stacks.known = known
		x.pass(workGrace)
		x.b.Sweep(context.Background())
		x.b.wantState(x.id, want)
		if known {
			_, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
			wantCode(t, err, control.CodeHandoverImporting)
			x.importDone(control.HandoverOutcomeFailed)
			x.b.wantState(x.id, control.HandoverFailed)
		}
	}

	// The removal.
	x = delivered(t)
	x.begin()
	x.importDone(control.HandoverOutcomeDone)
	x.ok(x.remove())
	_, err = x.a.Begin(context.Background(), x.a.approve(x.id))
	x.ok(err)
	x.pass(workGrace)
	x.wantBack(control.HandoverKept, 0)
}

func TestAnImportNobodyReportedKeepsItsReceiptForAnAdministrator(t *testing.T) {
	x := delivered(t)
	_, err := x.b.Import(context.Background(), office, x.id)
	x.ok(err)
	a := x.b.approve(x.id)
	a.Receipt = x.receipt
	_, err = x.b.Begin(context.Background(), a)
	x.ok(err)
	if h, err := x.b.Status(office, x.id); err != nil || h.Receipt != "" {
		t.Errorf("the station has the receipt before the import ended: %+v, %v", h, err)
	}
	if l, err := x.b.List(""); err != nil || strings.Contains(fmt.Sprintf("%+v", l), x.receipt) || strings.Contains(x.b.log.String(), x.receipt) {
		t.Errorf("the receipt is shown: %v", err)
	}
	x.pass(workGrace)
	x.b.Sweep(context.Background())
	x.b.wantState(x.id, control.HandoverNeedsAdmin)
	_, err = x.b.Done(context.Background(), control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeDone})
	x.ok(err)
	x.b.wantState(x.id, control.HandoverImported)
	x.ok(x.remove())

	// Without a receipt nobody can say that it runs, and a failure leaves none.
	x = delivered(t)
	x.begin()
	_, err = x.b.Done(context.Background(), control.HandoverDoneArgs{ID: x.id, Stack: "shop", Outcome: control.HandoverOutcomeDone})
	wantCode(t, err, control.CodeInvalid)
	x.importDone(control.HandoverOutcomeFailed)
	if r := x.b.wantState(x.id, control.HandoverFailed); r.Receipt != "" {
		t.Error("a failed import keeps its receipt")
	}
}

func TestAStackThatDoesNotStartIsTriedAgain(t *testing.T) {
	x := newTrip(t)
	x.propose()
	x.export(true)
	x.a.stacks.startErr = errors.New("the engine is not there yet")
	_, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.a.Sweep(context.Background())
	x.a.Sweep(context.Background())
	if x.a.stacks.starts != 1 {
		t.Fatalf("%d starts at once", x.a.stacks.starts)
	}
	// A service that stops meanwhile leaves the try to the next one.
	stopping, cancel := context.WithCancel(context.Background())
	cancel()
	x.pass(triesEvery)
	x.a.bringBack(stopping, x.a.record(x.id))
	if r := x.a.wantState(x.id, control.HandoverReturning); r.Tries != 1 {
		t.Fatalf("%d tries", r.Tries)
	}
	for range maxTries {
		x.pass(triesEvery)
		x.a.Sweep(context.Background())
	}
	x.a.wantState(x.id, control.HandoverNeedsAdmin)
	x.a.stacks.startErr, x.a.stacks.checkFails = nil, true
	_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverEnded)
	if !x.a.stacks.up {
		t.Error("the stack does not run")
	}
}

func TestAStackAnAdministratorTookOverIsLeftAlone(t *testing.T) {
	x := newTrip(t)
	x.propose()
	x.export(true)
	x.ok(x.a.stacks.Start(context.Background(), "shop"))
	x.pass(time.Minute)
	x.ok(x.a.stacks.Stop(context.Background(), "shop"))
	_, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.a.Sweep(context.Background())
	x.a.wantState(x.id, control.HandoverEnded)
	if x.a.stacks.up || x.a.stacks.starts != 1 {
		t.Error("the handover started a stack that a person stopped")
	}
}

func TestOldRecordsGo(t *testing.T) {
	x := newTrip(t)
	x.propose()
	_, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.b.Sweep(context.Background())
	x.b.wantState(x.id, control.HandoverEnded)
	x.pass(keepClosed + time.Second)
	x.b.Sweep(context.Background())
	_, err = x.b.Status(office, x.id)
	wantCode(t, err, control.CodeNotFound)
	if _, err := os.Stat(filepath.Join(x.b.StateDir, DirName, cacheTagFile)); err != nil {
		t.Errorf("the folder has no mark for the backup: %v", err)
	}
}

func TestALinkInThePlaceOfAFileIsNotFollowed(t *testing.T) {
	x := newTrip(t)
	x.propose()
	dir := x.b.store.dir(x.id)
	outside := filepath.Join(t.TempDir(), "outside")
	x.ok(os.WriteFile(outside, []byte("keep"), 0o600))
	for _, link := range []func(string, string) error{os.Symlink, os.Link} {
		x.ok(link(outside, filepath.Join(dir, ArchiveFile)))
		_, err := x.b.Write(office, control.StationHandoverPiece{ID: x.id, Size: 3, SHA256: sumOf([]byte("new")), Data: []byte("new")})
		wantCode(t, err, control.CodeInternal)
		if _, err := OpenArchive(dir, os.O_RDONLY); err == nil {
			t.Error("root opened the link")
		}
		x.ok(os.Remove(filepath.Join(dir, ArchiveFile)))
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "keep" {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestEveryStateAndTransitionIsKnown(t *testing.T) {
	known := map[string]bool{}
	for _, s := range control.HandoverStates() {
		known[s] = true
	}
	used := map[string]bool{}
	for side, states := range transitions {
		for from, to := range states {
			used[from] = true
			for _, s := range append(to, from) {
				if !known[s] || states[s] == nil {
					t.Errorf("%s: %s goes to %s, which is no state of it", side, from, s)
				}
			}
		}
	}
	if len(used) != len(known) {
		t.Errorf("states %v, used %v", known, used)
	}
}
