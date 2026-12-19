package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// settingsButtonIDs are the main actions of the Settings page in order.
func settingsButtonIDs(m *Model) []kittui.ActionID {
	var ids []kittui.ActionID
	for _, a := range m.pageButtons() {
		ids = append(ids, a.Action)
	}
	return ids
}

func TestSettingsActionsOfferOnlyTheActionsOfTheRowAndPage(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toGeneral...)
	if got := settingsButtonIDs(m); got != nil {
		t.Fatalf("General has actions: %v", got)
	}
	send(m, toCreds...)
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actAdd, actRemove}) {
		t.Fatalf("credentials: %v", got)
	}
	m.set.credList.SetItems(nil)
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actAdd}) {
		t.Fatalf("credentials without a row: %v", got)
	}

	m = newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actAdd, actEdit, actTest, actRemove, actFollowHost}) {
		t.Fatalf("notifications: %v", got)
	}

	m = newSettingsModel(t, settingsBackend())
	send(m, toWindow...)
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actAdd}) {
		t.Fatalf("window that follows the host: %v", got)
	}
}

func TestSettingsActionsOfTheHooksPageFollowsTheSetup(t *testing.T) {
	for _, tt := range []struct {
		info HookServiceInfo
		want []kittui.ActionID
	}{{HookServiceInfo{}, []kittui.ActionID{actAdd}}, {hookRunning, nil}} {
		m := newTestModel(t, i18n.English, hookBackend(tt.info)(), wideWidth, 30)
		send(m, toHooks...)
		if got := settingsButtonIDs(m); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %v", tt.info, got)
		}
	}
}

func TestSettingsActionsWithSeveralInstancesEndsWithTheChoiceAndWaitsForOne(t *testing.T) {
	m := newTestModel(t, i18n.English, twoWindowsBackend(), wideWidth, 30)
	m.euid = func() int { return 0 }
	send(m, toWindowPage...)
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actAdd, actInstance}) {
		t.Fatalf("window of the system instance: %v", got)
	}
	send(m, "I")
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actAdd, actRemove, actInstance}) {
		t.Fatalf("window with an own one: %v", got)
	}

	m = newTestModel(t, i18n.English, rootlessOnlyBackend(), wideWidth, 30)
	m.euid = func() int { return 0 }
	send(m, toCreds...)
	if got := settingsButtonIDs(m); !slices.Equal(got, []kittui.ActionID{actInstance}) {
		t.Fatalf("credentials before an instance is chosen: %v", got)
	}
}

func TestSettingsActionsShowAndRunItsActionsInTheFooter(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	m.mouseOn = true
	screen := m.render()
	for _, want := range []string{"[ n add ]", "[ e edit ]", "[ t send test ]", "[ d remove ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the footer lacks %q\n%s", want, screen)
		}
	}
	clickOn(t, m, "[ t send test ]")
	if m.modal == nil {
		t.Fatalf("a click on test did not ask what the key asks\n%s", m.render())
	}
}

func TestSettingsFooterCutsTheLastActionsAtANarrowWidth(t *testing.T) {
	m := newTestModel(t, i18n.English, twoWindowsBackend(), 40, 30)
	m.euid = func() int { return 0 }
	send(m, toWindowPage...)
	send(m, "I")
	screen := m.render()
	if !strings.Contains(screen, "[ n own window ]") || !strings.Contains(screen, "[ d follow host ]") || strings.Contains(screen, "[ H ") {
		t.Fatalf("the footer does not give way from the left, the last actions first\n%s", screen)
	}
}
