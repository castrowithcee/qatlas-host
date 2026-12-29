package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// toDisplayNameField opens Host with the name read and the cursor on the field of the display name.
func toDisplayNameField(t *testing.T, m *Model, b *fakeBackend, info DisplayNameInfo) {
	t.Helper()
	b.setDisplayName(info)
	readSwitch(m, demoFreeProposals(t, false))
	m.savePrefs = func(uiprefs.Prefs) error { return nil }
	toHostPage(m)
	if info.Problem != "" {
		send(m, "pgup") // the read-only line takes no focus, so its section is paged to
		return
	}
	focused := func() bool { return m.set.form != nil && m.set.form.form.Focused() == fieldDisplayName }
	for i := 0; i < 40 && !focused(); i++ {
		send(m, "down")
	}
	if !focused() {
		t.Fatalf("no field Display name:\n%s", m.render())
	}
}

func displayNameModel(t *testing.T, info DisplayNameInfo) (*Model, *fakeRoot) {
	t.Helper()
	m, f := systemModel(t, i18n.English, pageWidth, 40)
	toDisplayNameField(t, m, m.backend.(*fakeBackend), info)
	return m, f
}

func TestDisplayNameShowsTheNameAndSaysChangingNeedsSudo(t *testing.T) {
	m, _ := displayNameModel(t, DisplayNameInfo{Name: "Shop production"})
	containsFlat(t, m, "Shop production", "Changing it needs sudo")
}

func TestDisplayNameSetAsksAndRunsTheSetCommandOverSudo(t *testing.T) {
	m, f := displayNameModel(t, DisplayNameInfo{})
	f.report = `{"display_name":"Shop production","file":"/etc/qhost-deploy/display-name.json"}`
	send(m, typed("Shop production")...)
	send(m, "ctrl+s")
	screen := flat(m.render())
	for _, want := range []string{"Change the display name of this host?", "$ sudo qhost host display-name set --output json -- 'Shop"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "display-name", "set", "--output", "json", "--", "Shop production"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
	contains(t, m, "The display name is saved.")
	if got := m.free.display.info.Name; got != "Shop production" {
		t.Fatalf("name after the save = %q", got)
	}
}

func TestDisplayNameEmptiedRunsClear(t *testing.T) {
	m, f := displayNameModel(t, DisplayNameInfo{Name: "Shop"})
	f.report = `{"display_name":"","file":"/etc/qhost-deploy/display-name.json"}`
	send(m, clearAndType(4, "")...)
	send(m, "ctrl+s", "y")
	want := []string{"sudo-fake", "qhost-fake", "host", "display-name", "clear", "--output", "json"}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].Args, want) {
		t.Fatalf("commands %v, want %q", f.execs, want)
	}
	if m.free.display.info.Name != "" {
		t.Fatalf("name after clear = %q", m.free.display.info.Name)
	}
}

func TestDisplayNameWithoutChangeAsksNothing(t *testing.T) {
	m, f := displayNameModel(t, DisplayNameInfo{Name: "Shop"})
	send(m, "ctrl+s")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("saving without a change asked or ran something: %v", f.reqs)
	}
}

func TestDisplayNameRefusesAnInvalidNameBeforeAsking(t *testing.T) {
	m, f := displayNameModel(t, DisplayNameInfo{})
	send(m, typed(strings.Repeat("x", 65))...)
	send(m, "ctrl+s")
	if m.modal != nil || len(f.reqs) != 0 || !strings.Contains(flat(m.render()), "at most 64 characters of text without control characters") {
		t.Fatalf("a name that is too long was not refused in the form:\n%s", m.render())
	}
}

func TestDisplayNameWithAnUnusableFileNamesItAndOffersNoChange(t *testing.T) {
	m, f := displayNameModel(t, DisplayNameInfo{Problem: "the display name file cannot be used: /etc/qhost-deploy/display-name.json is malformed"})
	contains(t, m, "display-name.json is", "malformed")
	send(m, "ctrl+s")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("saving asked or ran something: %v", f.reqs)
	}
}

func TestOverviewShowsTheDisplayNameOnlyWhenSet(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	m.free.display = displayRead{known: true, info: DisplayNameInfo{Name: "Shop production"}}
	m.area = areaOverview
	contains(t, m, "Display name", "Shop production")
	m.free.display = displayRead{known: true}
	if screen := flat(m.render()); strings.Contains(screen, "Display name") {
		t.Fatalf("the overview names a display name that is not set:\n%s", screen)
	}
}

func TestControlListShowsTheDisplayNameWithTheOwnNameBeside(t *testing.T) {
	h := demoHosts()
	h.res.Hosts[0].DisplayName = "Shop production"
	h.res.Hosts[1].DisplayName = h.res.Hosts[1].Name
	h.res.Hosts[2].DisplayName = "Shop\x1b[31m"
	m := controlModel(t, i18n.English, h, 170, 20)
	screen := flat(m.render())
	for _, want := range []string{"Shop production (web.example.org)", "db.example.org:2222", `Shop\x1b[31m (new.example.org)`} {
		if !strings.Contains(screen, want) {
			t.Errorf("the list lacks %q:\n%s", want, m.render())
		}
	}
	if strings.Contains(screen, "db.example.org:2222 (db.example.org:2222)") || strings.Contains(m.render(), "\x1b[31m") {
		t.Errorf("a repeated name or a raw control sequence:\n%s", m.render())
	}
}

// A host of an earlier release gives no display name: the list reads it as before.
func TestControlListReadsAHostWithoutADisplayName(t *testing.T) {
	var e control.HostEntry
	if err := control.DecodeStrict([]byte(`{"name":"old.example.org","state":"reachable"}`), &e); err != nil {
		t.Fatal(err)
	}
	m := controlModel(t, i18n.English, &fakeHosts{res: control.HostsResult{AreaOn: true, Hosts: []control.HostEntry{e}}}, 170, 20)
	contains(t, m, "old.example.org")
	if strings.Contains(flat(m.render()), "(") {
		t.Fatalf("a bracket without a display name:\n%s", m.render())
	}
}

func TestDisplayNameTextsExistInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		m, _ := systemModel(t, lang, wideWidth, 40)
		for id := range displayNameEnglish() {
			if m.text.Lookup(id) == "" {
				t.Errorf("%s: no text for %s", lang, id)
			}
		}
	}
	if len(displayNameEnglish()) != len(displayNameGerman()) {
		t.Errorf("%d English texts, %d German", len(displayNameEnglish()), len(displayNameGerman()))
	}
}
