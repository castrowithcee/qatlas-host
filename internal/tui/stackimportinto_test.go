package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

const rootlessDir = "/home/ada/rootless-stacks"

// intoSources are the paths of the sources of the system engine of the fake host, in the order of the form.
func intoSources() []string {
	out := []string{stackDir, localDir}
	slices.Sort(out)
	return out
}

// importIntoBackend is a host with two sources of the system engine and one of a rootless engine.
func importIntoBackend(p stackimport.Preview, err error) func() *fakeBackend {
	return func() *fakeBackend {
		b := twoFoldersBackend()
		for i := range b.status.Engine.Sources {
			b.status.Engine.Sources[i].Engine = control.EngineSystem
		}
		b.status.Engine.Sources = append(b.status.Engine.Sources,
			control.SourceStatus{ID: "rootless-example", Path: rootlessDir, Engine: "rootless:ada", Kind: control.SourceKindLocal})
		fakeImports.Lock()
		fakeImports.res[b], fakeImports.err[b] = p, err
		fakeImports.Unlock()
		return b
	}
}

// importIntoPreview is the preview of an import into the source stackDir, which has a remote.
func importIntoPreview() stackimport.Preview {
	p := importPreviewOK()
	p.Folder = stackDir + "/demo-stack"
	p.Into = control.StackImportSourceInfo{ID: "srv-stacks-example", Path: stackDir, Remote: true, URL: repoURL}
	p.Notes = []control.StackMoveIssue{{Code: control.StackImportIgnored, Reason: "the ignore rules leave out the folder", Fix: "x", Items: []string{"demo-stack/data"}}}
	return p
}

func askedImport(b *fakeBackend) []string {
	fakeImports.Lock()
	defer fakeImports.Unlock()
	return fakeImports.asked[b]
}

func fillImportInto(m *Model) {
	send(m, seq(typed(importFile), keys("tab"), typed(importPassphrase), keys("tab", "right", "f2"))...)
}

func TestStackImportFormOffersTheSourcesOfTheSystemEngine(t *testing.T) {
	m, _ := stackImportModel(t, i18n.English, importIntoBackend(importIntoPreview(), nil)())
	screen := flat(m.render())
	if !strings.Contains(screen, "a new stack folder of its own") || strings.Contains(screen, rootlessDir) {
		t.Fatalf("the choice is wrong:\n%s", screen)
	}
	got := m.importTargets()
	if len(got) != 2 || got[0].Path != intoSources()[0] || got[1].Path != intoSources()[1] {
		t.Fatalf("targets %v", got)
	}
	m, _ = stackImportModel(t, i18n.English, importBackend(importPreviewOK(), nil)())
	if screen := flat(m.render()); strings.Contains(screen, "Into") {
		t.Fatalf("a host without a source offers the choice:\n%s", screen)
	}
}

func TestStackImportIntoAsksForTheSourceAndRunsWithInto(t *testing.T) {
	b := importIntoBackend(importIntoPreview(), nil)()
	m, f := stackImportModel(t, i18n.English, b)
	fillImportInto(m)
	if asked := askedImport(b); len(asked) != 4 || asked[2] != "" || asked[3] != intoSources()[0] {
		t.Fatalf("the preview was asked for %q", asked)
	}
	screen := flat(m.render())
	for _, w := range []string{"joins the source " + stackDir + " in one commit, which is pushed to " + repoURL, "What to know of the source (1)", "ignore rules of the source"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the preview lacks %q:\n%s", w, screen)
		}
	}
	send(m, "y")
	if screen := flat(m.render()); m.modal == nil || !strings.Contains(screen, "of the source "+stackDir) {
		t.Fatalf("the question does not name the source:\n%s", screen)
	}
	send(m, "y")
	got := f.lastArgs(t)
	want := []string{hostchange.ActionStackImport, importFile, stackDir + "/demo-stack", importPreviewOK().SHA256, hostchange.StackImportInto + stackDir}
	if !slices.Equal(got[len(got)-5:], want) {
		t.Fatalf("arguments %q", got)
	}
}

func TestStackImportIntoAFolderFieldIsAProblem(t *testing.T) {
	m, _ := stackImportModel(t, i18n.English, importIntoBackend(importIntoPreview(), nil)())
	send(m, seq(typed(importFile), keys("tab"), typed(importPassphrase), keys("tab", "right", "tab"), typed("/srv/x"), keys("f2"))...)
	if screen := flat(m.render()); m.modal != nil || !strings.Contains(screen, "Leave this field empty") {
		t.Fatalf("a folder with a source went on:\n%s", screen)
	}
}

func TestStackImportIntoNeedsTheServiceAndAsksNothing(t *testing.T) {
	p := importIntoPreview()
	p.HostChecked = false
	m, f := stackImportModel(t, i18n.German, importIntoBackend(p, nil)())
	fillImportInto(m)
	if screen := flat(m.render()); !strings.Contains(screen, "Ein Import in eine Quelle braucht ihn") {
		t.Fatalf("the preview does not say the service is needed:\n%s", screen)
	}
	send(m, "y")
	if screen := flat(m.render()); m.modal != nil || len(f.reqs) != 0 || !strings.Contains(screen, "Ein Import in eine Quelle braucht ihn") {
		t.Fatalf("a question was asked or the message is missing:\n%s", screen)
	}
}

// Every code a block or note of an import can have shows its own text in both languages.
func TestStackImportEveryIssueCodeHasATextInBothLanguages(t *testing.T) {
	codes := []string{control.StackImportNotSystem, control.StackImportNameTaken, control.StackImportRemoving, control.StackImportProject,
		control.StackImportVolume, control.StackImportFolder, control.StackImportArchitecture, control.StackImportSettings,
		control.StackImportIgnored, control.StackImportSource, control.MoveRootStack, control.MoveSourceUnreadable, control.MoveTargetName,
		control.MoveTargetExists, control.MoveTargetOverlaps, control.MoveProjectName, control.MoveAbsoluteBind, control.MoveSecretsInEnv,
		stackimport.BlockUnreadable, stackimport.BlockProjectName, stackimport.BlockFolderThere, stackimport.BlockVolumeName, stackimport.BlockSpace, stackimport.BlockSystemPath}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 40)
		for _, code := range codes {
			if _, known := importIssueTexts[code]; !known {
				t.Errorf("%s has no text", code)
				continue
			}
			for _, part := range []string{"reason", "fix"} {
				id := importIssueID(code, part)
				if got := m.text.Lookup(id); got == "" || got == string(id) {
					t.Errorf("%s %s has no text in %v", code, part, lang)
				}
			}
		}
	}
}

func TestGoldenStackImportFormWithSources(t *testing.T) {
	goldenScreens(t, "stacks.import.sources", 40, importIntoBackend(importIntoPreview(), nil), "Q")
}

func TestGoldenStackImportIntoPreview(t *testing.T) {
	goldenScreens(t, "stacks.import.into", 40, importIntoBackend(importIntoPreview(), nil),
		seq(keys("Q"), typed(importFile), keys("tab"), typed(importPassphrase), keys("tab", "right", "f2"))...)
}
