package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the one-time update to a newer major version.
const (
	textKeyMajor         kittui.TextID = "key.major"
	textAvailUpdateMajor kittui.TextID = "avail.updatemajor"
	textAskMajor         kittui.TextID = "ask.major"
	textWhatMajorStep    kittui.TextID = "what.major.stepwise"
	textWhatMajorDirect  kittui.TextID = "what.major.direct"
	textMajorTarget      kittui.TextID = "major.target"
	textMajorObserve     kittui.TextID = "major.observe"
	textDetailMajor      kittui.TextID = "detail.major"
	textMajorForeign     kittui.TextID = "major.foreign"
	textMajorNoExcerpt   kittui.TextID = "major.noexcerpt"
	textMajorUnread      kittui.TextID = "major.unread"
	textMajorProofNone   kittui.TextID = "major.proof.none"
	textMajorProofHTTP   kittui.TextID = "major.proof.http"
	textMajorProofText   kittui.TextID = "major.proof.contains"
)

func majorEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyMajor:         "Update to newest",
		textAvailUpdateMajor: "%s · newer %s",
		textAskMajor:         "Update %s to version %s?",
		textWhatMajorStep:    "One time only: the stack goes through every major version on the way, one run per step (update.major stepwise). ",
		textWhatMajorDirect:  "One time only: the stack jumps to the major version in one step (update.major direct). ",
		textMajorTarget:      "%s -> %s",
		textMajorObserve:     "Watch the stack afterwards: a failure within the observation time rolls the update back, and a migration after a major version may fail late. The ceiling in the update rules stays as it is.",
		textDetailMajor:      "Major",
		textMajorForeign:     "From the release notes, written by the project and not checked by Qatlas Host:",
		textMajorNoExcerpt:   "No excerpt: the notes name no breaking change or migration. Read the full notes.",
		textMajorUnread:      "Release notes not read.",
		textMajorProofNone:   "The check of this stack only proves that the containers run. A success does not prove a working migration.",
		textMajorProofHTTP:   "The HTTP check of this stack only proves that %s answers.",
		textMajorProofText:   "The HTTP check of this stack only proves that %s contains \"%s\".",
	}
}

func majorGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyMajor:         "Auf neueste aktualisieren",
		textAvailUpdateMajor: "%s · neuer %s",
		textAskMajor:         "%s auf die Version %s aktualisieren?",
		textWhatMajorStep:    "Nur dieses eine Mal: Der Stack geht über jede Major-Version auf dem Weg, ein Lauf je Schritt (update.major stepwise). ",
		textWhatMajorDirect:  "Nur dieses eine Mal: Der Stack springt in einem Schritt auf die Major-Version (update.major direct). ",
		textMajorTarget:      "%s -> %s",
		textMajorObserve:     "Beobachte den Stack danach: Ein Ausfall in der Beobachtungszeit setzt das Update zurück, und eine Migration nach einer Major-Version kann spät fehlschlagen. Die Obergrenze in den Update-Regeln bleibt unverändert.",
		textDetailMajor:      "Major",
		textMajorForeign:     "Aus den Release-Notes, vom Projekt verfasst und von Qatlas Host nicht geprüft:",
		textMajorNoExcerpt:   "Kein Auszug: Die Notes nennen weder einen Breaking Change noch eine Migration. Lies die vollständigen Notes.",
		textMajorUnread:      "Release-Notes nicht gelesen.",
		textMajorProofNone:   "Die Prüfung dieses Stacks belegt nur, dass die Container laufen. Ein Erfolg belegt keine gelungene Migration.",
		textMajorProofHTTP:   "Die HTTP-Prüfung dieses Stacks belegt nur, dass %s antwortet.",
		textMajorProofText:   "Die HTTP-Prüfung dieses Stacks belegt nur, dass %s den Text \"%s\" enthält.",
	}
}
