package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// listModel has the settings open at section over the channels of an instance, with the mouse on and sudo behind it.
func listModel(t *testing.T, b *fakeBackend, section kittui.SectionID) (*Model, *fakeRoot) {
	t.Helper()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	m.prefs = generalModel(t, nil).prefs
	m.mouseOn, m.prefs.RightClick, m.savePrefs = true, true, func(uiprefs.Prefs) error { return nil }
	send(m, toNotify...)
	drain(m, m.openSettings(section))
	m.Update(nil)
	m.render()
	return m, f
}

func wantPane(t *testing.T, m *Model, want kittui.SectionID) {
	t.Helper()
	if !m.set.pane.open || m.set.pane.view.Section() != want || m.paneTop() != any(m.set.pane.view) {
		t.Fatalf("the settings are not back at %s:\n%s", want, m.render())
	}
}

func TestTheSearchOfTheSettingsFindsAndOpensTheSectionsWithAList(t *testing.T) {
	for query, want := range map[string]kittui.SectionID{"host channels": sectionChannels, "Vault": sectionChannels, "storage": sectionStorage, "cleanup": sectionStorage} {
		m, _ := listModel(t, storageBackend(), sectionAreas)
		send(m, seq(keys("/"), typed(query), keys("enter", "enter"))...)
		wantPane(t, m, want)
	}
}

func TestTheSearchKeyInAListSearchesTheSettings(t *testing.T) {
	b := storageBackend()
	m, f := listModel(t, b, sectionChannels)
	send(m, seq(keys("/"), typed("nud"))...) // each of them is the key of an action
	if m.set.form != nil || m.modal != nil || len(b.actions()) != 0 || len(f.reqs) != 0 {
		t.Fatalf("a typed letter acted:\n%s", m.render())
	}
	contains(t, m, `No setting matches "nud"`)
	send(m, "esc")
	wantPane(t, m, sectionChannels)
}

func TestAListIsReadWhenItsSectionShows(t *testing.T) {
	m, _ := listModel(t, storageBackend(), sectionSchedule)
	s := m.set
	if s.host.loaded || s.vault.loaded || s.storage.loaded {
		t.Fatal("a list was read that never showed")
	}
	send(m, "pgdown")
	if !s.host.loaded || s.storage.loaded {
		t.Fatalf("channels %v, stores %v", s.host.loaded, s.storage.loaded)
	}
	send(m, "pgdown")
	wantPane(t, m, sectionStorage)
	contains(t, m, "Usage history")
}

func TestAnAnswerOfAnEarlierReadIsDropped(t *testing.T) {
	m, _ := listModel(t, storageBackend(), sectionStorage)
	old := m.readStorage(true)
	m.set.stores = nil
	drain(m, m.readStorage(true))
	stores := m.set.stores
	m.set.stores = nil
	drain(m, old)
	if len(stores) == 0 || m.set.stores != nil {
		t.Fatalf("read %d, and then %d of the earlier read", len(stores), len(m.set.stores))
	}
}

func TestEveryActionOfAListHasAButton(t *testing.T) {
	for button, title := range map[string]kittui.TextID{"[ Add ]": textTitleNotify, "[ Edit ]": textTitleNotifyEdit, "[ Vault ]": textTitleVaultChange} {
		m, _ := listModel(t, hostChannelBackend(), sectionChannels)
		send(m, "shift+tab") // the sections have the focus, so the keys of the list do not act
		if send(m, "$"); m.set.form != nil {
			t.Fatal("a key of the list acts from the sections")
		}
		clickOn(t, m, button)
		if m.set.form == nil || m.set.form.title != title {
			t.Fatalf("%s opened %v:\n%s", button, m.set.form, m.render())
		}
		send(m, "esc")
		wantPane(t, m, sectionChannels)
	}
	for button, question := range map[string]string{"[ Remove ]": "Remove the channel host-hook", "[ Send test ]": "host-hook"} {
		m, _ := listModel(t, hostChannelBackend(), sectionChannels)
		send(m, "shift+tab")
		clickOn(t, m, button)
		if m.modal == nil {
			t.Fatalf("%s asks nothing", button)
		}
		contains(t, m, question)
		send(m, "n")
		wantPane(t, m, sectionChannels)
	}
	m, _ := listModel(t, storageBackend(), sectionStorage)
	clickOn(t, m, "[ Clean up ]")
	contains(t, m, "older than its retention")
}

func TestAnEntryOfAListHasAContextMenu(t *testing.T) {
	m, _ := listModel(t, hostChannelBackend(), sectionChannels)
	x, y := cellOf(t, m, "host-hook")
	rightClick(m, x, y)
	menu, ok := m.paneTop().(*kittui.ContextMenu)
	if !ok {
		t.Fatalf("no menu:\n%s", m.render())
	}
	if got := menu.Actions(); !slices.Equal(got, []kittui.ActionID{actEdit, actTest, actRemove}) {
		t.Fatalf("actions %v", got)
	}
	send(m, "down", "down", "enter")
	contains(t, m, "Remove the channel host-hook")
	send(m, "n")
	wantPane(t, m, sectionChannels)
}

// The channels of the host and those of the instance below stay apart, whatever changes in the settings.
func TestAChangeOfAHostChannelLeavesThePageBelow(t *testing.T) {
	b := hostChannelBackend()
	m := newSettingsModel(t, b)
	send(m, toNotify...)
	below := m.render()
	drain(m, m.openSettings(sectionChannels))
	m.Update(nil)
	send(m, "d", "y")
	if !slices.Contains(b.engineLog, "notifyremove:host-hook@host") {
		t.Fatalf("log %v", b.engineLog)
	}
	for m.modal != nil {
		send(m, "esc")
	}
	wantPane(t, m, sectionChannels)
	send(m, "esc")
	if m.set.pane.open || m.set.page != pageNotify || flat(m.render()) != flat(below) {
		t.Fatalf("the page changed:\n%s\nwas\n%s", m.render(), below)
	}
	wantZone(t, m, kittui.ZoneRows)
}

func TestTheVaultOpensOverAWaitingChangeAndLeavesIt(t *testing.T) {
	m, f := listModel(t, vaultBackend(lockedStrict)(), sectionSchedule)
	f.report = `{"state":"open","strict":true}`
	send(m, retype("02:30")...)
	drain(m, m.openSettings(sectionChannels))
	send(m, "$", "down")
	sendHidden(t, m, []string{hiddenA}, typed(hiddenA)...)
	m.backend.(*fakeBackend).setVault(control.VaultStatusResult{State: control.VaultOpen, Strict: true})
	send(m, "ctrl+s", "y")
	noLeak(t, m.render(), hiddenA)
	for m.modal != nil {
		send(m, "esc")
	}
	wantPane(t, m, sectionChannels)
	contains(t, m, "Vault: open, strict", "1 unsaved change")
	noLeak(t, m.render(), hiddenA)
	if m.set.form != nil || held(m, fieldAnchor).Text != "02:30" {
		t.Fatalf("form open %v, anchor %q", m.set.form != nil, held(m, fieldAnchor).Text)
	}
}

func TestSettingsOpenOverEveryViewAndCloseBackToIt(t *testing.T) {
	entry := kittui.PathChoice{Area: areaPlatform}
	for name, page := range map[string][]string{"list": {"go:runs", "down"}, "detail": {"go:stacks", "enter"},
		"form": seq(keys("go:stacks", "n"), typed("/srv/exa")), "page form": {"tab:deployment/webhooks", "tab"}} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, settingsBackend(), wideWidth, 40)
			m.mouseOn = true
			send(m, page...)
			before, zone, area, form := m.render(), m.focus(), m.area, m.set.form
			clickPlace(t, m, entry)
			if !m.set.pane.open || m.modal != nil {
				t.Fatalf("the entry opens no settings:\n%s", m.render())
			}
			send(m, "esc")
			if m.set.pane.open || m.focus() != zone || m.area != area || m.set.form != form || m.render() != before {
				t.Fatalf("zone %s, was %s:\n%s\nwas\n%s", m.focus(), zone, m.render(), before)
			}
			if form != nil && form.kind == formFolder && form.form.Values()["path"].Text != "/srv/exa" {
				t.Fatal("the input of the form is lost")
			}
		})
	}
}

func TestTheWaysToASettingLeadToItsSection(t *testing.T) {
	for name, tc := range map[string]struct {
		way  func(m *Model)
		want kittui.SectionID
	}{
		"command":        {func(m *Model) { runCommand(m, "go settings storage") }, sectionStorage},
		"vault command":  {func(m *Model) { runCommand(m, "vault") }, sectionChannels},
		"usage history":  {func(m *Model) { drain(m, m.openHistorySetting()) }, sectionHost},
		"section of the": {func(m *Model) { runCommand(m, "go settings appearance") }, uiprefs.SectionLook},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel(t, i18n.English, storageBackend(), wideWidth, 40)
			readSwitch(m, demoFreeProposals(t, false))
			tc.way(m)
			wantPane(t, m, tc.want)
		})
	}
	m := newTestModel(t, i18n.English, storageBackend(), wideWidth, 40)
	send(m, "m")
	send(m, typed("settings")...)
	send(m, "enter")
	if !m.set.pane.open {
		t.Fatalf("the search opens no settings:\n%s", m.render())
	}
}

func TestAListFollowsTheLanguage(t *testing.T) {
	m, _ := listModel(t, storageBackend(), sectionStorage)
	toGeneralField(t, m, uiprefs.FieldLanguage)
	send(m, "pick:next")
	drain(m, m.openSettings(sectionStorage))
	contains(t, m, "Aufräumen", "AUFBEWAHRUNG", "Usage history")
}

func TestAFailedReadOfAListShowsWhyAndReadsAgain(t *testing.T) {
	b := hostChannelBackend()
	b.errs["notifications:"] = errors.New("the channel is broken")
	m, _ := listModel(t, b, sectionChannels)
	contains(t, m, "the channel is broken")
	delete(b.errs, "notifications:")
	if !strings.Contains(m.render(), "host-hook") {
		send(m, "R")
	}
	contains(t, m, "host-hook")
}

func TestGoldenSettingsLists(t *testing.T) {
	for name, tc := range map[string]struct {
		backend func() *fakeBackend
		section kittui.SectionID
	}{"channels": {vaultBackend(lockedStrict), sectionChannels}, "stores": {longStoreBackend, sectionStorage}} {
		for lname, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(name+"."+lname+"."+size, func(t *testing.T) {
					m := newTestModel(t, lang, tc.backend(), dim[0], dim[1])
					drain(m, m.openSettings(tc.section))
					m.Update(nil)
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "settings.list."+name+"."+lname+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

// Where the settings take the whole workspace, their actions and the answers of their questions stand in the bar.
func TestTheActionsOfAListStandInTheBarOfASmallTerminal(t *testing.T) {
	m := newSettingsModel(t, storageBackend())
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 14})
	send(m, toStorage...)
	bar := func() string { return strings.Join(strings.Split(m.render(), "\n")[2:5], "\n") } // the bar wraps
	if got := bar(); !strings.Contains(got, "Clean up") {
		t.Fatalf("the bar lacks the cleanup: %q", got)
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 14})
	send(m, "enter")
	if got := bar(); !strings.Contains(got, "Clean up") {
		t.Fatalf("the bar of the entry lacks the cleanup: %q", got)
	}
}
