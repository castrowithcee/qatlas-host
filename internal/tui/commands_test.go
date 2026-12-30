package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

type commandState struct {
	name    string
	backend func() *fakeBackend
	keys    []string
	// text is set where a text field has the keys, so the colon is typed there.
	text bool
}

// commandStates are the views the commands are tried in: every area, its pages, the lists and the opened
// parts, a log and a form.
func commandStates() []commandState {
	states := []commandState{
		{"stacks", foldersBackend, []string{"down"}, false}, {"stack folder", foldersBackend, []string{"end"}, false},
		{"detail", detailGrantBackend, []string{"down", "enter"}, false}, {"detail form", detailGrantBackend, []string{"down", "enter", "b"}, false},
		{"detail text field", detailGrantBackend, []string{"down", "enter", "n"}, true},
		{"runs", svcBackend, []string{"go:runs"}, false}, {"run log", svcBackend, []string{"go:runs", "enter"}, false},
		{"service log", svcBackend, []string{"go:runs", "l"}, false},
		{"containers", containersBackend, []string{"go:containers"}, false}, {"container", containersBackend, []string{"go:containers", "enter"}, false},
		{"container log", clogBackend, []string{"go:containers", "l"}, false},
		{"proposals", proposalBackend, []string{"go:proposals"}, false}, {"proposal", proposalBackend, []string{"go:proposals", "enter"}, false},
	}
	// The sidebar has the focus.
	states = append(states, commandState{"stacks sidebar", foldersBackend, []string{"tab"}, false},
		commandState{"runs sidebar", svcBackend, []string{"go:runs", "esc"}, false},
		commandState{"system sidebar", demoBackend, []string{"go:system", "esc"}, false},
		commandState{"settings sidebar", settingsBackend, []string{"tab:deployment/credentials"}, false},
		commandState{"host channels", settingsBackend, []string{"go:settings", "esc", "tab"}, false})
	for _, page := range []int{1, 2} {
		keys := append([]string{"go:system", "esc"}, slices.Repeat([]string{"next"}, page)...)
		states = append(states, commandState{"page system/" + string(rune('0'+page)), demoBackend, append(keys, "tab"), false})
	}
	// The file browser of Host > Folders and the preview of a text file, over the invented tree.
	browser := []string{"go:system", "esc", "next", "next", "tab"}
	preview := slices.Clone(browser)
	for _, name := range []string{"etc", "demo-app", "app.yaml"} {
		preview = append(append(append(preview, "/"), typed(name)...), "enter", "enter")
	}
	states = append(states, commandState{"file browser", demoBackend, browser, false},
		commandState{"file preview", demoBackend, preview, false})
	// The browser over a stack folder and the masked preview of its secrets.env, over the invented stack folder.
	secrets := []string{"up", "I"}
	for _, name := range []string{"demo-stack", "secrets.env"} {
		secrets = append(append(append(secrets, "/"), typed(name)...), "enter", "enter")
	}
	// The changes of a stack folder and the diff of one of its files.
	return append(states, commandState{"stack file browser", stackFilesBackend, []string{"up", "I"}, false},
		commandState{"stack secrets preview", stackFilesBackend, secrets, false},
		commandState{"stack changes", changesBackend, []string{"up", "N"}, false},
		commandState{"stack diff", changesBackend, []string{"up", "N", "enter"}, false})
}

// release drops the timer record the test models keep in a global map, which would hold every model of the
// matrix until the end of the run.
func release(ms ...*Model) {
	for _, m := range ms {
		delete(timersOf, m)
	}
}

func commandModel(t *testing.T, lang i18n.Lang, st commandState) *Model {
	t.Helper()
	m := newTestModel(t, lang, st.backend(), wideWidth, 30)
	// Host > Folders and the stack folders browse the invented trees, not the machine.
	fakeHostFolders(m, 1)
	fakeStackFiles(m)
	if st.name == "stack diff" {
		// As root the diff shows without a question.
		m.euid = func() int { return 0 }
	}
	send(m, st.keys...)
	return m
}

// rendered is the screen without the toast, which a refused key sets.
func rendered(m *Model) string {
	m.msgs.Drop()
	return m.render()
}

// runCommand types the name of a command into the search that ":" opens and runs it.
func runCommand(m *Model, name string) {
	for _, k := range append(append([]string{":"}, strings.Split(name, "")...), "enter") {
		_, cmd := m.Update(keyMsg(k))
		drain(m, cmd)
	}
	m.render()
}

func TestColonAndMenuKeyOpenTheSearchInEveryView(t *testing.T) {
	for _, st := range commandStates() {
		for _, key := range []string{":", "m"} {
			m := commandModel(t, i18n.English, st)
			send(m, key)
			if open := m.actionOv != nil; open == st.text {
				t.Errorf("%s: %q opened the search %v, text field has the keys %v", st.name, key, open, st.text)
			}
			if st.text {
				continue
			}
			send(m, "esc")
			if m.helpOpen {
				t.Errorf("%s: esc left the search open", st.name)
			}
			release(m)
		}
	}
}

// k, ":" and "m" show the same screen, and no command is listed before text is typed.
func TestTheThreeKeysShowTheSameOverview(t *testing.T) {
	for name, lang := range goldenLangs {
		var screens []string
		for _, key := range []string{"k", ":", "m"} {
			m := newTestModel(t, lang, demoBackend(), wideWidth, 60)
			send(m, key)
			if m.actionOv == nil || toldFailure(m) != "" {
				t.Fatalf("%s: %q opens no overview: %q", name, key, toldFailure(m))
			}
			screens = append(screens, rendered(m))
		}
		if screens[0] != screens[1] || screens[0] != screens[2] {
			t.Errorf("%s: the screens differ:\n%s\n%s\n%s", name, screens[0], screens[1], screens[2])
		}
		for _, row := range []string{" go host", " do doctor"} {
			if strings.Contains(screens[0], row) {
				t.Errorf("%s: %q is listed without typed text:\n%s", name, row, screens[0])
			}
		}
	}
}

// Under a question the search keys do nothing, and the overview k opens there holds no command.
func TestAQuestionHasNoSearchForCommands(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	runCommand(m, "update")
	send(m, ":", "m")
	if m.helpOpen || m.modal == nil {
		t.Fatalf("the question was left:\n%s", m.render())
	}
	send(m, "k")
	send(m, typed("deployment runs")...)
	if strings.Contains(m.render(), "go deployment runs") {
		t.Fatalf("a command is found under a question:\n%s", m.render())
	}
}

// A command runs through the key of its action: the screen after the command is the screen after the key. Where
// the view does not offer the action, its key changes nothing but the toast.
func TestCommandsActWhereTheirKeyActs(t *testing.T) {
	saveInto(t)
	saveDiagnoseTo(t, nil)
	for _, st := range commandStates() {
		if st.text {
			continue
		}
		probe := commandModel(t, i18n.English, st)
		commands := probe.commands()
		places := len(probe.shownAreas()) + len(subTabs(probe)) + shownSections(t, probe)
		release(probe)
		if len(commands) != places+len(commandRows)+1 { // the usage command has no key
			t.Fatalf("%s: %d commands listed", st.name, len(commands))
		}
		// A key that changes nothing leaves the model as it was, so the next key tries the same screen.
		var byKey *Model
		for _, c := range commands {
			if c.Area != "" || slices.Contains([]kittui.ActionID{actDoctor, kittui.ActionUsage}, c.Action) {
				continue // the doctor has no key; TestDoctorCommandOpensTheFindingsInEveryArea runs it
			}
			ok, reason := c.Available(kittui.Context{})
			if byKey == nil {
				byKey = commandModel(t, i18n.English, st)
			}
			before := rendered(byKey)
			key, found := byKey.keyOf(c.Action)
			if !found {
				if ok {
					t.Errorf("%s: %q is available but its action has no key here", st.name, c.Name)
				}
				continue
			}
			send(byKey, key.String())
			if !ok {
				if reason == "" {
					t.Errorf("%s: %q is unavailable without a reason", st.name, c.Name)
				}
				if rendered(byKey) != before {
					t.Errorf("%s: %q is unavailable, but its key acts:\n%s", st.name, c.Name, byKey.render())
					release(byKey)
					byKey = nil
				}
				continue
			}
			byLine := commandModel(t, i18n.English, st)
			runCommand(byLine, c.Name)
			if byLine.helpOpen || rendered(byLine) != rendered(byKey) {
				t.Errorf("%s: %q differs from its key:\n%s\nkey:\n%s", st.name, c.Name, rendered(byLine), rendered(byKey))
			}
			release(byKey, byLine)
			byKey = nil
		}
		release(byKey)
	}
}

func shownSections(t *testing.T, m *Model) int {
	t.Helper()
	sections, err := m.paneSections()
	if err != nil {
		t.Fatal(err)
	}
	return len(sections)
}

// An area opens as its tab does, and the search is closed for the screen it opens.
func TestAreaCommandOpensTheArea(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	runCommand(m, "deployment runs")
	if m.helpOpen || m.area != areaRuns {
		t.Fatalf("area %s, search open %v", m.area, m.helpOpen)
	}
	runCommand(m, "host")
	if m.area != areaSystem {
		t.Fatalf("area %s", m.area)
	}
	// An area opens on the page it showed last.
	runCommand(m, "deployment")
	if m.area != areaRuns {
		t.Fatalf("area %s", m.area)
	}
}

// Where the view does not offer an action, the search stays open and says where to go.
func TestUnavailableCommandNamesTheNextStep(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	runCommand(m, "rollback")
	if !m.helpOpen || !strings.Contains(m.render(), "rollback: open Deployment > Runs first") {
		t.Fatalf("no refusal:\n%s", m.render())
	}
	send(m, "esc")
	runCommand(m, "approve")
	send(m, "esc")
	m = newTestModel(t, i18n.German, demoBackend(), wideWidth, 30)
	runCommand(m, "zurücksetzen")
	if !strings.Contains(m.render(), "zurücksetzen: öffne zuerst Deployment > Läufe") {
		t.Fatalf("no German refusal:\n%s", m.render())
	}
}

// The search of Credentials and Notifications opens by its key exactly where the commands offer it: not in an
// empty list, but in a filled one and in one whose filter finds nothing.
func TestSearchCommandAndKeyAgree(t *testing.T) {
	for name, page := range map[string][]string{"credentials": toCreds, "notifications": toNotify} {
		for _, st := range []struct {
			name string
			keys []string
			want bool
		}{
			{"empty", nil, false}, {"filled", nil, true},
			{"no match while typing", []string{"/", "z", "z", "z"}, true}, {"no match", []string{"/", "z", "z", "z", "enter"}, true},
		} {
			t.Run(name+" "+st.name, func(t *testing.T) {
				b := settingsBackend()
				if !st.want {
					b.creds, b.notify = nil, nil
				}
				m := newSettingsModel(t, b)
				send(m, seq(page, st.keys)...)
				offered, _ := m.commandAvailable(actSearch, "")(kittui.Context{})
				if offered != st.want {
					t.Errorf("the commands offer the search: %v, want %v", offered, st.want)
				}
				send(m, "/")
				if got := m.set.activeList().Searching(); got != st.want {
					t.Errorf("the key opens the search: %v, want %v", got, st.want)
				}
			})
		}
	}
}

// A command that asks, asks as its key does, and n answers it.
func TestCommandAsksAsItsKeyDoes(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	runCommand(m, "update")
	if m.modal == nil {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "n")
	if m.modal != nil {
		t.Fatal("n did not answer the question")
	}
}

// Typing in the overview finds commands, places and actions.
func TestGoldenSearch(t *testing.T) {
	goldenScreens(t, "search", goldenRows, demoBackend, ":", "r", "e", "s")
}

// subTabs are the pages of the areas that are shown; the area Network is hidden in a model without a source of the hub.
func subTabs(m *Model) (tabs []kittui.Tab) {
	for _, a := range m.shownAreas() {
		tabs = append(tabs, a.Tabs...)
	}
	return tabs
}

// Every command carries a kind, and the bare name, the go prefix and the do prefix find it as the kind says.
func TestCommandsCarryAKindAndThePrefixFilters(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 30)
	for _, c := range m.commands() {
		if c.Kind != kittui.CommandGo && c.Kind != kittui.CommandDo {
			t.Errorf("%q has kind %q", c.Name, c.Kind)
		}
	}
	for _, tc := range []struct {
		typed, want string
		found       bool
	}{
		{"update stacks", "update stacks", true}, {"do update stacks", "update stacks", true},
		{"go update stacks", "update stacks", false}, {"go deployment runs", "deployment runs", true}, {"do deployment runs", "deployment runs", false},
		{"go doctor", "doctor", true}, {"do wrap lines", "wrap lines", true}, {"go wrap lines", "wrap lines", false},
	} {
		send(m, ":")
		send(m, typed(tc.typed)...)
		kind := kittui.CommandDo
		if i := slices.IndexFunc(m.commands(), func(c kittui.Command) bool { return c.Name == tc.want }); i >= 0 {
			kind = m.commands()[i].Kind
		}
		row := string(kind) + " " + tc.want
		// The filter line shows the typed text itself.
		found := strings.Count(m.render(), row) > strings.Count(tc.typed, row)
		if found != tc.found {
			t.Errorf("%q finds %q: %v, want %v:\n%s", tc.typed, tc.want, found, tc.found, m.render())
		}
		send(m, "esc")
	}
}

// Every page has a go command that opens it from each area and from the detail of a stack.
func TestSubTabCommandsOpenThePage(t *testing.T) {
	en := newTestModel(t, i18n.English, detailGrantBackend(), wideWidth, 30)
	for _, from := range areaIDs(en) {
		openEveryTab(t, en, string(from), func() { drain(en, en.enterArea(from)) })
	}
	openEveryTab(t, en, "detail", func() {
		drain(en, en.enterArea(areaOverview))
		drain(en, en.enter(areaStacks))
		send(en, "home", "down", "enter")
		if en.area != areaDetail {
			t.Fatalf("the detail did not open: area %s", en.area)
		}
	})
	de := newTestModel(t, i18n.German, detailGrantBackend(), wideWidth, 30)
	openEveryTab(t, de, "overview", func() { drain(de, de.enterArea(areaOverview)) })
	release(en, de)
}

// openEveryTab runs the command of every page of the shown areas, each after start has shown the place to leave.
func openEveryTab(t *testing.T, m *Model, from string, start func()) {
	t.Helper()
	for _, c := range tabCommands(m) {
		m.modal = nil
		if start(); m.set.pane.open {
			m.closePane()
		}
		m.modal = nil // a page that only root can read says so when it is shown, as there is no sudo here
		runCommand(m, c.Name)
		if c.Area == areaPlatform {
			if got := m.set.pane.view.Section(); !m.set.pane.open || string(got) != string(c.Tab) {
				t.Fatalf("%s from %s opens the settings at %q", c.Name, from, got)
			}
			m.closePane()
			continue
		}
		if m.helpOpen || m.tabArea() != c.Area || m.activeTab() != c.Tab {
			t.Fatalf("%s from %s: search open %v, shows %s %s", c.Name, from, m.helpOpen, m.tabArea(), m.activeTab())
		}
	}
}

// tabCommands are the commands of the pages, one for every page of the shown areas.
func tabCommands(m *Model) []kittui.Command {
	var out []kittui.Command
	for _, c := range m.commands() {
		if c.Tab != "" && c.Kind == kittui.CommandGo {
			out = append(out, c)
		}
	}
	return out
}

// A form with input asks before a command leaves it, as a change of the area does.
func TestSubTabCommandAsksBeforeItDropsAForm(t *testing.T) {
	m := newTestModel(t, i18n.English, hookBackend(hookRunning)(), wideWidth, 30)
	send(m, toHooks...)
	send(m, "e", "9")
	if m.set.form == nil || !m.set.form.form.Changed() {
		t.Fatalf("the form holds no input:\n%s", m.render())
	}
	drain(m, m.runCommand(kittui.Command{Area: areaHost, Tab: kittui.TabID(pageUsers)}))
	if m.modal == nil || m.area != areaSettings {
		t.Fatalf("the input was dropped without a question: area %s", m.area)
	}
	send(m, "y")
	if m.area != areaSystem {
		t.Errorf("area %s after the answer", m.area)
	}
}

func TestShowBansOnlyOpens(t *testing.T) {
	if k := commandKind(actShowBans); k != kittui.CommandGo {
		t.Errorf("show bans is %v", k)
	}
}

// No command opens a main point of the sidebar that no longer exists: a page is named after its area.
func TestNoCommandNamesAFormerMainPoint(t *testing.T) {
	former := []string{"stacks", "runs", "läufe", "containers", "container", "proposals", "vorschläge", "system"}
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 30)
		for _, c := range m.commands() {
			if c.Kind != kittui.CommandGo || c.Area == "" {
				continue
			}
			if first, _, _ := strings.Cut(c.Name, " "); slices.Contains(former, first) {
				t.Errorf("%q names a former main point", c.Name)
			}
		}
	}
}

// Every main point is found by its name in both languages, and the settings open as a window.
func TestEveryAreaIsFoundByName(t *testing.T) {
	for name, lang := range goldenLangs {
		m := newTestModel(t, lang, demoBackend(), wideWidth, 30)
		for _, a := range m.shownAreas() {
			title := strings.ToLower(m.text.Lookup(a.Title))
			runCommand(m, title)
			if a.Window {
				if !m.set.pane.open {
					t.Errorf("%s: %q opens no settings:\n%s", name, title, m.render())
				}
				m.closePane()
				continue
			}
			if m.tabArea() != a.ID {
				t.Errorf("%s: %q leads to %s", name, title, m.tabArea())
			}
			m.modal = nil // a page only root can read says so
		}
	}
}

// A click on a command of the search shows its page and leaves the focus on the sidebar.
func TestAClickOnAFoundCommandShowsItsPage(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, goldenRows)
	m.mouseOn = true
	send(m, "m")
	send(m, typed("control stations")...)
	x, y := cellOf(t, m, "go host control")
	clickAt(m, x, y)
	if m.helpOpen || m.area != areaSystem || m.sys.page != pageStations {
		t.Fatalf("search open %v, area %s:\n%s", m.helpOpen, m.area, m.render())
	}
	wantZone(t, m, kittui.ZoneSidebar)
}
