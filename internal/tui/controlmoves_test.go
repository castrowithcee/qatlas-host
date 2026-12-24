package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlview"
)

var (
	_ controlview.Mover = (*HostChannel)(nil)
	_ controlview.Mover = (*fakeHosts)(nil)
)

// fakeMoves is what a fakeHosts answers about moves and what it was asked.
type fakeMoves struct {
	preview control.ControlMovePreview
	// move is what start, show, continue and cancel answer; steps are answered by continue, one each.
	move    control.ControlMove
	steps   []control.ControlMove
	listed  []control.ControlMove
	started []control.ControlMovePreviewArgs
	asked   []string
}

func (f *fakeHosts) ControlMovePreview(_ context.Context, a control.ControlMovePreviewArgs) (control.ControlMovePreview, error) {
	f.moves.asked = append(f.moves.asked, "preview")
	return f.moves.preview, nil
}

func (f *fakeHosts) ControlMoveStart(_ context.Context, a control.ControlMovePreviewArgs) (control.ControlMove, error) {
	f.moves.started = append(f.moves.started, a)
	return f.moves.move, nil
}

func (f *fakeHosts) ControlMoveList(context.Context) (control.ControlMoveList, error) {
	f.moves.asked = append(f.moves.asked, "list")
	return control.ControlMoveList{Moves: f.moves.listed}, nil
}

func (f *fakeHosts) ControlMoveShow(context.Context, string) (control.ControlMove, error) {
	f.moves.asked = append(f.moves.asked, "show")
	return f.moves.move, nil
}

func (f *fakeHosts) ControlMoveContinue(context.Context, string) (control.ControlMove, error) {
	f.moves.asked = append(f.moves.asked, "continue")
	if len(f.moves.steps) > 0 {
		f.moves.move, f.moves.steps = f.moves.steps[0], f.moves.steps[1:]
	}
	return f.moves.move, nil
}

func (f *fakeHosts) ControlMoveCancel(context.Context, string) (control.ControlMove, error) {
	f.moves.asked = append(f.moves.asked, "cancel")
	f.moves.move.State = control.MoveCancelling
	return f.moves.move, nil
}

const demoMoveID = "mv-0123456789abcdef"

// demoMove is a move of three invented stacks from web to spare: one over, one waiting for an approval, one waiting.
func demoMove() control.ControlMove {
	stack := func(name, step string) control.ControlMoveProgress {
		return control.ControlMoveProgress{ControlMoveStack: control.ControlMoveStack{Stack: name, SourceEngine: "system", TargetEngine: "system"}, Step: step}
	}
	moved := stack("shop", control.MoveStepOver)
	moved.Result, moved.Todo = control.MoveResultMoved, []control.MoveTodo{{Code: control.MoveTodoDNS, Values: []string{"shop.example.org"}},
		{Code: control.MoveTodoPorts, Values: []string{"tcp/443"}}}
	export := stack("web", control.MoveStepApproveExport)
	export.Fingerprint = "SHA256:DemoDemoDemoDemoDemoDemoDemoDemoDemoDemo012"
	return control.ControlMove{ID: demoMoveID, State: control.MoveRunning, Source: "web.example.org", Target: "spare.example.org",
		Started: at(28, 9, 0), Background: true, Stacks: []control.ControlMoveProgress{moved, export, stack("blog", control.MoveStepWaiting)}}
}

// demoMoveHosts are demoProposeHosts with two more hosts that may propose, one of them of an earlier release, and a
// comparison and a move of invented values.
func demoMoveHosts() *fakeHosts {
	h := demoProposeHosts()
	up := h.res.Hosts[0]
	up.Version.Value = control.StationMovePreviewSince
	h.res.Hosts[0] = up
	spare, old := up, up
	spare.Name, spare.Address, spare.Stacks = "spare.example.org", "spare.example.org", control.HostReading[control.HostStacks]{}
	old.Name, old.Address, old.Version.Value = "old.example.org", "old.example.org", "v0.11.0"
	h.res.Hosts = append(h.res.Hosts, spare, old)
	data := &control.StationMoveStack{Name: "shop", Blocks: []string{control.StackMoveUncommitted}, Warnings: []string{control.StackMoveWebhook}}
	h.moves.preview = control.ControlMovePreview{Source: control.ControlMoveHost{Host: up.Name}, Target: control.ControlMoveHost{Host: spare.Name},
		Stacks: []control.ControlMoveStackView{{ControlMoveStack: control.ControlMoveStack{Stack: "shop", SourceEngine: "system"}, Data: data},
			{ControlMoveStack: control.ControlMoveStack{Stack: "web", SourceEngine: "system"}, Problem: control.MoveStackFailed}},
		Findings: []control.MoveFinding{
			{MoveText: control.MoveText{Rule: "load-unknown", Text: "x", Values: []string{"web"}}, Level: control.MoveInfo,
				Basis: control.MoveText{Rule: "no-history", Text: "y"}},
			{MoveText: control.MoveText{Rule: "memory", Text: "x", Values: []string{"6.0 GiB", "8.0 GiB", "3.0 GiB"}}, Level: control.MoveConflict,
				Basis: control.MoveText{Rule: "peaks", Text: "y", Values: []string{"7"}}},
			{MoveText: control.MoveText{Rule: "later-rule", Text: "A rule of a later release."}, Level: control.MoveInfo,
				Basis: control.MoveText{Rule: "later-basis", Text: "something new"}}},
		Fits: []control.MoveText{{Rule: "disk", Text: "x", Values: []string{"2.0 GiB", control.MovePlaceAll, "system", "60 GiB"}}}}
	h.moves.move = demoMove()
	h.moves.listed = []control.ControlMove{demoMove()}
	return h
}

// ticked are the keys that lead from Control to the comparison of the first two stacks.
var moveToPreview = []string{"enter", "v", "space", "down", "space", "enter", "down", "down", "enter"}

func movesModel(t *testing.T, lang i18n.Lang, h *fakeHosts, width, rows int, keys ...string) *Model {
	t.Helper()
	m := controlModel(t, lang, h, width, rows)
	m.loc = time.UTC
	m.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	send(m, keys...)
	return m
}

func TestControlMoveStartsOnlyAfterTheQuestion(t *testing.T) {
	h := demoMoveHosts()
	m := movesModel(t, i18n.English, h, wideWidth, 80, moveToPreview...)
	contains(t, m, "Compare 2 stacks: web.example.org to spare.example.org", "Block: uncommitted changes", "Possible conflicts",
		"6.0 GiB of memory", "A rule of a later release.", "Based on something new", "for the stacks of the engine system")
	send(m, "enter")
	contains(t, m, "Move 2 stacks from web.example.org to spare.example.org?")
	send(m, "n")
	if len(h.moves.started) != 0 {
		t.Fatalf("cancelled, but started %v", h.moves.started)
	}
	send(m, "enter", "y")
	if len(h.moves.started) != 1 {
		t.Fatalf("started %d moves", len(h.moves.started))
	}
	want := []control.ControlMoveStack{{Stack: "shop", SourceEngine: "system", TargetEngine: "system"}, {Stack: "web", SourceEngine: "system", TargetEngine: "system"}}
	if got := h.moves.started[0]; got.Source != "web.example.org" || got.Target != "spare.example.org" || !slices.Equal(got.Stacks, want) {
		t.Fatalf("started %+v", got)
	}
	contains(t, m, "Move from web.example.org to spare.example.org", "waits for the approval of the export on web.example.org",
		"SHA256:DemoDemo", "To do outside of Qatlas Host", "shop.example.org")
}

func TestControlMoveShowsWhyATargetCannotTakePart(t *testing.T) {
	h := demoMoveHosts()
	m := movesModel(t, i18n.English, h, wideWidth, 80, "enter", "v", "space", "enter")
	contains(t, m, "old.example.org", "needs "+control.StationMovePreviewSince, "role read only")
	send(m, "end", "enter")
	contains(t, m, "Runs v0.11.0 and needs "+control.StationMovePreviewSince+" or newer.")
	if slices.Contains(h.moves.asked, "preview") {
		t.Fatal("a host that cannot take part was compared")
	}
}

func TestControlMoveNeedsAStack(t *testing.T) {
	m := movesModel(t, i18n.English, demoMoveHosts(), wideWidth, 80, "enter", "v", "enter")
	contains(t, m, "Tick at least one stack first.")
}

func TestControlMoveCancelSaysWhatHappens(t *testing.T) {
	h := demoMoveHosts()
	m := movesModel(t, i18n.English, h, wideWidth, 80, "V", "enter", "X")
	contains(t, m, "Cancel the move from web.example.org to spare.example.org?", "web goes back to web.example.org",
		"Stacks already moved: 1", "Stacks not yet begun: 1")
	send(m, "n")
	if slices.Contains(h.moves.asked, "cancel") {
		t.Fatal("cancelled without a yes")
	}
	send(m, "X", "y")
	contains(t, m, "being cancelled")
	send(m, "esc")
	contains(t, m, "Moves of stacks")
	send(m, "esc")
	if m.ctl.HelpState() != "" {
		t.Fatalf("still on a page of a move: %s", m.ctl.HelpState())
	}
}

// TestControlMoveWithoutAServiceGoesOnWhileAnotherPageIsShown leads the move of a station without a host service: it is
// asked again with growing pauses until it is over, also when another area is shown.
func TestControlMoveWithoutAServiceGoesOnWhileAnotherPageIsShown(t *testing.T) {
	h := demoMoveHosts()
	move := demoMove()
	move.Background = false
	over := move
	over.State = control.MoveOver
	h.moves.listed, h.moves.move, h.moves.steps = []control.ControlMove{move}, move, []control.ControlMove{move, move, over}
	m := controlModel(t, i18n.English, h, wideWidth, 80)
	var pauses []time.Duration
	var due []func(time.Time) tea.Msg
	m.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		pauses, due = append(pauses, d), append(due, fn)
		return nil
	}
	send(m, "V")
	contains(t, m, "goes on only while this program stays open")
	send(m, "esc", "go:deployment")
	for i := 0; i < 10 && len(due) > 0; i++ {
		next := due[0]
		due = due[1:]
		_, cmd := m.Update(next(testNow))
		drain(m, cmd)
	}
	if n := strings.Count(strings.Join(h.moves.asked, " "), "continue"); n != 3 {
		t.Fatalf("asked %v, want three steps", h.moves.asked)
	}
	if !slices.IsSorted(pauses) || pauses[len(pauses)-1] <= pauses[0] {
		t.Fatalf("pauses %v do not grow", pauses)
	}
}

func TestControlMoveGoldens(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			for page, keys := range map[string][]string{"select": moveToPreview[:5], "preview": moveToPreview, "progress": {"V", "enter"}} {
				t.Run(page+"."+name+"."+size, func(t *testing.T) {
					width, rows := dim[0], dim[1]
					m := movesModel(t, lang, demoMoveHosts(), width, rows, keys...)
					screen := m.render()
					checkScreen(t, screen, width, rows)
					checkGolden(t, "control.move."+page+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
