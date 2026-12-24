package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the collections of the Software area.
const (
	textColCollection  kittui.TextID = "software.col.collection"
	textColDoInstall   kittui.TextID = "software.col.do.install"
	textColDoTakeOver  kittui.TextID = "software.col.do.takeover"
	textColDoKeep      kittui.TextID = "software.col.do.keep"
	textColChoice      kittui.TextID = "software.col.choice"
	textColNote        kittui.TextID = "software.col.note"
	textColSteps       kittui.TextID = "software.col.steps"
	textTitleCollect   kittui.TextID = "title.collection"
	textLeadCollect    kittui.TextID = "software.col.lead"
	textAskCollect     kittui.TextID = "ask.col.install"
	textColConsequence kittui.TextID = "software.col.consequence"
	textColStepLine    kittui.TextID = "software.col.stepline"
)

func collectionEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColCollection: "collection",
		textColDoInstall:  "will be installed",
		textColDoTakeOver: "is there and will be taken over, nothing is replaced",
		textColDoKeep:     "is led by Qatlas Host and stays as it is",
		textColChoice:     "%s, your choice: %s",
		textColNote: "A collection sets up several recipes with one confirmation, in this order. Each one is its own change with its own journal entry: " +
			"if one stops, the ones before it stay and the report names the one that stopped.",
		textColSteps:       "In this order",
		textTitleCollect:   "Set up %s",
		textLeadCollect:    "Choose the reverse proxy and set it up. Saving shows every step and the exact commands before anything runs.",
		textAskCollect:     "Set up %s?",
		textColConsequence: "Each step is its own change: Host > Changes takes each one back on its own. If a step stops, the steps before it stay.",
		textColStepLine:    "%d. %s: %s",
	}
}

func collectionGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColCollection: "Sammlung",
		textColDoInstall:  "wird installiert",
		textColDoTakeOver: "ist da und wird übernommen, nichts wird ersetzt",
		textColDoKeep:     "wird von Qatlas Host geführt und bleibt, wie es ist",
		textColChoice:     "%s, nach deiner Wahl: %s",
		textColNote: "Eine Sammlung richtet mehrere Rezepte mit einer Bestätigung ein, in dieser Reihenfolge. Jedes ist eine eigene Änderung mit eigenem Journaleintrag: " +
			"Bricht eines ab, bleiben die davor bestehen, und der Bericht nennt das abgebrochene.",
		textColSteps:       "In dieser Reihenfolge",
		textTitleCollect:   "%s einrichten",
		textLeadCollect:    "Wähle den Reverse-Proxy und richte ihn ein. Speichern zeigt jeden Schritt und die genauen Befehle, bevor etwas läuft.",
		textAskCollect:     "%s einrichten?",
		textColConsequence: "Jeder Schritt ist eine eigene Änderung: Host > Änderungen macht jeden einzeln rückgängig. Bricht ein Schritt ab, bleiben die davor bestehen.",
		textColStepLine:    "%d. %s: %s",
	}
}
