package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// barKeys are the actions of the Settings bar in order.
func barKeys(m *Model) []kittui.ActionID {
	var ids []kittui.ActionID
	for _, a := range m.barActions() {
		ids = append(ids, a.Action)
	}
	return ids
}

func TestSettingsBarOffersOnlyTheActionsOfTheRowAndPage(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toGeneral...)
	if got := barKeys(m); got != nil {
		t.Fatalf("General has a bar: %v", got)
	}
	send(m, toCreds[1:]...)
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actAdd, actRemove}) {
		t.Fatalf("credentials: %v", got)
	}
	m.set.credList.SetItems(nil)
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actAdd}) {
		t.Fatalf("credentials without a row: %v", got)
	}

	m = newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actAdd, actTest, actRemove}) {
		t.Fatalf("notifications: %v", got)
	}

	m = newSettingsModel(t, settingsBackend())
	send(m, toWindow...)
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actEdit, actAdd}) {
		t.Fatalf("window that follows the host: %v", got)
	}
}

func TestSettingsBarOfTheHooksPageFollowsTheSetup(t *testing.T) {
	for _, tt := range []struct {
		info HookServiceInfo
		want []kittui.ActionID
	}{{HookServiceInfo{}, []kittui.ActionID{actAdd}}, {hookRunning, []kittui.ActionID{actEdit}}} {
		m := newTestModel(t, i18n.English, hookBackend(tt.info)(), wideWidth, 30)
		send(m, toHooks...)
		if got := barKeys(m); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: %v", tt.info, got)
		}
	}
}

func TestSettingsBarWithSeveralInstancesEndsWithTheChoiceAndWaitsForOne(t *testing.T) {
	m := newTestModel(t, i18n.English, twoWindowsBackend(), wideWidth, 30)
	m.euid = func() int { return 0 }
	send(m, toWindowPage...)
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actEdit, actAdd, actInstance}) {
		t.Fatalf("window of the system instance: %v", got)
	}
	send(m, "H")
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actEdit, actAdd, actRemove, actInstance}) {
		t.Fatalf("window with an own one: %v", got)
	}

	m = newTestModel(t, i18n.English, rootlessOnlyBackend(), wideWidth, 30)
	m.euid = func() int { return 0 }
	send(m, toCreds...)
	if got := barKeys(m); !slices.Equal(got, []kittui.ActionID{actInstance}) {
		t.Fatalf("credentials before an instance is chosen: %v", got)
	}
}

func TestSettingsBarShowsAndRunsItsActionsWithoutRepeatingThemInTheFooter(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	send(m, toNotify...)
	m.mouseOn = true
	screen := m.render()
	for _, want := range []string{"[ n add ]", "[ s send test ]", "[ d remove ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the bar lacks %q\n%s", want, screen)
		}
	}
	lines := strings.Split(screen, "\n")
	if footer := strings.Join(lines[len(lines)-3:], "\n"); strings.Contains(footer, "s send test") || strings.Contains(footer, "d remove") {
		t.Fatalf("the footer repeats an action of the bar\n%s", screen)
	}
	clickOn(t, m, "[ s send test ]")
	if m.modal == nil {
		t.Fatalf("a click on test did not ask what the key asks\n%s", m.render())
	}
}

func TestSettingsBarCutsTheLastActionsAtANarrowWidth(t *testing.T) {
	m := newTestModel(t, i18n.English, twoWindowsBackend(), 40, 30)
	m.euid = func() int { return 0 }
	send(m, toWindowPage...)
	send(m, "H")
	screen := m.render()
	if !strings.Contains(screen, "[ e host window ]") || !strings.Contains(screen, "[ n own window ]") || strings.Contains(screen, "[ d ") {
		t.Fatalf("the bar does not give way from the left, the last actions first\n%s", screen)
	}
}
