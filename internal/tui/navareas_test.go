package tui

import (
	"slices"
	"strings"
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestTheSidebarShowsTheAreasInTheirOrder(t *testing.T) {
	for name, want := range map[string][]string{
		"with deployment":    {"Overview", "Host", "Deployment", "Settings"},
		"without deployment": {"Overview", "Host", "Settings"},
	} {
		m, at := areaNavModels(t)[name], -1
		tall(m)
		for _, title := range want {
			y := sidebarRow(t, m, m.frameSpec().Areas[slices.IndexFunc(m.frameSpec().Areas, func(a kittui.Area) bool { return m.text.Lookup(a.Title) == title })].Icon+" "+title)
			if y <= at {
				t.Errorf("%s: %q not below the area before it", name, title)
			}
			at = y
		}
		if name == "without deployment" && strings.Contains(m.render(), "Deployment") {
			t.Errorf("%s: the sidebar shows Deployment:\n%s", name, m.render())
		}
	}
}

// pagePlaces are the pages of the interface by the area they stand under.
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
			t.Errorf("%s: pages %v, want %v", a.ID, tabs, pagePlaces[a.ID])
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
}

func TestEveryPageOpensUnderItsArea(t *testing.T) {
	m := areaNavModels(t)["with deployment"]
	for area, tabs := range pagePlaces {
		for _, tab := range tabs {
			if _, window := paneTabs[settingsPage(tab)]; window {
				continue // a section of the settings and no page
			}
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

// An area opens on the page it showed when it was left.
func TestAnAreaOpensOnThePageItShowedLast(t *testing.T) {
	m := areaNavModels(t)["with deployment"]
	send(m, "tab:deployment/credentials", "tab:host/log")
	for area, want := range map[kittui.AreaID]kittui.TabID{areaDeployment: "credentials", areaHost: "log"} {
		m.setZone(kittui.ZoneSidebar)
		m.areaClick(area)
		if m.tabArea() != area || m.activeTab() != want {
			t.Errorf("%s opens on %s/%s, want %s", area, m.tabArea(), m.activeTab(), want)
		}
	}
}
