package tui

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// overviewRows is tall enough for every section at both widths.
const overviewRows = 40

// overviewModel is the demo model on the overview with the content focused.
func overviewModel(t *testing.T, lang i18n.Lang, width, rows int) *Model {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	send(m, "go:overview")
	return m
}

// groupOf is the first group of a section with the rank; the zero group when there is none.
func groupOf(d ovData, area kittui.AreaID, rank int) ovGroup {
	for _, s := range d.sections {
		for _, g := range s.groups {
			if s.area == area && g.rank == rank {
				return g
			}
		}
	}
	return ovGroup{}
}

func cardValues(m *Model) map[string]string {
	out := map[string]string{}
	for _, c := range groupOf(m.overviewData(), areaDeployment, rankCards).cards {
		out[c.key] = c.value
	}
	return out
}

func TestOverviewCardsCountTheData(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.ct.groups = []control.ContainerGroup{{Name: "demo-stack", Kind: control.ContainerKindOwn, Containers: []control.ContainerSummary{
		{Name: "a", State: control.ContainerUnhealthy}, {Name: "b", State: control.ContainerOK}, {Name: "c", State: control.ContainerRestarting}}}}
	m.ct.loaded = true
	m.prop.list = []control.ProposalInfo{{ID: "p1", State: control.ProposalOpen}, {ID: "p2", State: "approved"}}
	m.sys.prop.read, m.sys.prop.err, m.sys.prop.items = true, nil, []control.ProposalInfo{{ID: "h1", State: control.ProposalOpen}}
	want := map[string]string{"running": "4", "stopped": "0", "paused": "1", "findings": "3", "updates": "2", "unhealthy": "2", "proposals": "1"}
	for k, v := range want {
		if got := cardValues(m)[k]; got != v {
			t.Errorf("card %s = %q, want %q", k, got, v)
		}
	}
	// The open proposals of the host service count in the Host section, not in the cards of Deployment.
	if l := groupOf(m.overviewData(), areaHost, rankCards).lines; len(l) != 2 || l[1].key != "host:proposals" || l[1].word != "1" || l[1].area != areaInbox {
		t.Errorf("host lines: %+v", l)
	}
	// Nothing read yet is no zero.
	m.ct.loaded, m.loaded = false, false
	if got := cardValues(m); got["unhealthy"] != "-" || got["running"] != "-" {
		t.Errorf("unread cards: %v", got)
	}
}

func TestOverviewHintsNameTheStacksWithTheirReason(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	hints := groupOf(m.overviewData(), areaDeployment, rankAttention).lines
	// The errors come first, the stacks with only a check warning follow.
	if len(hints) != 3 || hints[0].stack.name != "photo-album" || hints[0].word != "rollback" ||
		hints[1].stack.name != "demo-stack" || hints[1].tone != kittui.StyleWarn || hints[2].stack.name != "wiki" {
		t.Fatalf("hints: %+v", hints)
	}
	if screen := m.render(); !regexp.MustCompile(`photo-album +rollback`).MatchString(screen) {
		t.Errorf("no hint on the screen:\n%s", screen)
	}
	m.snap.status.Engine.Stacks[0].Failure = &control.FailureInfo{Kind: "exited"}
	m.fillStacks()
	if got := groupOf(m.overviewData(), areaDeployment, rankAttention).lines; len(got) != 3 || got[0].word != "container" {
		t.Errorf("a failed container is no hint: %+v", got)
	}
}

func selectKey(t *testing.T, m *Model, key string) {
	t.Helper()
	m.render()
	i := slices.IndexFunc(m.ov.items, func(it ovItem) bool { return it.key == key })
	if i < 0 {
		t.Fatalf("no item %s on the screen", key)
	}
	m.ov.pick(i)
}

func TestEnterOnACardOfTheLoadOpensMonitoring(t *testing.T) {
	m := loadModel(t, wideWidth)
	selectKey(t, m, "card:usage:memory")
	send(m, "enter")
	if m.tabArea() != areaMonitoring || m.sys.page != pageResources {
		t.Fatalf("area %s, page %s", m.tabArea(), m.sys.page)
	}
}

func TestEnterOnACardOpensItsAreaAndEscComesBack(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	selectKey(t, m, "card:unhealthy")
	send(m, "enter")
	if m.area != areaContainers || m.ov.from != areaContainers {
		t.Fatalf("area %s from %s", m.area, m.ov.from)
	}
	send(m, "esc")
	if m.area != areaOverview || m.ov.key != "card:unhealthy" || m.focus() != kittui.ZoneRows {
		t.Fatalf("back in %s on %s", m.area, m.ov.key)
	}
	if m.ov.from != "" {
		t.Errorf("the origin stays: %s", m.ov.from)
	}
}

func TestEscKeepsItsOtherMeaningBeforeItLeadsBack(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	selectKey(t, m, "card:running")
	send(m, "enter", "/", "x")
	send(m, "esc") // clears the search
	if m.area != areaStacks {
		t.Fatalf("the first esc left Stacks for %s", m.area)
	}
	send(m, "esc")
	if m.area != areaOverview {
		t.Fatalf("area %s", m.area)
	}
}

func TestAnotherChangeOfAreaForgetsTheOrigin(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	selectKey(t, m, "card:running")
	send(m, "enter", "go:runs")
	if m.area != areaRuns || m.ov.from != "" {
		t.Fatalf("area %s from %q", m.area, m.ov.from)
	}
	send(m, "esc")
	if m.area != areaRuns || m.focus() != kittui.ZoneSubtabs {
		t.Fatalf("esc went to %s", m.area)
	}
}

func TestEnterOnAHintOrARunOpensTheStackDetail(t *testing.T) {
	for _, key := range []string{"hint:/photo-album", "run:/20261030T140200Z-0000000c"} {
		m := overviewModel(t, i18n.English, wideWidth, overviewRows)
		selectKey(t, m, key)
		send(m, "enter")
		if m.area != areaDetail || m.tabArea() != areaDeployment {
			t.Fatalf("%s: area %s, tab %s", key, m.area, m.tabArea())
		}
		wantStack := map[string]string{"hint:/photo-album": "photo-album", "run:/20261030T140200Z-0000000c": "demo-stack"}[key]
		if got := m.rows[m.chosen].name; got != wantStack {
			t.Errorf("%s: detail of %s", key, got)
		}
		send(m, "esc")
		if m.area != areaOverview || m.ov.key != key {
			t.Errorf("%s: back in %s on %s", key, m.area, m.ov.key)
		}
	}
}

func TestAClickMarksAnItemAndASecondOneOpensIt(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.mouseOn = true
	m.render()
	x, y := cellOf(t, m, "photo-album")
	clickAt(m, x+2, y)
	if m.ov.key != "hint:/photo-album" || m.area != areaOverview {
		t.Fatalf("first click: %s in %s", m.ov.key, m.area)
	}
	clickAt(m, x+2, y)
	if m.area != areaDetail {
		t.Fatalf("second click: area %s", m.area)
	}
	send(m, "esc")
	x, y = cellOf(t, m, "Updates")
	clickAt(m, x, y+1)
	clickAt(m, x, y+1)
	if m.area != areaStacks {
		t.Fatalf("card click: area %s", m.area)
	}
}

func TestServicesNameEachDeployServiceAndRunsPutTheActiveFirst(t *testing.T) {
	m := newTestModel(t, i18n.English, twoEnginesDown(), wideWidth, overviewRows)
	send(m, "go:overview")
	var got []string
	for _, l := range groupOf(m.overviewData(), areaDeployment, rankServices).lines {
		got = append(got, l.label+"="+l.word)
	}
	want := []string{"Deploy service system=reachable", "Deploy service rootless:alice=reachable",
		"Deploy service rootless:bob=unreachable"}
	if !slices.Equal(got, want) {
		t.Errorf("services %v, want %v", got, want)
	}
	m.runData = []runRow{{id: "new", stack: "web"}, {id: "old", stack: "wiki", active: true}}
	if runs := m.overviewRunLines(); len(runs) != 2 || runs[0].key != "run:/old" {
		t.Errorf("runs %+v", runs)
	}
}

func TestAMissingDeployServiceIsAHintAndTheRestStays(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.usageSrc = nil
	m.notSetUp = true
	screen := m.render()
	for _, want := range []string{"Monitoring", "Services", "missing", "Attention", "Recent runs"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q:\n%s", want, screen)
		}
	}
	if hints := groupOf(m.overviewData(), areaDeployment, rankAttention).lines; len(hints) == 0 || hints[0].key != "hint:deploy" {
		t.Errorf("hints: %+v", hints)
	}
	if got := cardValues(m)["running"]; got != "-" {
		t.Errorf("running = %q", got)
	}
}

func TestASmallTerminalDropsSectionsInAFixedOrder(t *testing.T) {
	for _, width := range []int{narrowWidth, wideWidth} {
		m := overviewModel(t, i18n.English, width, overviewRows)
		d := m.overviewData()
		titles := []string{"Monitoring", "Attention", "Host service", "Running", "Services", "Recent runs"} // in the order they are kept
		prev := len(titles)
		for height := 60; height >= 1; height-- {
			block := m.overviewLayout(d, width, height, "")
			if len(block.lines) > height {
				t.Fatalf("%d lines in %d", len(block.lines), height)
			}
			text := strings.Join(block.lines, "\n")
			n := 0
			for n < len(titles) && strings.Contains(text, titles[n]) {
				n++
			}
			for _, later := range titles[n:] {
				if strings.Contains(text, later) {
					t.Fatalf("width %d height %d: %q stays after an earlier section went:\n%s", width, height, later, text)
				}
			}
			if n > prev {
				t.Fatalf("width %d height %d: a section came back", width, height)
			}
			prev = n
			for _, it := range block.items {
				if it.rect.Y+it.rect.Height > len(block.lines) {
					t.Fatalf("item %s lies outside the lines", it.key)
				}
			}
		}
		if prev < 1 {
			t.Errorf("width %d: even the load went", width)
		}
	}
}

func TestTheLoadHasASourceOrSaysItCannotBeRead(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	screen := m.render()
	if !strings.Contains(screen, "cannot be read") || strings.Contains(screen, "Reading the load") {
		t.Fatalf("a model without a source says:\n%s", screen)
	}
}

func goldenOverviewScreens(t *testing.T, prefix string, setup func(*Model)) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, width := range goldenSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := overviewModel(t, lang, width, overviewRows)
				m.ov.usage.cur = ptr(sample())
				if setup != nil {
					setup(m)
				}
				screen := m.render()
				checkScreen(t, screen, width, overviewRows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func ptr[T any](v T) *T { return &v }

// withFindings gives the model an assessment with open findings and no check with root.
func withFindings(m *Model) {
	m.sec.as.read, m.sec.as.rep.CheckedWithRoot = true, false
	m.sec.as.rep.Open.Critical, m.sec.as.rep.Open.Important, m.sec.as.rep.Open.Note = 1, 2, 0
}

func TestGoldenOverviewSecurity(t *testing.T) {
	goldenOverviewScreens(t, "overview.security", withFindings)
}

func TestOverviewSecurityCardsOpenTheAssessment(t *testing.T) {
	for _, key := range []string{"card:sec:critical", "card:sec:note", "sec:root"} {
		m := overviewModel(t, i18n.English, wideWidth, overviewRows)
		withFindings(m)
		selectKey(t, m, key)
		send(m, "enter")
		if m.area != areaSecurity || m.sec.page != secAssess {
			t.Errorf("%s: area %s, page %v", key, m.area, m.sec.page)
		}
	}
}

func TestGoldenOverview(t *testing.T) { goldenOverviewScreens(t, "overview", nil) }

func TestGoldenOverviewWithoutDeployService(t *testing.T) {
	goldenOverviewScreens(t, "overview.nodeploy", func(m *Model) { m.notSetUp = true })
}

func sectionTitles(m *Model, width, height int) []string {
	d := m.overviewData()
	var got []string
	for _, line := range m.overviewLayout(d, width, height, "").lines {
		for _, id := range []kittui.TextID{textAreaHost, textOvAreaMonitoring, textAreaDeployment} {
			if strings.HasPrefix(ansi.Strip(line), "  "+m.text.Lookup(id)+" ─") {
				got = append(got, m.text.Lookup(id))
			}
		}
	}
	return got
}

func TestOverviewShowsASectionPerAreaInTheOrderOfTheAreas(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	if got := sectionTitles(m, wideWidth, overviewRows); !slices.Equal(got, []string{"Host", "Monitoring", "Deployment"}) {
		t.Errorf("sections %v", got)
	}
	m.deploy, m.choice = &fakeDeploy{hidden: true}, AreaInfo{On: false, Chosen: true}
	got := sectionTitles(m, wideWidth, overviewRows)
	if !slices.Equal(got, []string{"Host", "Monitoring"}) {
		t.Errorf("sections without Deployment %v", got)
	}
	screen := m.render()
	for _, gone := range []string{"Deployment", "Deploy service", "Recent runs", "Running"} {
		if strings.Contains(screen, gone) {
			t.Errorf("Deployment is off but the screen has %q:\n%s", gone, screen)
		}
	}
}

func TestEveryItemOfASectionLeadsIntoItsArea(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	d := m.overviewData()
	n := 0
	for _, s := range d.sections {
		for _, g := range s.groups {
			if g.kind == ovRevert || g.kind == ovUsage {
				continue
			}
			lines := g.lines
			for _, c := range g.cards {
				lines = append(lines, ovLine{key: c.key, area: c.area})
			}
			for _, l := range lines {
				n++
				want := s.area
				if l.area == areaInbox {
					want = areaOverview // the lines on proposals lead to the common list of all services
				}
				if got := m.areaOf(l.area); got != want {
					t.Errorf("%s in %s leads into %s", l.key, s.area, got)
				}
			}
		}
	}
	if n < 10 {
		t.Errorf("only %d items checked", n)
	}
}

func TestTheLoadOfMonitoringLeadsNowhere(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	m.ov.usage.cur = ptr(sample())
	for _, it := range m.overviewLayout(m.overviewData(), wideWidth, overviewRows, "").items {
		if strings.Contains(it.key, "usage") || strings.Contains(it.key, "cpu") {
			t.Errorf("the load has an item: %s", it.key)
		}
	}
}
