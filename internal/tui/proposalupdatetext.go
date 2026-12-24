package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kind update-version.
const (
	textPropKindUpdate           kittui.TextID = "prop.kind.update"
	textPropUpdateVariable       kittui.TextID = "prop.update.variable"
	textPropUpdateMove           kittui.TextID = "prop.update.move"
	textPropUpdateAbove          kittui.TextID = "prop.update.above"
	textPropUpdateStructure      kittui.TextID = "prop.update.structure"
	textPropUpdateWithin         kittui.TextID = "prop.update.within"
	textPropUpdateSteps          kittui.TextID = "prop.update.steps"
	textPropUpdateNotes          kittui.TextID = "prop.update.notes"
	textPropUpdateNotesSource    kittui.TextID = "prop.update.notessource"
	textPropUpdateNoNotes        kittui.TextID = "prop.update.nonotes"
	textPropUpdateChangedVersion kittui.TextID = "prop.update.changed.version"
	textPropUpdateChangedHead    kittui.TextID = "prop.update.changed.head"
	textAskProposalUpdate        kittui.TextID = "ask.propupdate"
	textWhatProposalUpdateSudo   kittui.TextID = "what.propupdate.sudo"
	textDonePropUpdate           kittui.TextID = "done.propupdate"
)

func proposalUpdateEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindUpdate:      "update to a version",
		textPropUpdateVariable:  "variable: %s",
		textPropUpdateMove:      "move: %s -> %s",
		textPropUpdateAbove:     "!! This version is above the ceiling of the stack. The update rules would not take it on their own.",
		textPropUpdateStructure: "!! Qatlas Host does not detect changes in how the app is built or configured, such as new settings, renamed volumes or a changed database. Read the release notes before you approve.",
		textPropUpdateWithin:    "This version is within the ceiling of the stack.",
		textPropUpdateSteps: "Steps: the new version is pulled, the stack is stopped and backed up if it has backup rules, the change of the .env file is committed and pushed, " +
			"then the stack is started and checked. A step that fails is rolled back.",
		textPropUpdateNotes:          "release notes: %s",
		textPropUpdateNotesSource:    "release notes: none found, the source is %s",
		textPropUpdateNoNotes:        "release notes: none found",
		textPropUpdateChangedVersion: "The variable no longer has the version this proposal was made for. The proposal cannot be approved. Reject it and ask for a new one.",
		textPropUpdateChangedHead:    "The repository is no longer at the commit this proposal was made for. The proposal cannot be approved. Reject it and ask for a new one.",
		textAskProposalUpdate:        "Approve proposal %s and update the stack %s to this version?",
		textWhatProposalUpdateSudo: "Yes runs the command shown. It checks the version and the commit again, marks the proposal as approved and then runs the update, the way qhost stack update --version does. " +
			"It refuses and applies nothing if the proposal is not the one you see. The result is kept on the proposal.",
		textDonePropUpdate: "The stack %s is updated: %s is now at %s.",
	}
}

func proposalUpdateGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindUpdate:      "Update auf eine Version",
		textPropUpdateVariable:  "Variable: %s",
		textPropUpdateMove:      "Wechsel: %s -> %s",
		textPropUpdateAbove:     "!! Diese Version liegt über der Obergrenze des Stacks. Die Update-Regeln würden sie von allein nicht nehmen.",
		textPropUpdateStructure: "!! Qatlas Host erkennt keine Änderungen daran, wie die App aufgebaut oder konfiguriert ist, etwa neue Einstellungen, umbenannte Volumes oder eine geänderte Datenbank. Lies die Release Notes, bevor du freigibst.",
		textPropUpdateWithin:    "Diese Version liegt innerhalb der Obergrenze des Stacks.",
		textPropUpdateSteps: "Schritte: Die neue Version wird geholt, der Stack wird gestoppt und gesichert, wenn er Backup-Regeln hat, die Änderung der .env-Datei wird committet und gepusht, " +
			"dann wird der Stack gestartet und geprüft. Ein Schritt, der fehlschlägt, wird zurückgesetzt.",
		textPropUpdateNotes:          "Release Notes: %s",
		textPropUpdateNotesSource:    "Release Notes: keine gefunden, die Quelle ist %s",
		textPropUpdateNoNotes:        "Release Notes: keine gefunden",
		textPropUpdateChangedVersion: "Die Variable hat nicht mehr die Version, für die dieser Vorschlag gemacht wurde. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab und bitte um einen neuen.",
		textPropUpdateChangedHead:    "Das Repository steht nicht mehr auf dem Commit, für den dieser Vorschlag gemacht wurde. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab und bitte um einen neuen.",
		textAskProposalUpdate:        "Vorschlag %s freigeben und den Stack %s auf diese Version aktualisieren?",
		textWhatProposalUpdateSudo: "Ja führt den gezeigten Befehl aus. Er prüft Version und Commit noch einmal, markiert den Vorschlag als freigegeben und führt dann das Update aus, so wie qhost stack update --version es ausführt. " +
			"Er lehnt ab und wendet nichts an, wenn der Vorschlag nicht der gezeigte ist. Das Ergebnis bleibt am Vorschlag.",
		textDonePropUpdate: "Der Stack %s ist aktualisiert: %s steht jetzt auf %s.",
	}
}
