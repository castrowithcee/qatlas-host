package tui

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/exteditor"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tuitest"

	"github.com/castrowithcee/qatlas-host/internal/datadir"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"github.com/castrowithcee/qatlas-host/internal/userfile"
)

// screenCase opens one screen of the interface on invented data. The screens of tuitest.Check run at the same time
// and press every key they find, also those that delete or send, so everything behind a screen is a fake: the backend,
// the account files, the file trees, the process table and the root hook (none, so nothing runs as root).
type screenCase struct {
	// id is the screen ID of the help, see helpScreenTable. The model must report it in helpScreens once opened.
	id string
	// backend is the service behind the screen; nil takes demoBackend.
	backend func() *fakeBackend
	// open leads the model to the screen; nil takes the keys of the screen ID, which opens an area or a tab.
	open func(t *testing.T, m *Model)
	// window marks a dialog or form over a page, settings the part where theme and language change.
	window, settings bool
}

// screenCases are the screens that run through tuitest.Check.
func screenCases() []screenCase {
	var cases []screenCase
	for _, a := range areas() {
		cases = append(cases, screenCase{id: string(a.ID), window: a.Window, settings: a.Window})
		for _, tab := range a.Tabs {
			cases = append(cases, screenCase{id: string(a.ID) + "/" + string(tab.ID)})
		}
	}
	for _, section := range helpSections {
		c := screenCase{id: string(areaPlatform) + "/" + string(section), window: true, settings: true}
		if section == "general" {
			c.open = pressKeys(toGeneral...)
		}
		if section == sectionHost {
			// The section stands only once a setting of the host was read.
			c.open = func(t *testing.T, m *Model) {
				m.hostProps = demoHistory(t)
				drain(m, m.readFreeSwitch())
				drain(m, m.openSettings(sectionHost))
			}
		}
		cases = append(cases, c)
	}
	cases = append(cases, stateCases()...)
	cases = append(cases, actionDialogCases()...)
	cases = append(cases, changeDialogCases()...)
	cases = append(cases, stackDialogCases()...)
	cases = append(cases, heldCases()...)
	cases = append(cases, systemDialogCases()...)
	cases = append(cases, hostSettingDialogCases()...)
	cases = append(cases, backupDialogCases()...)
	cases = append(cases, guideCases()...)
	cases = append(cases, controlDialogCases()...)
	cases = append(cases, securityDialogCases()...)
	cases = append(cases, setupDialogCases()...)
	cases = append(cases, detailDialogCases()...)
	cases = append(cases, folderDialogCases()...)
	cases = append(cases, moveDialogCases()...)
	cases = append(cases, settingsDialogCases()...)
	cases = append(cases, userDialogCases()...)
	cases = append(cases, groupDialogCases()...)
	cases = append(cases, offerDialogCases()...)
	cases = append(cases, hostDialogCases()...)
	cases = append(cases, watchDialogCases()...)
	cases = append(cases, proposalDialogCases()...)
	cases = append(cases, handoverDialogCases()...)
	cases = append(cases, vpnDialogCases()...)
	cases = append(cases, rolloutDialogCases()...)
	return withWatch(withRoutePage(withRestoreOffer(append(cases, screenCase{id: tuiparts.MessagesScreen, window: true, open: pressKeys("!")}))))
}

// openPlace leads the model to the area or the page the screen ID of a page names.
func openPlace(id string) func(*testing.T, *Model) {
	area, tab, found := splitScreen(id)
	return func(_ *testing.T, m *Model) {
		if !found {
			// An area opens on its first tab.
			for _, a := range areas() {
				if string(a.ID) == area && len(a.Tabs) > 0 {
					tab, found = string(a.Tabs[0].ID), true
				}
			}
		}
		if found || area == string(areaPlatform) {
			send(m, "tab:"+area+"/"+tab)
		} else {
			send(m, "go:"+area)
		}
	}
}

func splitScreen(id string) (area, tab string, found bool) {
	for i, c := range id {
		if c == '/' {
			return id[:i], id[i+1:], true
		}
	}
	return id, "", false
}

// screenModel is the model without the commands of its start: it is loaded before it runs, and the refresh timer
// would only make the check wait.
type screenModel struct{ *Model }

func (screenModel) Init() tea.Cmd { return nil }

// newScreenModel builds a loaded model on b under env, with the mouse on, the clock fixed and every timer recorded
// instead of started. It touches no global state, so models of screens that run at the same time do not meet.
func newScreenModel(t *testing.T, env tuitest.Env, b *fakeBackend) *Model {
	t.Helper()
	cfg := testConfig(env.Language, b, kittui.CharsetUnicode)
	cfg.profile, cfg.mouse = env.ColorProfile(), true
	m, err := newModel(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m.sys.proc = t.TempDir()
	m.makeDirs = func(datadir.Request) (datadir.Result, error) { return datadir.Result{}, nil }
	useDemoSystem(m)
	// Commands as root are built but never run: the hook only records them.
	m.root = (&fakeRoot{root: true, reports: func(argv []string) string {
		if slices.Contains(argv, "journal") {
			return demoJournal
		}
		return "{}"
	}}).hook()
	m.dv.check = (&fakeChecks{}).run
	useTimers(m, &timers{})
	m.Update(tea.WindowSizeMsg{Width: env.Width, Height: env.Height})
	m.Update(m.reload()())
	// Host > Folders and the stack folders browse the invented trees, not the machine.
	fakeHostFolders(m, 1)
	fakeStackFiles(m)
	// Nothing opens an editor on a real private folder.
	m.sys.fold.files.hooks.pick = func(int, *exteditor.Target) (privateDir, error) {
		return privateDir{}, errors.New("no private folder in tests")
	}
	m.setZone(kittui.ZoneRows)
	return m
}

// openModel is a model led to the screen of c and drawn.
func (c screenCase) openModel(tt *testing.T, env tuitest.Env) *Model {
	tt.Helper()
	backend := c.backend
	if backend == nil {
		backend = demoBackend
	}
	m := newScreenModel(tt, env, backend())
	m.render()
	undrawn.Store(m, true)
	defer undrawn.Delete(m)
	if c.open != nil {
		c.open(tt, m)
	} else {
		openPlace(c.id)(tt, m)
	}
	// A question that follows the key of yes takes that key only after a pause.
	pause(m)
	m.render()
	if !slices.Contains(m.helpScreens(), c.id) {
		tt.Fatalf("%s: the model shows %v, not this screen", env, m.helpScreens())
	}
	return m
}

// open is the program on the screen of c, as tuitest.Screen.Open wants it.
func (c screenCase) openIn(t testing.TB, env tuitest.Env) *tuitest.Program {
	// Check hands out the *testing.T of the subtest, which the test helpers of this package ask for.
	tt := t.(*testing.T)
	tt.Helper()
	m := c.openModel(tt, env)
	return tuitest.Start(t, screenModel{m}, env, tuitest.Options{
		Mouse: func(m tea.Model) *kittui.MouseMap { return m.(*Model).mouseMap },
		Keys:  func(m tea.Model) *kittui.Keymap { return m.(*Model).pageKeys() },
		Hints: func(m tea.Model) []kittui.Hint { return m.(*Model).shownHints() },
		Input: func(m tea.Model) kittui.InputFocus { return m.(*Model).input() },
		Overview: func(tm tea.Model) *kittui.ActionOverview {
			m := tm.(*Model)
			if over, ok := m.paneTop().(*kittui.ActionOverview); ok {
				return over
			}
			return m.actionOv
		},
		State: screenState,
		Look:  func(m tea.Model) string { return m.(*Model).theme + " " + string(m.(*Model).lang) },
		// The timers are recorded, so none sends a message; the refresh of the model never starts.
		Ticks: func(msg tea.Msg) bool { _, tick := msg.(tickMsg); return tick },
	})
}

// screenState is the view and, under an open form, its values and focus: at the smallest size a form does not fit, so
// a key that changes it leaves no mark on the screen, and a program that took such a key is not the untouched one.
// The highlight under the pointer is left out: a click leaves it behind and a key does not.
func screenState(tm tea.Model) string {
	m := tm.(*Model)
	state := m.render()
	if v := m.set.pane.view; m.set.pane.open {
		state += fmt.Sprint(v.Values(), v.Focused(), v.Section())
	}
	if m.formShown() {
		f := m.set.form
		state += fmt.Sprint(f.form.Values(), f.form.Focused(), f.editor != nil)
		for _, id := range slices.Sorted(maps.Keys(f.lists)) {
			state += f.lists[id].summary()
		}
	}
	return state
}

// shownHints are the hints of what the person sees: of the part on top, else of the footer.
func (m *Model) shownHints() []kittui.Hint {
	switch {
	case m.cmdline != nil:
		return m.cmdline.Hints()
	case m.helpOpen:
		return m.helpPart().Hints()
	case m.msgs.window != nil:
		return m.msgs.window.Hints()
	case m.modal != nil && !m.modal.sheet():
		return m.modal.dialog.Hints()
	}
	if m.paneOnTop() {
		return m.paneTop().(interface{ Hints() []kittui.Hint }).Hints()
	}
	return append(m.footer(), m.helpHint())
}

// screenRunSetup replaces what the interface writes or draws at random for the whole run of the screens: the files it
// saves, the folder of the profiles, the key of a new backup target and the archive the import reads.
func screenRunSetup(t *testing.T) {
	t.Helper()
	// The check types into path inputs and confirms: a relative path lands in a temporary folder, never in the repo.
	t.Chdir(t.TempDir())
	saveDiagnoseTo(t, nil)
	saveLog := saveLogFile
	saveLogFile = func(name string, _ []byte) (string, error) { return "/home/demo/qhost/" + name, nil }
	profiles := profilesDir
	noProfiles := t.TempDir()
	profilesDir = func() string { return noProfiles }
	operator := profileOperator
	profileOperator = func() (userfile.Person, error) { return userfile.Person{Home: "/home/demo"}, nil }
	newKey := newBackupKey
	newBackupKey = func() (string, error) { return placeholderBackupKey, nil }
	screenArchive = testArchive(t, "etc/hosts", "srv/app/a")
	screenEditor = fakeEditor(t, "demo-edit")
	passphrase := newStackPassphrase
	newStackPassphrase = func() (string, error) { return exportPassphrase, nil }
	password := newFilePassword
	newFilePassword = func() (string, error) { return fsFilePassword, nil }
	t.Cleanup(func() {
		saveLogFile, profilesDir, newBackupKey, newFilePassword, newStackPassphrase = saveLog, profiles, newKey, password, passphrase
		profileOperator = operator
	})
}

// screenLanguages are the languages of TestScreens by the name of their subtest, which is a part of scripts/test-part.
var screenLanguages = map[string]i18n.Lang{"english": i18n.English, "german": i18n.German}

// TestScreens checks every screen in each language on its own, so that CI can run the languages side by side.
func TestScreens(t *testing.T) {
	// One run opens every screen hundreds of times and fails when two openings differ, so repeating it only adds
	// minutes; the single run of the whole suite checks it.
	if flag.Lookup("test.count").Value.String() != "1" {
		t.Skip("the screens are checked by a single run, not by a repeated one")
	}
	screenRunSetup(t)
	var screens []tuitest.Screen
	for _, c := range screenCases() {
		screens = append(screens, tuitest.Screen{ID: c.id, Open: c.openIn, Window: c.window, Settings: c.settings})
	}
	for name, lang := range screenLanguages {
		t.Run(name, func(t *testing.T) {
			tuitest.Check(t, tuitest.App{
				Width: minWidth, Height: minHeight, Languages: []i18n.Lang{lang}, Catalogs: catalog(),
				Screens: screens, Deviations: screenDeviations, Exceptions: screenExceptions,
			})
		})
	}
}

func TestEveryLanguageOfTheScreensIsAPart(t *testing.T) {
	script, err := os.ReadFile("../../scripts/test-part")
	if err != nil {
		t.Fatal(err)
	}
	for name := range screenLanguages {
		if part := "tui-" + name; !slices.Contains(strings.Fields(string(script)), part+")") {
			t.Errorf("scripts/test-part has no part %s", part)
		}
	}
}

// TestEveryHelpScreenIsChecked holds the screens of the help against the screens of TestScreens: every ID has a case
// or a reason in notScreens, and notScreens names nothing that is checked or no screen. A new dialog or form needs a
// screenCase with its ID.
func TestEveryHelpScreenIsChecked(t *testing.T) {
	table := helpScreenTable()
	checked := map[string]bool{}
	for _, c := range screenCases() {
		if checked[c.id] {
			t.Errorf("screenCases opens %q twice", c.id)
		}
		checked[c.id] = true
		if !slices.Contains(table, c.id) {
			t.Errorf("screenCases opens %q, which is no screen of the help", c.id)
		}
	}
	checkNotScreens(t, table, checked)
	for _, id := range table {
		_, not := notScreens[id]
		if !checked[id] && !not {
			t.Errorf("screen %q is in neither screenCases nor notScreens: add a case that opens it", id)
		}
	}
}

// checkNotScreens holds notScreens to the table of the help: each has a reason, is no checked screen and is a screen
// of the table.
func checkNotScreens(t *testing.T, table []string, checked map[string]bool) {
	t.Helper()
	for id, reason := range notScreens {
		switch {
		case reason == "":
			t.Errorf("notScreens lists %q without a reason", id)
		case checked[id]:
			t.Errorf("notScreens lists %q, which screenCases checks too", id)
		case !slices.Contains(table, id):
			t.Errorf("notScreens lists %q, which is no screen of the help; remove it", id)
		}
	}
}
