package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// toAreasPage opens the Areas tab of Settings.
func toAreasPage(t *testing.T, m *Model) {
	t.Helper()
	m.enter(areaSettings)
	m.selectTab(kittui.TabID(pageAreas))
	if m.set.page != pageAreas {
		t.Fatalf("page %q", m.set.page)
	}
}

func areaIDs(m *Model) []kittui.AreaID {
	var ids []kittui.AreaID
	for _, a := range m.shownAreas() {
		ids = append(ids, a.ID)
	}
	return ids
}

func TestHiddenDeploymentTakesItsScreensOutAndTouchesNothing(t *testing.T) {
	d := instanceDeploy()
	d.hidden = true
	m, b := deployModel(t, i18n.English, d, 1000, wideWidth, goldenRows, true)
	if m.area != areaOverview {
		t.Fatalf("the interface starts on the hidden area %q", m.area)
	}
	want := []kittui.AreaID{areaOverview, areaSettings, areaProposals, areaSystem}
	if got := areaIDs(m); !slices.Equal(got, want) {
		t.Fatalf("areas %v, want %v", got, want)
	}
	for _, page := range deployPages {
		if !m.pageHidden(page) {
			t.Errorf("the page %s is shown", page)
		}
	}
	// The digit keys follow the areas that are shown.
	send(m, "2")
	if m.area != areaSettings {
		t.Fatalf("key 2 opens %q", m.area)
	}
	screen := m.render()
	for _, hidden := range []string{"Stacks", "Runs", "Containers", "Credentials", "Webhooks", "Backups"} {
		if strings.Contains(screen, hidden) {
			t.Errorf("the screen shows %q:\n%s", hidden, screen)
		}
	}
	m.enter(areaOverview)
	contains(t, m, "Deploy service", "hidden, see Settings")
	if strings.Contains(m.render(), "Running") || strings.Contains(m.render(), "Stopped") {
		t.Fatalf("the overview shows the stack counts:\n%s", m.render())
	}
	if d.ran != 0 || len(d.areaWrites) != 0 {
		t.Fatalf("the choice changed something: ran %d, writes %v", d.ran, d.areaWrites)
	}
	if got := b.actions(); len(got) != 0 {
		t.Fatalf("the service was called: %v", got)
	}
}

func TestShownDeploymentKeepsEveryScreen(t *testing.T) {
	m, _ := deployModel(t, i18n.English, instanceDeploy(), 1000, wideWidth, goldenRows, true)
	if got := areaIDs(m); len(got) != len(areas()) {
		t.Fatalf("areas %v", got)
	}
	if m.pageHidden(pageBackups) {
		t.Fatal("a page is hidden")
	}
}

func TestHidingAsRootAsksNamesTheRunningServiceAndWritesOnlyTheChoice(t *testing.T) {
	d := instanceDeploy()
	d.installed = true
	m, b := deployModel(t, i18n.English, d, 0, wideWidth, goldenRows, true)
	toAreasPage(t, m)
	send(m, "e")
	contains(t, m, "Hide Deployment?", "keeps running and keeps deploying on its schedule", "nothing is stopped or removed")
	if len(d.areaWrites) != 0 {
		t.Fatal("written before the answer")
	}
	send(m, "y")
	if !slices.Equal(d.areaWrites, []bool{false}) || d.ran != 0 || len(b.actions()) != 0 {
		t.Fatalf("writes %v, setups %d, calls %v", d.areaWrites, d.ran, b.actions())
	}
	if m.deployShown() || slices.Contains(areaIDs(m), areaStacks) {
		t.Fatal("Deployment is still shown")
	}
	contains(t, m, "Deployment is hidden.")
}

func TestHidingWithoutRootRunsTheCommandThroughSudoAfterY(t *testing.T) {
	d := instanceDeploy()
	m, _ := deployModel(t, i18n.English, d, 1000, wideWidth, goldenRows, true)
	f := &fakeRoot{report: `{"deploy":"off","deploy_source":"file"}`}
	m.root = f.hook()
	toAreasPage(t, m)
	send(m, "e")
	args := []string{"area", "off", "deploy", "--output", "json"}
	showsCommand(t, m, args)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], args) {
		t.Fatalf("commands %v", got)
	}
	if len(d.areaWrites) != 0 {
		t.Fatal("the choice was written without sudo")
	}
}

func TestShowingWithoutAServiceLeadsIntoTheSetup(t *testing.T) {
	d := newFakeDeploy()
	d.hidden = true
	m, _ := deployModel(t, i18n.English, d, 0, wideWidth, goldenRows, false)
	toAreasPage(t, m)
	send(m, "e")
	contains(t, m, "Show Deployment?", "No deploy service is set up yet")
	send(m, "y")
	if !slices.Equal(d.areaWrites, []bool{true}) {
		t.Fatalf("writes %v", d.areaWrites)
	}
	contains(t, m, "Which deploy service do you want to set up?")
	if d.ran != 0 {
		t.Fatal("the setup ran without its own question")
	}
}

func TestShowingWithAServiceOnlyShows(t *testing.T) {
	d := instanceDeploy()
	d.installed, d.hidden = true, true
	m, _ := deployModel(t, i18n.English, d, 0, wideWidth, goldenRows, true)
	toAreasPage(t, m)
	send(m, "e", "y")
	if !slices.Equal(d.areaWrites, []bool{true}) || d.ran != 0 || !m.deployShown() {
		t.Fatalf("writes %v, setups %d", d.areaWrites, d.ran)
	}
	contains(t, m, "Deployment is shown.")
}

func TestAreasPageWithAnUnusableFileOffersNoSwitch(t *testing.T) {
	d := instanceDeploy()
	d.areaProblem = "the purpose areas file cannot be used: /etc/qhost/areas.json is malformed"
	m, _ := deployModel(t, i18n.English, d, 0, wideWidth, goldenRows, true)
	toAreasPage(t, m)
	contains(t, m, "file not usable", "is malformed")
	send(m, "e")
	if m.modal != nil || len(d.areaWrites) != 0 {
		t.Fatalf("the key opened a question or wrote: %v", d.areaWrites)
	}
}

// The goldens of the choice: the overview of a host with Deployment hidden, and the page that switches it.
func TestGoldenAreas(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, wh := range setupSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				d := instanceDeploy()
				d.hidden = true
				m, _ := deployModel(t, lang, d, 1000, wh[0], wh[1], true)
				overview := m.render()
				checkScreen(t, overview, wh[0], wh[1])
				checkGolden(t, "area.hidden.overview."+name+"."+size+".golden", overview+"\n")
				toAreasPage(t, m)
				page := m.render()
				checkScreen(t, page, wh[0], wh[1])
				checkGolden(t, "area.page."+name+"."+size+".golden", page+"\n")
			})
		}
	}
}

func TestDigitKeysAreBoundForTheAreasThatAreShown(t *testing.T) {
	d := instanceDeploy()
	d.installed = true
	m, _ := deployModel(t, i18n.English, d, 0, wideWidth, goldenRows, true)
	m.enter(areaOverview)
	contains(t, m, "1-7 area")
	toAreasPage(t, m)
	send(m, "e", "y")
	m.enter(areaOverview)
	contains(t, m, "1-4 area")
	if strings.Contains(m.render(), "1-7 area") {
		t.Fatalf("the footer still names seven areas:\n%s", m.render())
	}
	if got := m.keys.Keys(actArea); !slices.Equal(got, areaKeys[:4]) {
		t.Fatalf("keys of the areas %v", got)
	}
	send(m, "5")
	if m.area != areaOverview {
		t.Fatalf("key 5 opened %q", m.area)
	}
	toAreasPage(t, m)
	send(m, "e", "y")
	if got := m.keys.Keys(actArea); !slices.Equal(got, areaKeys) {
		t.Fatalf("keys of the areas after showing %v", got)
	}
}

func TestHiddenDeploymentShowsNoRunInTheHeader(t *testing.T) {
	shown, _ := deployModel(t, i18n.English, instanceDeploy(), 1000, wideWidth, goldenRows, true)
	contains(t, shown, "Run web-shop")
	d := instanceDeploy()
	d.hidden = true
	m, _ := deployModel(t, i18n.English, d, 1000, wideWidth, goldenRows, true)
	if strings.Contains(m.render(), "web-shop") || len(m.workItems()) != 0 {
		t.Fatalf("the header lists work of Deployment: %v\n%s", m.workItems(), m.render())
	}
}
