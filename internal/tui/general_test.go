package tui

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// toGeneralField moves the focus of the General form down to the field id.
func toGeneralField(t *testing.T, m *Model, id kittui.FieldID) {
	t.Helper()
	for range 30 {
		if m.set.form.form.Focused() == id {
			return
		}
		send(m, "down")
	}
	t.Fatalf("the General form has no field %q", id)
}

// savedPrefs records what the page saved and answers with err.
type savedPrefs struct {
	calls []uiprefs.Prefs
	err   error
}

func (s *savedPrefs) save(p uiprefs.Prefs) error {
	s.calls = append(s.calls, p)
	return s.err
}

// generalModel is a model with saved preferences that are not all the default.
func generalModel(t *testing.T, s *savedPrefs) *Model {
	t.Helper()
	m := newSettingsModel(t, settingsBackend())
	m.prefs = uiprefs.Prefs{Theme: kittui.ThemeTerminal, Start: string(areaHost), Icons: uiprefs.IconsNerdFont,
		Language: uiprefs.LanguageEnglish, Navigation: uiprefs.NavigationSidebar, FooterRows: 2, MouseEnabled: true}
	m.mouseOn = true
	if s != nil {
		m.savePrefs = s.save
	}
	return m
}

// The fields in focus order; a choice changes through its list and takes effect at once.
var toLanguage = keys("down")

func TestGeneralPageIsFirstAndShowsTheLoadedValues(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	m.prefs.MouseEnabled = false
	send(m, "go:settings")
	if m.set.page != pageGeneral {
		t.Fatalf("the first page is %q", m.set.page)
	}
	contains(t, m, "General", "Appearance", "Start and controls", "Updates and sudo", "theme", "language", "terminal", "English",
		"Interface colors.")
	toGeneralField(t, m, uiprefs.FieldMouse)
	contains(t, m, "start view", "mouse", "off", "Clicks and the wheel in the program.")
}

func TestGeneralSaveWritesTheChosenValuesAndKeepsTheRest(t *testing.T) {
	s := &savedPrefs{}
	m := generalModel(t, s)
	old := m.prefs
	themes := m.themes.Names()
	send(m, toGeneral...)
	send(m, "pick:next", "esc") // theme, whose list stays open
	send(m, toLanguage...)      // language
	send(m, "pick:next")        // deutsch
	toGeneralField(t, m, uiprefs.FieldMouse)
	send(m, "pick:next") // off
	if len(s.calls) != 3 {
		t.Fatalf("%d saves", len(s.calls))
	}
	got := s.calls[2]
	want := old
	want.Theme = themes[(slices.Index(themes, old.Theme)+1)%len(themes)]
	want.Language, want.MouseEnabled = uiprefs.LanguageGerman, false
	if got.Theme != want.Theme || got.Start != want.Start || got.Icons != want.Icons || got.Language != want.Language ||
		got.MouseEnabled != want.MouseEnabled || got.Navigation != want.Navigation || got.FooterRows != want.FooterRows {
		t.Fatalf("saved %+v, want %+v", got, want)
	}
	if m.theme != want.Theme || m.mouseOn || m.lang != i18n.German || m.prefs.Start != old.Start {
		t.Fatalf("theme %q mouse %v lang %v", m.theme, m.mouseOn, m.lang)
	}
	// The form and the message are in the new language in the next frame.
	contains(t, m, "Allgemein", "Start und Bedienung", "Maus", "aus")
	send(m, "esc")
	contains(t, m, "Allgemein", "Zeitplan")
}

func TestGeneralLanguageRebuildsTheListsAndKeepsTheirState(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	send(m, " ", "down", "down")
	ticked, selected := m.list.Ticked(), mustSelected(t, m.list)
	if len(ticked) != 1 {
		t.Fatalf("ticked %v", ticked)
	}
	send(m, toGeneral...)
	send(m, toLanguage...)
	send(m, "pick:next")
	if got := m.set.form.form.Focused(); got != uiprefs.FieldLanguage || m.focus() != kittui.ZoneForm {
		t.Fatalf("after the change of the language the focus is on %q in %v", got, m.focus())
	}
	send(m, "esc", "go:stacks")
	if !slices.Equal(m.list.Ticked(), ticked) || mustSelected(t, m.list) != selected {
		t.Fatalf("ticked %v selected %q, before %v %q", m.list.Ticked(), mustSelected(t, m.list), ticked, selected)
	}
	contains(t, m, "Hilfe", "LETZTER LAUF")
}

func mustSelected(t *testing.T, l *kittui.List) kittui.ItemID {
	t.Helper()
	id, ok := l.Selected()
	if !ok {
		t.Fatal("no row is selected")
	}
	return id
}

func TestGeneralMouseOffTakesEffect(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	send(m, toGeneral...)
	toGeneralField(t, m, uiprefs.FieldMouse)
	send(m, "pick:next")
	if m.mouseOn {
		t.Fatal("the mouse is still on")
	}
}

// A theme is in force and in tui.yaml without a save.
func TestGeneralAThemeAppliesAndIsStoredAtOnce(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/tui.yaml"
	m := generalModel(t, nil)
	m.savePrefs = func(p uiprefs.Prefs) error { return uiprefs.Save(path, p, schema) }
	old := m.theme
	send(m, toGeneral...)
	send(m, "pick:next")
	stored, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 0 || m.theme == old || stored.Theme != m.theme {
		t.Fatalf("in force %q, stored %q with %v", m.theme, stored.Theme, warnings)
	}
	send(m, "esc", "esc") // the list of themes stays open
	if m.modal != nil {
		t.Fatal("leaving General asks")
	}
}

func TestGeneralWriteErrorKeepsTheOldValueAndNamesTheReason(t *testing.T) {
	s := &savedPrefs{err: errors.New("disk full in the example")}
	m := generalModel(t, s)
	old := m.prefs
	send(m, toGeneral...)
	send(m, "pick:next")
	contains(t, m, "could not be saved", "disk full in the example")
	if m.theme != old.Theme || m.prefs.Theme != old.Theme {
		t.Fatalf("theme %q, prefs %+v", m.theme, m.prefs)
	}
	toGeneralField(t, m, uiprefs.FieldMouse)
	send(m, "pick:next")
	if !m.mouseOn || !m.prefs.MouseEnabled {
		t.Fatal("the mouse changed without a save")
	}
	send(m, "esc")
	if m.modal != nil {
		t.Fatal("leaving General asks")
	}
}

func TestGeneralWithoutCallbackSaysItCannotSave(t *testing.T) {
	m := generalModel(t, nil)
	send(m, toGeneral...)
	toGeneralField(t, m, uiprefs.FieldMouse)
	send(m, "pick:next")
	contains(t, m, "cannot be saved here")
	if !m.mouseOn {
		t.Fatal("the mouse changed without a save")
	}
}

func TestGeneralSavesDuringAServiceCall(t *testing.T) {
	s := &savedPrefs{}
	m := generalModel(t, s)
	send(m, toGeneral...)
	m.set.busy = true
	toGeneralField(t, m, uiprefs.FieldMouse)
	send(m, "pick:next")
	if len(s.calls) != 1 || s.calls[0].MouseEnabled || m.mouseOn {
		t.Fatalf("saves %v, mouse %v", s.calls, m.mouseOn)
	}
	if !m.set.busy {
		t.Fatal("the save ended the call")
	}
}

func TestGeneralEscLeadsToTheSidebarWithoutAQuestionWhenNothingChanged(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	send(m, toGeneral...)
	send(m, "esc")
	if m.set.page != pageGeneral || m.set.form == nil || m.modal != nil {
		t.Fatalf("page %q form %v modal %v", m.set.page, m.set.form, m.modal)
	}
	wantZone(t, m, kittui.ZoneSidebar)
}

// A typed text takes effect once its field is left, also by leaving the form.
func TestGeneralSavesTheEditorCommandLine(t *testing.T) {
	for _, leave := range []string{"enter", "down", "esc"} {
		s := &savedPrefs{}
		m := generalModel(t, s)
		send(m, toGeneral...)
		toGeneralField(t, m, uiprefs.FieldEditor)
		send(m, typed(" micro -demo ")...)
		if len(s.calls) != 0 {
			t.Fatalf("saved while typing: %+v", s.calls)
		}
		send(m, leave)
		if len(s.calls) != 1 || s.calls[0].Editor != "micro -demo" || s.calls[0].Icons != uiprefs.IconsNerdFont {
			t.Fatalf("%s: saved %+v", leave, s.calls)
		}
		if m.prefs.Editor != "micro -demo" {
			t.Fatalf("%s: the editor %q is not in effect", leave, m.prefs.Editor)
		}
	}
}

// A file of an earlier version keeps every other value when the page saves a change and its way back.
func TestGeneralSavesAnExistingFileUnchanged(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/tui.yaml"
	const file = "theme: terminal\nstart: system\nicons: none\nlanguage: deutsch\nmouse: false\nnavigation: pathline\nusage: false\nfooter: 1\nrelease_check: false\neditor: micro -demo\n"
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	before, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 0 || before.Editor != "micro -demo" || before.Start != string(areaHost) || before.FooterRows != 1 {
		t.Fatalf("loaded %+v with %v", before, warnings)
	}
	m := generalModel(t, nil)
	m.prefs = before
	m.savePrefs = func(p uiprefs.Prefs) error { return uiprefs.Save(path, p, schema) }
	send(m, toGeneral...)
	toGeneralField(t, m, uiprefs.FieldMouse)
	send(m, "pick:next", "pick:next")
	after, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 0 || !reflect.DeepEqual(after, before) {
		t.Fatalf("after the save %+v with %v, want %+v", after, warnings, before)
	}
}

// A file with bindings on keys the interface now keeps for its own actions loads with a warning and every default;
// the settings it names besides hold.
func TestAFileWithReservedKeysLoadsWithWarningsAndTheDefaults(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/tui.yaml"
	const file = "keys:\n  update: ctrl+s\n  back: f2\n  help: delete\nright_click: false\nfooter: 1\n"
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs, warnings := uiprefs.Load(path, schema)
	want := uiprefs.Default(schema)
	want.FooterRows, want.RightClick = 1, false
	if len(warnings) != 1 || !reflect.DeepEqual(prefs, want) {
		t.Fatalf("loaded %+v with %q, want %+v and one warning", prefs, warnings, want)
	}
	c := testConfig(i18n.English, demoBackend(), kittui.CharsetUnicode)
	c.prefs, c.warnings = prefs, warnings
	m, err := newModel(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toldNotice(m), "keys") {
		t.Errorf("the start does not tell of the keys: %q", toldNotice(m))
	}
	if k, ok := m.pageKeys().KeyLabel(actSave); !ok || k != "ctrl+s" {
		t.Errorf("save is on %q", k)
	}
}

// ctrl+space now opens the action overview, so a file that binds it loads with a warning and the default.
func TestAFileWithABindingOnCtrlSpaceLoadsWithAWarningAndTheDefaults(t *testing.T) {
	schema, err := PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/tui.yaml"
	if err := os.WriteFile(path, []byte("keys:\n  update: ctrl+space\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs, warnings := uiprefs.Load(path, schema)
	if len(warnings) != 1 || !reflect.DeepEqual(prefs, uiprefs.Default(schema)) {
		t.Fatalf("loaded %+v with %q", prefs, warnings)
	}
}

// Every common field comes from the kit with its text, and the fields only qhost has stand below them.
func TestGeneralTakesTheCommonFieldsOfTheKit(t *testing.T) {
	m := generalModel(t, &savedPrefs{})
	settings, err := m.generalSettings()
	if err != nil {
		t.Fatal(err)
	}
	common, err := settings.Fields(m.prefs)
	if err != nil {
		t.Fatal(err)
	}
	values := m.generalForm().form.Values()
	for _, f := range common {
		if _, ok := values[f.ID]; !ok && f.ID != uiprefs.FieldNavigation {
			t.Errorf("the page lacks the field %s", f.ID)
		}
	}
	if len(common) != 12 || len(values) <= len(common) {
		t.Errorf("%d common fields of %d", len(common), len(values))
	}
}
