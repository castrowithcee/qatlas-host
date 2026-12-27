package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	multiShop = "/srv/old-shop-example"
	multiTidy = "/srv/tidy-app-example"
)

// multiBackend is moveBackend with two more foreign projects, one running and one stopped. The project wiki has no
// folder, so the table must lock it.
func multiBackend() *fakeBackend {
	b := moveBackend()
	shop := summary("old-shop-web-1", "example.invalid/shop:1", control.ContainerOK, "running", 60, 0)
	tidy := summary("tidy-app-1", "example.invalid/tidy:1", control.ContainerStopped, "exited", 0, 0)
	b.containers.Groups = append(b.containers.Groups,
		control.ContainerGroup{Kind: control.ContainerKindForeign, Name: "old-shop", State: control.ContainerOK, WorkingDir: multiShop,
			ConfigFiles: []string{multiShop + "/compose.yaml"}, Containers: []control.ContainerSummary{shop}},
		control.ContainerGroup{Kind: control.ContainerKindForeign, Name: "tidy-app", State: control.ContainerStopped, WorkingDir: multiTidy,
			ConfigFiles: []string{multiTidy + "/compose.yaml"}, Containers: []control.ContainerSummary{tidy}})
	return b
}

// multiPreview is the preview of the folder dir for the source moveSource, the way the command prints it.
func multiPreview(dir string, mod func(*control.SourceMoveResult)) control.SourceMoveResult {
	return movePreview(func(r *control.SourceMoveResult) {
		r.Path, r.Target = dir, moveSource+"/"+dir[strings.LastIndex(dir, "/")+1:]
		r.Warnings, r.Running = []control.SourceMoveIssue{}, nil
		if mod != nil {
			mod(r)
		}
	})
}

// multiModel is the interface with a fake sudo that prints previews for the command without --yes and outcome for the
// one with it.
func multiModel(t *testing.T, lang i18n.Lang, previews []control.SourceMoveResult, outcome string) (*Model, *fakeRoot) {
	t.Helper()
	return multiModelSized(t, lang, wideWidth, 40, previews, outcome)
}

func multiModelSized(t *testing.T, lang i18n.Lang, width, rows int, previews []control.SourceMoveResult, outcome string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := moveModel(t, lang, multiBackend(), false, width, rows, jsonOf(t, map[string]any{"into": moveSource, "projects": previews}), outcome)
	send(m, "go:containers", "M")
	return m, f
}

func defaultPreviews() []control.SourceMoveResult {
	return []control.SourceMoveResult{
		multiPreview(foreignDir, nil),
		multiPreview(multiShop, func(r *control.SourceMoveResult) {
			r.Running = []control.SourceMoveRunning{{Container: "old-shop-web-1", Project: "old-shop"}}
			r.Warnings = []control.SourceMoveIssue{{Code: control.MoveDowntime, Reason: "recreated", Fix: "quiet period"}}
		}),
		multiPreview(multiTidy, func(r *control.SourceMoveResult) {
			r.Blocks = []control.SourceMoveIssue{{Code: control.MoveOtherFilesystem, Reason: "different file systems", Fix: "choose another source"}}
		}),
	}
}

func TestMultiTableShowsEveryProjectWithItsStateFromOneRun(t *testing.T) {
	m, f := multiModel(t, i18n.English, defaultPreviews(), "")
	wantCommands(t, m, f, []string{"source", "move", "--into", moveSource, "--output", "json", "--", foreignDir, multiShop, multiTidy})
	contains(t, m, "Target source: "+moveSource, foreignDir, multiShop, multiTidy, "movable", "movable, downtime",
		"other-filesystem: different file systems Fix: choose another source", "not possible: the containers carry no working directory")
}

func TestMultiTableTicksOnlyWhatCanMove(t *testing.T) {
	m, _ := multiModel(t, i18n.English, defaultPreviews(), "")
	send(m, "x")
	if got := m.adm.list.Ticked(); !slices.Equal(got, []kittui.ItemID{foreignDir, multiShop}) {
		t.Fatalf("ticked %v", got)
	}
	// Space on a project that cannot move ticks nothing.
	m.adm.list.Select(kittui.ItemID(multiTidy))
	send(m, "space")
	if got := m.adm.list.Ticked(); len(got) != 2 {
		t.Fatalf("a locked project was ticked: %v", got)
	}
	send(m, "space")
	send(m, "up", "space")
	if got := m.adm.list.Ticked(); !slices.Equal(got, []kittui.ItemID{foreignDir}) {
		t.Fatalf("ticked %v", got)
	}
}

func TestMultiAsksOnceAndMovesTheTickedProjectsWithOneCommand(t *testing.T) {
	outcome := jsonOf(t, map[string]any{"into": moveSource, "summary": "2 moved", "projects": []map[string]any{
		{"path": foreignDir, "outcome": "moved", "target": moveTarget},
		{"path": multiShop, "outcome": "rolled-back", "reason": "failed at the deploy step: boom"}}})
	m, f := multiModel(t, i18n.English, defaultPreviews(), outcome)
	f.runErr = exitCode(t, "1")
	send(m, "x", "Z")
	says(t, m, "Move 2 projects into the source "+moveSource, foreignDir+" -> "+moveTarget+" (no container is running)",
		multiShop+" -> "+moveSource+"/old-shop-example (down while it moves)", "left out: data")
	if !shows(m.render(), "sudo qhost source move --into "+moveSource+" --yes --output json -- "+foreignDir+" "+multiShop) {
		t.Fatalf("the exact command is not shown:\n%s", m.render())
	}
	send(m, "y")
	wantCommands(t, m, f,
		[]string{"source", "move", "--into", moveSource, "--output", "json", "--", foreignDir, multiShop, multiTidy},
		[]string{"source", "move", "--into", moveSource, "--yes", "--output", "json", "--", foreignDir, multiShop})
	says(t, m, "1 of 2 projects are moved", "moved: "+foreignDir+" -> "+moveTarget, "taken back: "+multiShop+" (failed at the deploy step: boom)")
}

func TestMultiResultNamesSkippedNotAttemptedAndTheRestOfAnIncompleteWayBack(t *testing.T) {
	outcome := jsonOf(t, map[string]any{"into": moveSource, "projects": []map[string]any{
		{"path": foreignDir, "outcome": "skipped", "reason": "blocked now: engine-differs"},
		{"path": multiShop, "outcome": "rollback-incomplete", "reason": "failed at the commit step", "remaining": []string{"rename " + moveTarget + " back"}},
		{"path": multiTidy, "outcome": "not-attempted"}}})
	m, f := multiModel(t, i18n.English, defaultPreviews(), outcome)
	f.runErr = exitCode(t, "1")
	send(m, "x", "Z", "y")
	says(t, m, "The way back of "+multiShop+" did not finish", "skipped: "+foreignDir+" (blocked now: engine-differs)",
		"way back not finished: "+multiShop, "left to do by hand: rename "+moveTarget+" back", "not attempted: "+multiTidy)
}

func TestMultiAllMovedIsOneResult(t *testing.T) {
	outcome := jsonOf(t, map[string]any{"into": moveSource, "projects": []map[string]any{
		{"path": foreignDir, "outcome": "moved", "target": moveTarget}}})
	m, _ := multiModel(t, i18n.English, defaultPreviews(), outcome)
	send(m, "space", "Z", "y")
	says(t, m, "1 of 1 projects are moved and deployed")
}

func TestMultiOneFolderReadsTheSingleOutcome(t *testing.T) {
	outcome := jsonOf(t, map[string]any{"target": moveTarget, "project": "legacy-blog", "result": "moved", "location": moveTarget})
	m, f := multiModel(t, i18n.English, defaultPreviews(), outcome)
	send(m, "space", "Z", "y")
	if got := commandsOf(f); !slices.Equal(got[len(got)-1], []string{"source", "move", "--into", moveSource, "--yes", "--output", "json", "--", foreignDir}) {
		t.Fatalf("commands %v", got)
	}
	says(t, m, "1 of 1 projects are moved and deployed", "moved: "+foreignDir+" -> "+moveTarget)
}

func TestMultiAsksNothingWithoutATick(t *testing.T) {
	m, f := multiModel(t, i18n.English, defaultPreviews(), "")
	before := len(f.reqs)
	send(m, "Z")
	contains(t, m, "Tick at least one project that can move.")
	if len(f.reqs) != before || m.modal != nil {
		t.Fatalf("something ran or asked: %d, %v", len(f.reqs)-before, m.modal)
	}
}

func TestMultiEnterOpensTheSingleProjectPreview(t *testing.T) {
	m, f := multiModel(t, i18n.English, defaultPreviews(), "")
	m.root = (&fakeRoot{reports: func([]string) string { return jsonOf(t, movePreview(nil)) }}).hook()
	m.adm.list.Select(kittui.ItemID(foreignDir))
	send(m, "enter")
	_ = f
	says(t, m, "Move the project legacy-blog into the source "+moveSource)
}

func TestMultiLocksWhatTheTargetCannotTake(t *testing.T) {
	m := newTestModel(t, i18n.English, multiBackend(), wideWidth, 40)
	rows := []multiRow{
		{src: foreignSource{project: "a", dir: "/srv/a-example/shop", engine: aliceEngine}},
		{src: foreignSource{project: "b", dir: "/srv/b-example/shop"}},
		{src: foreignSource{project: "c", dir: "/srv/c-example/shop"}},
		{src: foreignSource{project: "d", dir: "relative"}},
	}
	dirs := m.multiLocks(rows, control.SourceStatus{Path: moveSource, Engine: control.EngineSystem})
	if !slices.Equal(dirs, []string{"/srv/b-example/shop"}) {
		t.Fatalf("dirs %v", dirs)
	}
	for i, want := range []string{"runs in the engine " + aliceEngine, "", "has the same name", "not an absolute path"} {
		got := ""
		if rows[i].lock != nil {
			got = rows[i].lock(m)
		}
		if !strings.Contains(got, want) || (want == "") != (rows[i].lock == nil) {
			t.Errorf("row %d: lock %q, want %q", i, got, want)
		}
	}
}

func TestMultiEscLeavesTheTableAndSudoIsOnlyAskedForThePreviews(t *testing.T) {
	m, f := multiModel(t, i18n.German, defaultPreviews(), "")
	contains(t, m, "beweglich, Ausfallzeit", "Zielquelle: "+moveSource)
	send(m, "esc")
	if m.adm.open {
		t.Fatal("the table stays open")
	}
	if got := commandsOf(f); len(got) != 1 {
		t.Fatalf("commands %v", got)
	}
}

func TestMultiAsksForTheSourceWhenSeveralCanTakeAProject(t *testing.T) {
	b := multiBackend()
	b.status.Engine.Sources = append(b.status.Engine.Sources, control.SourceStatus{ID: "srv-more-example", Path: "/srv/more-example", Kind: control.SourceKindLocal})
	m, f := moveModel(t, i18n.English, b, false, wideWidth, 40, jsonOf(t, map[string]any{"into": "/srv/more-example", "projects": defaultPreviews()}), "")
	send(m, "go:containers", "M")
	if m.set.form == nil || m.set.form.kind != formAdoptMulti || len(f.reqs) != 0 {
		t.Fatalf("form %+v, runs %d\n%s", m.set.form, len(f.reqs), m.render())
	}
	send(m, "pick:next", "ctrl+s")
	wantCommands(t, m, f, []string{"source", "move", "--into", "/srv/more-example", "--output", "json", "--", foreignDir, multiShop, multiTidy})
	contains(t, m, "Target source: /srv/more-example")
}

func TestMultiSaysWhyItCannotOpen(t *testing.T) {
	b := containersBackend()
	for i := range b.containers.Groups {
		if b.containers.Groups[i].Kind == control.ContainerKindForeign {
			b.containers.Groups[i].Kind = control.ContainerKindSingle
		}
	}
	m, _ := moveModel(t, i18n.English, b, false, wideWidth, 40, "", "")
	send(m, "go:containers", "M")
	contains(t, m, "No foreign project was found.")
	m, _ = moveModel(t, i18n.English, moveBackend(), false, wideWidth, 40, "", "")
	m.snap.status.Engine.Sources = nil
	send(m, "go:containers", "M")
	contains(t, m, "No stack folder can take a project")
}
