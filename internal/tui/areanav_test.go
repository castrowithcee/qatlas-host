package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// areaNavModels are the interface with Deployment shown and hidden, each on the Overview with the tab line focused.
func areaNavModels(t *testing.T) map[string]*Model {
	t.Helper()
	hidden := instanceDeploy()
	hidden.hidden = true
	off, _ := deployModel(t, i18n.English, hidden, 1000, wideWidth, goldenRows, true)
	on, _ := deployModel(t, i18n.English, instanceDeploy(), 1000, wideWidth, goldenRows, true)
	models := map[string]*Model{"without deployment": off, "with deployment": on}
	for _, m := range models {
		m.enter(areaOverview)
		m.setZone(kittui.ZoneTabs)
	}
	return models
}

func TestDigitsSwitchNoArea(t *testing.T) {
	for name, m := range areaNavModels(t) {
		for _, zone := range []kittui.FocusZone{kittui.ZoneTabs, kittui.ZoneRows} {
			for _, d := range []string{"1", "2", "3", "4", "5", "6", "7"} {
				m.enter(areaOverview)
				m.setZone(zone)
				send(m, d)
				if m.area != areaOverview {
					t.Errorf("%s, %s: key %s opened %s", name, zone, d, m.area)
				}
			}
		}
	}
}

func TestTheArrowKeysOnTheTabLineReachEveryShownArea(t *testing.T) {
	for name, m := range areaNavModels(t) {
		var seen []kittui.AreaID
		for range m.shownAreas() {
			seen = append(seen, m.tabArea())
			m.setZone(kittui.ZoneTabs)
			send(m, "right")
		}
		if want := areaIDs(m); !slices.Equal(seen, want) {
			t.Errorf("%s: right keys reached %v, want %v", name, seen, want)
		}
	}
}

// menuChoice is the title on the marked row of the open menu.
func menuChoice(m *Model) string {
	for _, line := range strings.Split(m.render(), "\n") {
		if _, row, ok := strings.Cut(line, "║ >"); ok {
			title, _, _ := strings.Cut(row, "║")
			return strings.TrimLeft(strings.TrimSpace(title), "▾▸ ")
		}
	}
	return ""
}

func TestTheMenuReachesEveryShownArea(t *testing.T) {
	for name, count := range map[string]int{"without deployment": 3, "with deployment": 4} {
		for i := 0; i < count; i++ {
			m := areaNavModels(t)[name]
			m.Update(tea.WindowSizeMsg{Width: wideWidth, Height: goldenRows + 14})
			want := areaIDs(m)[i]
			title := m.text.Lookup(areaByID(want).Title)
			send(m, "m")
			if !m.navOpen() {
				t.Fatalf("%s: m opens no menu", name)
			}
			for n := 0; n < 40 && menuChoice(m) != title; n++ {
				send(m, "down")
			}
			if len(areaByID(want).Tabs) > 0 {
				send(m, "down") // enter on an area with pages opens its first page
			}
			send(m, "enter")
			if m.navOpen() || m.tabArea() != want {
				t.Errorf("%s: %s: open %v, area %s", name, title, m.navOpen(), m.tabArea())
			}
		}
	}
}

func areaByID(id kittui.AreaID) kittui.Area {
	return areas()[slices.IndexFunc(areas(), func(a kittui.Area) bool { return a.ID == id })]
}
