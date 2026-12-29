package tui

import (
	"slices"
	"strings"
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// tabLine is the drawn line of the frame that holds the titles of the areas.
func tabLine(t *testing.T, m *Model) string {
	t.Helper()
	for _, line := range strings.Split(m.render(), "\n") {
		if strings.Contains(line, "Overview") {
			return line
		}
	}
	t.Fatalf("no tab line:\n%s", m.render())
	return ""
}

func TestTheTabLineShowsTheAreasInTheirOrder(t *testing.T) {
	for name, want := range map[string][]string{
		"with deployment":    {"Overview", "Host", "Deployment", "Settings"},
		"without deployment": {"Overview", "Host", "Settings"},
	} {
		m := areaNavModels(t)[name]
		line, at := tabLine(t, m), -1
		for _, title := range want {
			i := strings.Index(line, title)
			if i <= at {
				t.Errorf("%s: %q not after the area before it: %q", name, title, line)
			}
			at = i
		}
		if name == "without deployment" && strings.Contains(line, "Deployment") {
			t.Errorf("%s: the tab line shows Deployment: %q", name, line)
		}
	}
}

// pagePlaces are the pages of the interface by the area and sub-tab they stand under.
var pagePlaces = map[kittui.AreaID][]kittui.TabID{
	areaHost:       {"users", "groups", "folders", "proposals", "changes", "log", "updates", "stations", "services", "profiles"},
	areaMonitoring: {"usage", "logs", "resources"},
	areaDeployment: {"stacks", "changes", "runs", "containers", "proposals", "credentials", "window", "notifications", "webhooks",
		"backups", "limits"},
	areaPlatform: {"general", "host", "schedule", "hostnotifications", "storage", "areas"},
	areaOverview: {"overview", "proposals"},
	areaSecurity: {"assess", "ssh", "firewall", "anomalies", "setup"},
	areaSoftware: {"software", "routes"},
	areaBackups:  {"targets", "regular", "whole"},
	areaNetwork:  {"network", "addresses"},
}

func TestEveryPageStandsUnderItsArea(t *testing.T) {
	var all []kittui.TabID
	for _, a := range areas() {
		var tabs []kittui.TabID
		for _, tab := range a.Tabs {
			tabs = append(tabs, tab.ID)
		}
		if !slices.Equal(tabs, pagePlaces[a.ID]) {
			t.Errorf("%s: sub-tabs %v, want %v", a.ID, tabs, pagePlaces[a.ID])
		}
		all = append(all, tabs...)
	}
	// Every page of System and Settings and every list of Deployment has its place.
	for _, p := range systemPages {
		if !slices.Contains(all, kittui.TabID(p.page)) {
			t.Errorf("the System page %s has no place", p.page)
		}
	}
	for _, p := range settingsPages {
		if !slices.Contains(all, kittui.TabID(p.page)) {
			t.Errorf("the Settings page %s has no place", p.page)
		}
	}
	m := areaNavModels(t)["with deployment"]
	// Settings > Host stands only once a setting of the host was read.
	readSwitch(m, demoFreeProposals(t, false))
	for area, tabs := range pagePlaces {
		for _, tab := range tabs {
			m.enter(areaOverview)
			send(m, "tab:"+string(area)+"/"+string(tab))
			if m.tabArea() != area || m.activeTab() != tab || m.page() != string(area)+"/"+string(tab) {
				t.Errorf("%s/%s: screen %s under %s, tab %s", area, tab, m.area, m.tabArea(), m.activeTab())
			}
			if m.frameSpec().ActiveArea != area || m.frameSpec().ActiveTab != tab {
				t.Errorf("%s/%s: the frame marks %s/%s", area, tab, m.frameSpec().ActiveArea, m.frameSpec().ActiveTab)
			}
		}
	}
}

func TestTheArrowKeysOnTheSubtabLineReachEveryPageOfTheArea(t *testing.T) {
	m := areaNavModels(t)["with deployment"]
	// Settings > Host stands only once a setting of the host was read.
	readSwitch(m, demoFreeProposals(t, false))
	for area, tabs := range pagePlaces {
		send(m, "tab:"+string(area)+"/"+string(tabs[0]))
		var seen []kittui.TabID
		for range tabs {
			seen = append(seen, m.activeTab())
			m.setZone(kittui.ZoneSubtabs)
			send(m, "right")
		}
		if !slices.Equal(seen, tabs) || m.tabArea() != area {
			t.Errorf("%s: right keys reached %v, want %v", area, seen, tabs)
		}
	}
}

// An area of the tab line opens on the page it showed when it was left.
func TestAnAreaOpensOnThePageItShowedLast(t *testing.T) {
	m := areaNavModels(t)["with deployment"]
	send(m, "tab:deployment/credentials", "tab:platform/storage", "tab:host/log")
	for area, want := range map[kittui.AreaID]kittui.TabID{areaDeployment: "credentials", areaPlatform: "storage", areaHost: "log"} {
		m.setZone(kittui.ZoneTabs)
		m.areaClick(area)
		if m.tabArea() != area || m.activeTab() != want {
			t.Errorf("%s opens on %s/%s, want %s", area, m.tabArea(), m.activeTab(), want)
		}
	}
}
