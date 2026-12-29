package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Settings > Areas.
const (
	textPageAreas            kittui.TextID = "page.areas"
	textAreaShown            kittui.TextID = "area.shown"
	textAreaHidden           kittui.TextID = "area.hidden"
	textAreaDeployment       kittui.TextID = "area.deployment"
	textAreaOnBody           kittui.TextID = "area.onbody"
	textAreaOnNoService      kittui.TextID = "area.onnoservice"
	textAreaOffBody          kittui.TextID = "area.offbody"
	textTitleAreas           kittui.TextID = "title.areas"
	textAskAreaOff           kittui.TextID = "ask.areaoff"
	textWhatAreaOff          kittui.TextID = "what.areaoff"
	textWhatAreaOffNoService kittui.TextID = "what.areaoffnoservice"
	textAskAreaOn            kittui.TextID = "ask.areaon"
	textWhatAreaOn           kittui.TextID = "what.areaon"
	textWhatAreaOnSetup      kittui.TextID = "what.areaonsetup"
	textDoneAreaOff          kittui.TextID = "done.areaoff"
	textDoneAreaOn           kittui.TextID = "done.areaon"
)

func areasEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAreas:       "Areas",
		textAreaShown:       "shown",
		textAreaHidden:      "hidden",
		textAreaDeployment:  "Deployment",
		textAreaOnBody:      "Deployment is shown.",
		textAreaOnNoService: "No deploy service is set up yet. Deployment > Stacks offers the setup.",
		textAreaOffBody:     "Deployment is hidden, but a deploy service that is set up keeps deploying on its schedule, and nothing is removed.",
		textTitleAreas:      "Deployment",
		textAskAreaOff:      "Hide Deployment?",
		textWhatAreaOff: "The deploy service keeps running and keeps deploying on its schedule. Stacks, changes, runs, containers, proposals and the settings of the " +
			"instances are only hidden. Nothing is stopped or removed.",
		textWhatAreaOffNoService: "Stacks, changes, runs, containers, proposals and the settings of the instances are hidden. Nothing is removed.",
		textAskAreaOn:            "Show Deployment?",
		textWhatAreaOn:           "Stacks, changes, runs, containers, proposals and the settings of the instances are shown again.",
		textWhatAreaOnSetup: "Stacks, changes, runs, containers, proposals and the settings of the instances are shown. No deploy service is set up yet, so the " +
			"setup follows.",
		textDoneAreaOff: "Deployment is hidden.",
		textDoneAreaOn:  "Deployment is shown.",
	}
}

func areasGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAreas:       "Bereiche",
		textAreaShown:       "eingeblendet",
		textAreaHidden:      "ausgeblendet",
		textAreaDeployment:  "Deployment",
		textAreaOnBody:      "Deployment ist eingeblendet.",
		textAreaOnNoService: "Es ist noch kein Deploy-Dienst eingerichtet. Deployment > Stacks bietet die Einrichtung an.",
		textAreaOffBody:     "Deployment ist ausgeblendet, aber ein eingerichteter Deploy-Dienst deployt weiter im Zeitplan, und nichts wird entfernt.",
		textTitleAreas:      "Deployment",
		textAskAreaOff:      "Deployment ausblenden?",
		textWhatAreaOff: "Der Deploy-Dienst läuft weiter und deployt im Zeitplan. Stacks, Änderungen, Läufe, Container, Vorschläge und die Einstellungen der Instanzen " +
			"werden nur ausgeblendet. Nichts wird gestoppt oder entfernt.",
		textWhatAreaOffNoService: "Stacks, Änderungen, Läufe, Container, Vorschläge und die Einstellungen der Instanzen werden ausgeblendet. Nichts wird entfernt.",
		textAskAreaOn:            "Deployment einblenden?",
		textWhatAreaOn:           "Stacks, Änderungen, Läufe, Container, Vorschläge und die Einstellungen der Instanzen werden wieder eingeblendet.",
		textWhatAreaOnSetup: "Stacks, Änderungen, Läufe, Container, Vorschläge und die Einstellungen der Instanzen werden eingeblendet. Es ist noch kein Deploy-Dienst " +
			"eingerichtet, daher folgt die Einrichtung.",
		textDoneAreaOff: "Deployment ist ausgeblendet.",
		textDoneAreaOn:  "Deployment ist eingeblendet.",
	}
}
