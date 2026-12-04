package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kind rollback.
const (
	textPropKindRollback          kittui.TextID = "prop.kind.rollback"
	textPropRollbackRun           kittui.TextID = "prop.rollback.run"
	textPropRollbackSentence      kittui.TextID = "prop.rollback.sentence"
	textPropRollbackSteps         kittui.TextID = "prop.rollback.steps"
	textPropRollbackPinned        kittui.TextID = "prop.rollback.pinned"
	textPropRollbackChoose        kittui.TextID = "prop.rollback.choose"
	textPropRollbackNoRestore     kittui.TextID = "prop.rollback.norestore"
	textPropRollbackMoved         kittui.TextID = "prop.rollback.moved"
	textPropRollbackKeep          kittui.TextID = "prop.rollback.keep"
	textPropRollbackRestore       kittui.TextID = "prop.rollback.restore"
	textPropRollbackLoses         kittui.TextID = "prop.rollback.loses"
	textAskProposalRollback       kittui.TextID = "ask.proprollback"
	textAskProposalRollbackRun    kittui.TextID = "ask.proprollbackrun"
	textWhatRollbackChoice        kittui.TextID = "what.proprollback.choice"
	textWhatProposalRollback      kittui.TextID = "what.proprollback"
	textWhatProposalRollbackSudo  kittui.TextID = "what.proprollback.sudo"
	textAnswerRollbackKeepData    kittui.TextID = "answer.proprollback.keep"
	textAnswerRollbackRestoreData kittui.TextID = "answer.proprollback.restore"
)

func proposalRollbackEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindRollback:       "rollback",
		textPropRollbackRun:        "update run: %s",
		textPropRollbackSentence:   "The stack %s would go back to the state before the update run %s.",
		textPropRollbackSteps:      "These versions would be set:",
		textPropRollbackPinned:     "Afterwards the stack is pinned on these versions: no update and no maintenance window moves it on until you release it.",
		textPropRollbackChoose:     "You choose what happens to the data when you approve. The proposal holds no choice, and none is preselected.",
		textPropRollbackNoRestore:  "The data cannot be restored: there is no backup of that update to put back. Only Keep data is possible.",
		textPropRollbackMoved:      "The stack or the way back changed since the proposal was submitted. The proposal cannot be approved; reject it and ask for a new one.",
		textPropRollbackKeep:       "Keep data: the data stays as it is. The older version may not understand data that a newer one migrated.",
		textPropRollbackRestore:    "Restore data: the stack is stopped, its current data is backed up if it has backup rules, and the backup of that update is put back.",
		textPropRollbackLoses:      "!! Restoring discards everything written to the data since that update. This cannot be undone.",
		textAskProposalRollback:    "Approve proposal %s and set the stack %s back?",
		textAskProposalRollbackRun: "Approve proposal %s and set the stack %s back? It is pinned afterwards.",
		textWhatRollbackChoice:     "Choose what happens to the data. Cancel changes nothing.",
		textWhatProposalRollback: "Yes marks the proposal as approved and then sets the stack back to the versions shown with the data handling you chose, the way qhost stack rollback does. " +
			"Right before that the proposal and the way back are read again, and nothing is applied if either differs from what you saw. The result is kept on the proposal.",
		textWhatProposalRollbackSudo: "Yes runs the command shown. It marks the proposal as approved and then sets the stack back with the data handling you chose, the way qhost stack rollback does. " +
			"It refuses and applies nothing if the proposal or the way back is not the one you see. The result is kept on the proposal.",
		textAnswerRollbackKeepData:    "Keep data",
		textAnswerRollbackRestoreData: "Restore data",
	}
}

func proposalRollbackGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindRollback:       "Rückweg",
		textPropRollbackRun:        "Update-Lauf: %s",
		textPropRollbackSentence:   "Der Stack %s würde auf den Stand vor dem Update-Lauf %s zurückgehen.",
		textPropRollbackSteps:      "Diese Versionen würden gesetzt:",
		textPropRollbackPinned:     "Danach ist der Stack auf diesen Versionen festgehalten: Kein Update und kein Wartungsfenster bewegt ihn weiter, bis du ihn freigibst.",
		textPropRollbackChoose:     "Du wählst bei der Freigabe, was mit den Daten geschieht. Der Vorschlag enthält keine Wahl, und keine ist vorgewählt.",
		textPropRollbackNoRestore:  "Die Daten lassen sich nicht wiederherstellen: Es gibt kein Backup dieses Updates zum Einspielen. Nur Daten behalten ist möglich.",
		textPropRollbackMoved:      "Der Stack oder der Rückweg hat sich seit dem Einreichen geändert. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab und bitte um einen neuen.",
		textPropRollbackKeep:       "Daten behalten: Die Daten bleiben, wie sie sind. Die ältere Version versteht Daten, die eine neuere migriert hat, womöglich nicht.",
		textPropRollbackRestore:    "Daten wiederherstellen: Der Stack wird gestoppt, seine aktuellen Daten werden gesichert, wenn er Backup-Regeln hat, und das Backup dieses Updates wird eingespielt.",
		textPropRollbackLoses:      "!! Das Wiederherstellen verwirft alles, was seit diesem Update in die Daten geschrieben wurde. Das lässt sich nicht rückgängig machen.",
		textAskProposalRollback:    "Vorschlag %s freigeben und den Stack %s zurücksetzen?",
		textAskProposalRollbackRun: "Vorschlag %s freigeben und den Stack %s zurücksetzen? Danach ist er festgehalten.",
		textWhatRollbackChoice:     "Wähle, was mit den Daten geschieht. Abbrechen ändert nichts.",
		textWhatProposalRollback: "Ja markiert den Vorschlag als freigegeben und setzt dann den Stack mit der gewählten Datenbehandlung auf die gezeigten Versionen zurück, so wie qhost stack rollback es tut. " +
			"Direkt davor werden der Vorschlag und der Rückweg neu gelesen, und nichts wird angewendet, wenn eines von beiden vom Gezeigten abweicht. Das Ergebnis bleibt am Vorschlag.",
		textWhatProposalRollbackSudo: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben und setzt dann den Stack mit der gewählten Datenbehandlung zurück, so wie qhost stack rollback es tut. " +
			"Er lehnt ab und wendet nichts an, wenn der Vorschlag oder der Rückweg nicht der gezeigte ist. Das Ergebnis bleibt am Vorschlag.",
		textAnswerRollbackKeepData:    "Daten behalten",
		textAnswerRollbackRestoreData: "Daten wiederherstellen",
	}
}
