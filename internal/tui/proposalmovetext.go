package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kind source-move.
const (
	textPropKindMove       kittui.TextID = "prop.kind.move"
	textPropMoveWhat       kittui.TextID = "prop.move.what"
	textPropMoveDown       kittui.TextID = "prop.move.down"
	textPropMoveReach      kittui.TextID = "prop.move.reach"
	textAskProposalMove    kittui.TextID = "ask.propmove"
	textWhatProposalMove   kittui.TextID = "what.propmove"
	textDonePropMove       kittui.TextID = "done.propmove"
	textPropMoveFieldStack kittui.TextID = "prop.move.stack"
	textPropMoveFolder     kittui.TextID = "prop.move.folder"
	textPropMoveSource     kittui.TextID = "prop.move.source"
	textPropMoveTarget     kittui.TextID = "prop.move.target"
)

func proposalMoveEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindMove:       "move into a source",
		textPropMoveFieldStack: "stack: %s",
		textPropMoveFolder:     "folder: %s",
		textPropMoveSource:     "source: %s",
		textPropMoveTarget:     "target: %s",
		textPropMoveWhat:       "The project %s moves from %s into the source %s and gets the folder %s.",
		textPropMoveDown:       "While it moves it is stopped for a short time, then started again from the new folder. If a step fails, everything is taken back.",
		textPropMoveReach:      "It publishes port 80 or 443. Other stacks that are reached through it may not be reachable while it moves.",
		textAskProposalMove:    "Approve proposal %s and move the project %s now?",
		textWhatProposalMove: "Yes runs the command shown. It marks the proposal as approved, checks the folder and the source again, and then moves the project the way sudo qhost source move does, " +
			"with its way back. The project is down meanwhile. If the folder or the source changed since the proposal was submitted, nothing is moved.",
		textDonePropMove: "The project %s is moved into the source.",
	}
}

func proposalMoveGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindMove:       "Umzug in eine Quelle",
		textPropMoveFieldStack: "Stack: %s",
		textPropMoveFolder:     "Ordner: %s",
		textPropMoveSource:     "Quelle: %s",
		textPropMoveTarget:     "Ziel: %s",
		textPropMoveWhat:       "Das Projekt %s zieht von %s in die Quelle %s um und bekommt den Ordner %s.",
		textPropMoveDown:       "Beim Umzug wird es kurz gestoppt und danach aus dem neuen Ordner wieder gestartet. Schlägt ein Schritt fehl, wird alles zurückgenommen.",
		textPropMoveReach:      "Es veröffentlicht Port 80 oder 443. Andere Stacks, die über es erreichbar sind, sind während des Umzugs eventuell nicht erreichbar.",
		textAskProposalMove:    "Vorschlag %s freigeben und das Projekt %s jetzt umziehen?",
		textWhatProposalMove: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben, prüft Ordner und Quelle noch einmal und zieht das Projekt dann so um wie sudo qhost source move, " +
			"mit dem Weg zurück. Das Projekt steht währenddessen still. Haben sich Ordner oder Quelle seit dem Einreichen geändert, wird nichts umgezogen.",
		textDonePropMove: "Das Projekt %s ist in die Quelle umgezogen.",
	}
}
