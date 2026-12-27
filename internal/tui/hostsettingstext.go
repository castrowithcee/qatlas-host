package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the pages Settings > General and Settings > Host that name their sections.
const (
	textPageHostSettings kittui.TextID = "page.hostsettings"

	textSectionLook     kittui.TextID = "section.general.look"
	textSectionControls kittui.TextID = "section.general.controls"
	textSectionUpkeep   kittui.TextID = "section.general.upkeep"

	textSectionHostName      kittui.TextID = "section.host.name"
	textSectionHostProposals kittui.TextID = "section.host.proposals"
	textSectionHostHistory   kittui.TextID = "section.host.history"
	textSectionHostMetrics   kittui.TextID = "section.host.metrics"
)

func hostSettingsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageHostSettings: "Host",

		textSectionLook:     "Appearance",
		textSectionControls: "Start and controls",
		textSectionUpkeep:   "Updates and sudo",

		textSectionHostName:      "Name",
		textSectionHostProposals: "Proposals",
		textSectionHostHistory:   "Usage history",
		textSectionHostMetrics:   "Container metrics",
	}
}

func hostSettingsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageHostSettings: "Host",

		textSectionLook:     "Darstellung",
		textSectionControls: "Start und Bedienung",
		textSectionUpkeep:   "Updates und sudo",

		textSectionHostName:      "Name",
		textSectionHostProposals: "Vorschläge",
		textSectionHostHistory:   "Verlauf der Auslastung",
		textSectionHostMetrics:   "Container-Metriken",
	}
}
