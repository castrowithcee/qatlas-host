package tui

import (
	"sort"
	"strings"
	"testing"

	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// helpStateTable lists the states of helpState.
var helpStateTable = []string{
	"messages",
	"deployment/stacks/setup", "detail/setup", "deployment/runs/setup", "deployment/containers/setup", "deployment/proposals/setup",
	"detail/clog", "deployment/containers/clog", "deployment/runs/clog",
	"deployment/stacks/key", "deployment/stacks/changes", "deployment/changes/setup", "deployment/changes/progress", "deployment/stacks/history", "deployment/stacks/held", "deployment/stacks/progress",
	"deployment/stacks/preview", "detail/pick", "deployment/containers/detail", "deployment/containers/adoptmulti", "deployment/proposals/preview", "deployment/proposals/handover", "overview/proposals/preview",
	"deployment/runs/log", "host/stations/permissions",
	"control/control/moveselect", "control/control/movetarget", "control/control/movepreview", "control/control/moveprogress", "control/control/moves", "control/control/profilehosts", "control/control/profilepick", "control/control/profilepreview", "control/control/profileresult", "host/users/pick", "host/folders/rights", "host/folders/preview", "security/firewall/bans",
}

// helpOtherTitles are the titles of dialogs and forms whose text ID does not start with "title.".
var helpOtherTitles = []string{string(textSetupTitle), string(textTitleMove), string(textTitleMulti), string(textSettingDoneTitle), string(textTitleDiscardChange)}

// helpSections are the sections of the settings; those of the preferences share the page general.
var helpSections = []kittui.SectionID{"general", sectionHost, sectionSchedule, sectionChannels, sectionStorage, sectionAreas}

// helpScreenTable is every screen ID the interface can name: areas, tabs, states, the dialogs and forms of the
// text catalog and the stack actions.
func helpScreenTable() []string {
	var ids []string
	// The stack detail is no area of the sidebar but a screen of its own.
	ids = append(ids, string(areaDetail))
	for _, a := range areas() {
		ids = append(ids, string(a.ID))
		for _, t := range a.Tabs {
			ids = append(ids, string(a.ID)+"/"+string(t.ID))
		}
	}
	for _, section := range helpSections {
		ids = append(ids, string(areaPlatform)+"/"+string(section))
	}
	ids = append(ids, helpStateTable...)
	for _, s := range guided.Steps {
		ids = append(ids, string(areaBackups)+"/"+string(bkWhole)+"/"+string(s.ID))
	}
	ids = append(ids, kitview.ScreenID)
	for id := range catalog()[i18n.English] {
		if strings.HasPrefix(string(id), "title.") {
			ids = append(ids, "title:"+string(id))
		}
	}
	for _, id := range helpOtherTitles {
		ids = append(ids, "title:"+id)
	}
	for id := range actionKinds {
		ids = append(ids, "action:"+string(id))
	}
	sort.Strings(ids)
	return ids
}

// helpPlaceholders are the key placeholders a page may use: the actions of the key table.
func helpPlaceholders() func(string) bool {
	known := map[string]bool{}
	for _, a := range keyTable() {
		known[string(a.ID)] = true
	}
	return func(name string) bool { return known[name] }
}

// TestHelpCoverage holds the pages of the help to the screens: every screen has a page, in both languages, within
// the length and with only known key placeholders. The checks are those of helppages.CheckCoverage.
func TestHelpCoverage(t *testing.T) {
	err := helppages.CheckCoverage(helppages.Coverage{
		Pages: helpPages, Screens: helpScreenTable(), Languages: []i18n.Lang{i18n.English, i18n.German},
		Placeholder: helpPlaceholders(),
	})
	if err != nil {
		t.Fatalf("the help pages do not cover the screens:\n%v", err)
	}
}

func TestTheStartTopicComesFirst(t *testing.T) {
	set, err := helppages.Load(helpPages, helppages.Options{Placeholder: helpPlaceholders()})
	if err != nil {
		t.Fatal(err)
	}
	if set.Topics[0].ID != "start" {
		t.Errorf("the first topic is %q: the start page is the one a screen without page falls back to", set.Topics[0].ID)
	}
}
