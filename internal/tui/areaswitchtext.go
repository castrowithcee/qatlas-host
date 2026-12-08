package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Areas page of the Platform area.
const (
	textPageAreas            kittui.TextID = "page.areas"
	textKeyAreaOff           kittui.TextID = "key.areaoff"
	textKeyAreaOn            kittui.TextID = "key.areaon"
	textAreaDeployment       kittui.TextID = "area.deployment"
	textAreaOn               kittui.TextID = "area.on"
	textAreaOff              kittui.TextID = "area.off"
	textAreaUnusable         kittui.TextID = "area.unusable"
	textAreaOnBody           kittui.TextID = "area.onbody"
	textAreaOnNoService      kittui.TextID = "area.onnoservice"
	textAreaOffBody          kittui.TextID = "area.offbody"
	textAreaProblem          kittui.TextID = "area.problem"
	textTitleAreas           kittui.TextID = "title.areas"
	textAskAreaOff           kittui.TextID = "ask.areaoff"
	textWhatAreaOff          kittui.TextID = "what.areaoff"
	textWhatAreaOffNoService kittui.TextID = "what.areaoffnoservice"
	textAskAreaOn            kittui.TextID = "ask.areaon"
	textWhatAreaOn           kittui.TextID = "what.areaon"
	textWhatAreaOnSetup      kittui.TextID = "what.areaonsetup"
	textDoneAreaOff          kittui.TextID = "done.areaoff"
	textDoneAreaOn           kittui.TextID = "done.areaon"
	textOvDeploymentOff      kittui.TextID = "overview.deployment.off"
)

func areasEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAreas:       "Areas",
		textKeyAreaOff:      "hide",
		textKeyAreaOn:       "show",
		textAreaDeployment:  "Deployment",
		textAreaOn:          "shown",
		textAreaOff:         "hidden",
		textAreaUnusable:    "file not usable",
		textAreaOnBody:      "Deployment is shown: the stacks, runs, containers and proposals and the settings of the deploy service instances.",
		textAreaOnNoService: "No deploy service is set up yet; Deployment > Stacks offers the setup.",
		textAreaOffBody: "Deployment is hidden: no stacks, runs, containers, proposals or settings of the deploy service instances. A deploy service that " +
			"is set up keeps running and keeps deploying on its schedule, and nothing is removed.",
		textAreaProblem: "The choice of this host cannot be used: %s. The file is left as it is. Fix it or move it aside.",
		textTitleAreas:  "Deployment",
		textAskAreaOff:  "Hide Deployment?",
		textWhatAreaOff: "The deploy service keeps running and keeps deploying on its schedule. Stacks, runs, containers, proposals and the settings of the " +
			"instances are only hidden; nothing is stopped or removed.",
		textWhatAreaOffNoService: "Stacks, runs, containers, proposals and the settings of the instances are hidden. Nothing is removed.",
		textAskAreaOn:            "Show Deployment?",
		textWhatAreaOn:           "Stacks, runs, containers, proposals and the settings of the instances are shown again.",
		textWhatAreaOnSetup: "Stacks, runs, containers, proposals and the settings of the instances are shown. No deploy service is set up yet, so the " +
			"setup follows.",
		textDoneAreaOff:     "Deployment is hidden.",
		textDoneAreaOn:      "Deployment is shown.",
		textOvDeploymentOff: "hidden, see Platform > Areas",
	}
}

func areasGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAreas:       "Bereiche",
		textKeyAreaOff:      "ausblenden",
		textKeyAreaOn:       "einblenden",
		textAreaDeployment:  "Deployment",
		textAreaOn:          "eingeblendet",
		textAreaOff:         "ausgeblendet",
		textAreaUnusable:    "Datei nicht nutzbar",
		textAreaOnBody:      "Deployment ist eingeblendet: Stacks, Läufe, Container, Vorschläge und die Einstellungen der Instanzen des Deploy-Dienstes.",
		textAreaOnNoService: "Es ist noch kein Deploy-Dienst eingerichtet; Deployment > Stacks bietet die Einrichtung an.",
		textAreaOffBody: "Deployment ist ausgeblendet: keine Stacks, Läufe, Container, Vorschläge und keine Einstellungen der Instanzen des Deploy-Dienstes. Ein " +
			"eingerichteter Deploy-Dienst läuft weiter und deployt im Zeitplan, und nichts wird entfernt.",
		textAreaProblem: "Die Wahl dieses Hosts ist nicht nutzbar: %s. Die Datei bleibt, wie sie ist. Behebe das oder lege sie beiseite.",
		textTitleAreas:  "Deployment",
		textAskAreaOff:  "Deployment ausblenden?",
		textWhatAreaOff: "Der Deploy-Dienst läuft weiter und deployt im Zeitplan. Stacks, Läufe, Container, Vorschläge und die Einstellungen der Instanzen " +
			"werden nur ausgeblendet; nichts wird gestoppt oder entfernt.",
		textWhatAreaOffNoService: "Stacks, Läufe, Container, Vorschläge und die Einstellungen der Instanzen werden ausgeblendet. Nichts wird entfernt.",
		textAskAreaOn:            "Deployment einblenden?",
		textWhatAreaOn:           "Stacks, Läufe, Container, Vorschläge und die Einstellungen der Instanzen werden wieder eingeblendet.",
		textWhatAreaOnSetup: "Stacks, Läufe, Container, Vorschläge und die Einstellungen der Instanzen werden eingeblendet. Es ist noch kein Deploy-Dienst " +
			"eingerichtet, daher folgt die Einrichtung.",
		textDoneAreaOff:     "Deployment ist ausgeblendet.",
		textDoneAreaOn:      "Deployment ist eingeblendet.",
		textOvDeploymentOff: "ausgeblendet, siehe Plattform > Bereiche",
	}
}
