package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// areaNavModels are the interface with Deployment shown and hidden, each on the Overview with the sidebar focused.
func areaNavModels(t *testing.T) map[string]*Model {
	t.Helper()
	hidden := instanceDeploy()
	hidden.hidden = true
	off, _ := deployModel(t, i18n.English, hidden, 1000, wideWidth, goldenRows, true)
	on, _ := deployModel(t, i18n.English, instanceDeploy(), 1000, wideWidth, goldenRows, true)
	models := map[string]*Model{"without deployment": off, "with deployment": on}
	for _, m := range models {
		m.enter(areaOverview)
		m.setZone(kittui.ZoneSidebar)
	}
	return models
}

func TestDigitsSwitchNoArea(t *testing.T) {
	for name, m := range areaNavModels(t) {
		for _, zone := range []kittui.FocusZone{kittui.ZoneSidebar, kittui.ZoneRows} {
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
