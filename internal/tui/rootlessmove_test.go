package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// rootlessRestoreModel is the regular backup page of a host with the system engine and the rootless engine of alice. The
// planner records the engine the interface named and answers with the parts of a rootless stack.
func rootlessRestoreModel(t *testing.T, lang i18n.Lang, stacks ...control.StackInfo) (*Model, *fakeRoot, *string) {
	t.Helper()
	m, f := regularModel(t, lang, wideWidth, 40, regularOn())
	standInRestoreStack(t, m, nil, nil)
	f.report = appliedReport(hostchange.ActionBackupRestoreStack)
	m.snap.engines = []string{control.EngineSystem, aliceEngine}
	m.snap.stacks.Stacks = stacks
	engine := new(string)
	m.bk.reg.stackArgs = func(ctx context.Context, target, snapshot, stack string) ([]string, error) {
		*engine = EngineOf(ctx)
		parts := []string{"way=dump", "engine=" + aliceEngine, "stack-folder=/home/alice/stacks/shop", "volume-folder=/home/alice/volumes",
			"user-ids=0:100000:65536", "group-ids=0:100000:65536", "folder=/home/alice/stacks/shop/data"}
		return append([]string{target, snapshot, stack}, parts...), nil
	}
	return m, f, engine
}

func TestRestoreStackOfARootlessEngineNamesTheEngineAndBothRanges(t *testing.T) {
	m, f, engine := rootlessRestoreModel(t, i18n.English, control.StackInfo{Name: "shop", Engine: aliceEngine})
	send(m, "s")
	if screen := flat(m.render()); !strings.Contains(screen, "Engine") || !strings.Contains(screen, "automatic") {
		t.Fatalf("the form has no choice of the engine:\n%s", screen)
	}
	send(m, seq(typed("shop"), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"rootless engine rootless:alice", "0:100000:65536 and the group IDs 0:100000:65536", "/home/alice/stacks/shop/data"} {
		if m.modal == nil || !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	if *engine != aliceEngine {
		t.Fatalf("the planner was asked for the engine %q", *engine)
	}
	send(m, "y")
	if args := f.lastArgs(t); !slices.Contains(args, "engine="+aliceEngine) || !slices.Contains(args, "user-ids=0:100000:65536") {
		t.Fatalf("arguments %q", args)
	}
}

func TestRestoreStackWithTheNameInSeveralEnginesAsksForTheChoice(t *testing.T) {
	m, _, engine := rootlessRestoreModel(t, i18n.German, control.StackInfo{Name: "shop", Engine: control.EngineSystem}, control.StackInfo{Name: "shop", Engine: aliceEngine})
	send(m, "s")
	send(m, seq(typed("shop"), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal != nil || m.set.form == nil || !strings.Contains(screen, "Mehrere Engines haben einen Stack shop: rootless:alice, system") {
		t.Fatalf("no choice was asked for:\n%s", screen)
	}
	send(m, seq(keys("pick:next"), keys("pick:next"), keys("ctrl+s"))...)
	if m.modal == nil || *engine != aliceEngine {
		t.Fatalf("the chosen engine %q was not used:\n%s", *engine, m.render())
	}
}

func TestStackExportOfARootlessEngineNamesItInTheAction(t *testing.T) {
	m, f, _ := stackExportModel(t, i18n.English, control.StackMoveCheckResult{Engine: aliceEngine})
	m.detail.engine = aliceEngine
	send(m, "ctrl+s")
	send(m, seq(typed(backuptarget.ConfirmPart(exportPassphrase)), keys("ctrl+s"))...)
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "rootless engine rootless:alice") {
		t.Fatalf("the question does not name the engine:\n%s", screen)
	}
	send(m, "y")
	if args := f.lastArgs(t); args[len(args)-1] != hostchange.StackExportEngine+aliceEngine {
		t.Fatalf("arguments %q", args)
	}
}

func rootlessPreview() stackimport.Preview {
	p := importPreviewOK()
	ns := func(inside, outside, count uint64) ownermap.Namespace {
		m := idmap.Map{{Inside: inside, Outside: outside, Count: count}}
		return ownermap.Namespace{UID: m, GID: m}
	}
	p.Engine, p.Owners = aliceEngine, &ownermap.Shift{From: ns(0, 231072, 65536), To: ns(0, 100000, 65536)}
	p.NotChecked = append(p.NotChecked, control.StackMoveUnchecked{What: "low-ports",
		Reason: "this host lets users listen only on ports from 1024 on (net.ipv4.ip_unprivileged_port_start), so the rootless engine may not be able to publish these: web: port 80/tcp"})
	p.Routes = []stackimport.Route{{Domain: "demo.example.org", Service: "web", Outcome: stackimport.Outcome{State: stackimport.StateNotPossible, Code: stackimport.RouteRootless}}}
	return p
}

func TestStackImportPreviewShowsTheEngineTheRangesAndTheNotesOfARootlessEngine(t *testing.T) {
	m, f := stackImportModel(t, i18n.English, importBackend(rootlessPreview(), nil)())
	fillImportForm(m, "")
	var all string
	for range 6 {
		all += flat(m.render()) + "\n"
		send(m, "pgdown")
	}
	for _, w := range []string{"Engine rootless:alice", "from the old range (user IDs 0:231072:65536", "to the range of this engine (user IDs 0:100000:65536",
		"ports from 1024 on, so the rootless engine may not be able to publish: web: port 80/tcp", "which the reverse proxy reaches only through a port of the host"} {
		if !strings.Contains(all, w) {
			t.Errorf("the preview lacks %q:\n%s", w, all)
		}
	}
	send(m, "y")
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "goes into the rootless engine rootless:alice") {
		t.Fatalf("the question does not name the engine:\n%s", screen)
	}
	send(m, "y")
	if got := f.lastArgs(t); !slices.Contains(got, hostchange.StackImportEngine+aliceEngine) {
		t.Fatalf("arguments %q", got)
	}
}

func TestStackImportChoosesTheEngineAndShowsTheBlocksOfTheEngine(t *testing.T) {
	p := importPreviewOK()
	p.Blocks = []control.StackMoveIssue{{Code: stackimport.BlockEngine, Reason: "this host has no rootless engine", Fix: "x"},
		{Code: stackimport.BlockOwners, Reason: "files belong to numbers that have no place", Fix: "x", Items: []string{"/data/db: user ID 70000"}}}
	b := importBackend(p, nil)()
	m, _ := stackImportModel(t, i18n.German, b)
	m.snap.engines = []string{control.EngineSystem, aliceEngine}
	send(m, "esc", "Q")
	send(m, seq(typed(importFile), keys("tab"), typed(importPassphrase), keys("tab"), keys("tab"), keys("pick:next"), keys("pick:next"), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, w := range []string{"Keine Engine dieses Hosts nimmt das Archiv", "deploy-service setup --rootless", "keinen Platz", "/data/db: user ID 70000"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the preview lacks %q:\n%s", w, screen)
		}
	}
	fakeImports.Lock()
	engine := fakeImports.engine[b]
	fakeImports.Unlock()
	if engine != aliceEngine {
		t.Fatalf("the preview was asked for the engine %q", engine)
	}
}
