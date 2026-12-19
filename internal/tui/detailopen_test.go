package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// wantDetail checks that the detail shows the stack name of engine, opened from the area from, and that the tab
// line marks Deployment > Stacks whatever that was.
func wantDetail(t *testing.T, m *Model, engine, name string, from kittui.AreaID) {
	t.Helper()
	r, ok := m.rows[m.chosen]
	if m.area != areaDetail || !ok || r.name != name || r.engine != engine {
		t.Fatalf("area %s, stack %q of %q, want the detail of %q of %q", m.area, r.name, r.engine, name, engine)
	}
	spec := m.frameSpec()
	if spec.ActiveArea != areaDeployment || spec.ActiveTab != kittui.TabID(areaStacks) || m.detailOrigin() != from {
		t.Fatalf("the tab line marks %s > %s, opened from %s", spec.ActiveArea, spec.ActiveTab, m.detailOrigin())
	}
}

// twoEnginesStackContainers has a stack wiki with containers in each of two engines.
func twoEnginesStackContainers() *fakeBackend {
	b := twoEnginesBackend()
	sys := summary("wiki-app-1", "example.invalid/wiki:1", control.ContainerOK, "running", 60, 0)
	own := summary("wiki-app-2", "example.invalid/wiki:2", control.ContainerOK, "running", 60, 0)
	b.containers = control.ContainerListResult{Groups: append(
		ctMark(control.EngineSystem, false, control.ContainerGroup{Kind: control.ContainerKindOwn, Name: "wiki", Containers: []control.ContainerSummary{sys}}),
		ctMark(ctAlice, false, control.ContainerGroup{Kind: control.ContainerKindOwn, Name: "wiki", Containers: []control.ContainerSummary{own}})...)}
	b.containerDetails = map[string]control.ContainerDetail{
		"wiki-app-2@" + ctAlice: {ContainerSummary: own, ID: "a11ce0000002", Kind: control.ContainerKindOwn, Project: "wiki"},
	}
	return b
}

func TestTheTabLineHasNoStackDetail(t *testing.T) {
	if slices.ContainsFunc(areas(), func(a kittui.Area) bool { return a.ID == areaDetail }) {
		t.Fatal("the stack detail is an area of the tab line")
	}
}

func TestEnterInStacksOpensTheDetailAndEscReturnsWithTheMark(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "down", "down", "enter")
	marked, _ := m.list.Selected()
	if m.chosen != marked {
		t.Fatalf("detail of %s, marked %s", m.chosen, marked)
	}
	wantDetail(t, m, "", m.rows[marked].name, areaStacks)
	send(m, "esc")
	if got, _ := m.list.Selected(); m.area != areaStacks || got != marked {
		t.Fatalf("esc: area %s, mark %s, want Stacks on %s", m.area, got, marked)
	}
}

func TestTheKeyInContainersOpensTheStackOfTheEngine(t *testing.T) {
	m := newTestModel(t, i18n.English, twoEnginesStackContainers(), ctWide, ctWideRows)
	send(m, "go:containers")
	selectIn(t, m, ctAlice, "wiki-app-2")
	marked, _ := m.ctList.Selected()
	send(m, "a")
	wantDetail(t, m, ctAlice, "wiki", areaContainers)
	send(m, "esc")
	if got, _ := m.ctList.Selected(); m.area != areaContainers || got != marked {
		t.Fatalf("esc: area %s, mark %s, want Containers on %s", m.area, got, marked)
	}
	// The open detail of a container leads to its stack as well and is open again after esc.
	send(m, "enter", "a")
	wantDetail(t, m, ctAlice, "wiki", areaContainers)
	send(m, "esc")
	if m.area != areaContainers || !m.ctv.open || m.ctv.name != "wiki-app-2" {
		t.Fatalf("esc: area %s, container detail open %v of %q", m.area, m.ctv.open, m.ctv.name)
	}
}

func TestTheKeyInContainersNeedsAContainerOfAStack(t *testing.T) {
	m := newTestModel(t, i18n.English, containersBackend(), ctWide, ctWideRows)
	send(m, "go:containers")
	for _, name := range []string{"legacy-blog-web-1", "example-cache"} {
		selectIn(t, m, "", name)
		if hints := m.stackDetailHints(); len(hints) != 0 {
			t.Fatalf("%s offers %v", name, hints)
		}
		send(m, "a")
		if m.area != areaContainers {
			t.Fatalf("%s: area %s", name, m.area)
		}
	}
	selectIn(t, m, "", "demo-stack-db-1")
	if !slices.ContainsFunc(m.footerHints(), func(h kittui.Hint) bool { return h.Action == actStackDetail }) {
		t.Fatalf("footer %v lacks the key", m.footerHints())
	}
	send(m, "a")
	wantDetail(t, m, "", "demo-stack", areaContainers)
}

func TestTheKeyInRunsOpensTheStackOfTheMarkedRun(t *testing.T) {
	m := newTestModel(t, i18n.English, twoEnginesBackend(), wideWidth, detailRows)
	send(m, "go:runs", "home")
	for range 5 {
		if r, ok := m.selectedRun(); ok && r.engine == ctAlice {
			break
		}
		send(m, "down")
	}
	marked, _ := m.runsList.Selected()
	if !slices.ContainsFunc(m.footerHints(), func(h kittui.Hint) bool { return h.Action == actStackDetail }) {
		t.Fatalf("footer %v lacks the key", m.footerHints())
	}
	send(m, "a")
	wantDetail(t, m, ctAlice, "wiki", areaRuns)
	send(m, "esc")
	if got, _ := m.runsList.Selected(); m.area != areaRuns || got != marked {
		t.Fatalf("esc: area %s, mark %s, want Runs on %s", m.area, got, marked)
	}
}

func TestEscClosesAChoiceBeforeItLeavesTheDetail(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	send(m, "go:runs", "home")
	for range 10 {
		if r, ok := m.selectedRun(); ok && r.stack == "demo-stack" {
			break
		}
		send(m, "down")
	}
	send(m, "a", "o")
	if m.pick == nil {
		t.Fatal("no choice of a backup")
	}
	send(m, "esc")
	if m.pick != nil || m.area != areaDetail {
		t.Fatalf("esc: pick %v, area %s", m.pick != nil, m.area)
	}
	send(m, "esc")
	if m.area != areaRuns {
		t.Fatalf("second esc: area %s", m.area)
	}
}

func TestTheCommandsOfTheDetailNameTheDetailElsewhere(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, detailRows)
	ok, reason := m.commandAvailable(actRestore, areaDetail)(kittui.Context{})
	if ok || reason != m.text.Lookup(textCmdOpenDetail) {
		t.Fatalf("restore in Stacks: %v %q", ok, reason)
	}
}
