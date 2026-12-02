package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of quitting: the question where something would be lost and the lines after the end.
const (
	textTitleQuit     kittui.TextID = "title.quit"
	textAskQuit       kittui.TextID = "ask.quit"
	textWhatQuit      kittui.TextID = "what.quit"
	textAnswerQuit    kittui.TextID = "answer.quit"
	textAnswerStay    kittui.TextID = "answer.stay"
	textQuitForm      kittui.TextID = "quit.form"
	textQuitRest      kittui.TextID = "quit.rest"
	textQuitRoot      kittui.TextID = "quit.root"
	textQuitWrite     kittui.TextID = "quit.write"
	textQuitGoesOn    kittui.TextID = "quit.goeson"
	textQuitNotRun    kittui.TextID = "quit.notrun"
	textQuitRootNote  kittui.TextID = "quit.rootnote"
	textQuitWriteNote kittui.TextID = "quit.writenote"
)

func quitEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleQuit:  "Quit",
		textAskQuit:    "Quit anyway?",
		textWhatQuit:   "Quitting now loses or breaks off what is listed.",
		textAnswerQuit: "Quit",
		textAnswerStay: "Stay",
		textQuitForm:   "The open form has changes that are not saved. They are lost.",
		textQuitRest:   "Stacks the action %s has not started yet: %d. Without the interface they do not start.",
		textQuitRoot: "A command run as root is still under way. Quitting can break it off. A change of the host " +
			"that breaks off stays pending in sudo qhost host journal.",
		textQuitWrite:  "A change started here is still under way, possibly in several steps. Quitting can leave it half done.",
		textQuitGoesOn: "The action %s on %s goes on in the deploy service. Follow it with: %s",
		textQuitNotRun: "The action %s did not start on: %s",
		textQuitRootNote: "A command run as root was still under way and may have broken off. sudo qhost host journal " +
			"shows a change of the host that did not finish as pending.",
		textQuitWriteNote: "A change started in the interface was still under way and may be half done. Check its result " +
			"before you repeat it.",
	}
}

func quitGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTitleQuit:  "Beenden",
		textAskQuit:    "Trotzdem beenden?",
		textWhatQuit:   "Das Beenden verliert oder bricht ab, was hier steht.",
		textAnswerQuit: "Beenden",
		textAnswerStay: "Bleiben",
		textQuitForm:   "Das offene Formular hat Änderungen, die nicht gespeichert sind. Sie gehen verloren.",
		textQuitRest:   "Stacks, die die Aktion %s noch nicht gestartet hat: %d. Ohne die Oberfläche starten sie nicht.",
		textQuitRoot: "Ein Befehl als root läuft noch. Das Beenden kann ihn abbrechen. Eine abgebrochene Änderung am Host " +
			"bleibt in sudo qhost host journal als pending stehen.",
		textQuitWrite:  "Eine hier gestartete Änderung läuft noch, womöglich in mehreren Schritten. Das Beenden kann sie halb fertig zurücklassen.",
		textQuitGoesOn: "Die Aktion %s für %s läuft im Deploy-Dienst weiter. Verfolgen mit: %s",
		textQuitNotRun: "Die Aktion %s ist nicht mehr gestartet für: %s",
		textQuitRootNote: "Ein Befehl als root lief noch und ist womöglich abgebrochen. sudo qhost host journal zeigt eine " +
			"nicht beendete Änderung am Host als pending.",
		textQuitWriteNote: "Eine in der Oberfläche gestartete Änderung lief noch und ist womöglich halb fertig. Prüfen Sie ihr " +
			"Ergebnis, bevor Sie sie wiederholen.",
	}
}
