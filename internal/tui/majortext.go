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
)

func majorEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyMajor:         "Update to major",
		textAvailUpdateMajor: "%s · Major %s",
		textAskMajor:         "Update %s to major version %s?",
		textWhatMajorStep:    "One time only: the stack goes through every major version on the way, one run per step (update.major stepwise). ",
		textWhatMajorDirect:  "One time only: the stack jumps to the major version in one step (update.major direct). ",
		textMajorTarget:      "%s -> %s",
		textMajorObserve:     "Watch the stack afterwards: a failure within the observation time rolls the update back, and a migration after a major version may fail late. The ceiling in the update rules stays as it is.",
	}
}

func majorGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyMajor:         "Auf Major aktualisieren",
		textAvailUpdateMajor: "%s · Major %s",
		textAskMajor:         "%s auf die Major-Version %s aktualisieren?",
		textWhatMajorStep:    "Nur dieses eine Mal: Der Stack geht über jede Major-Version auf dem Weg, ein Lauf je Schritt (update.major stepwise). ",
		textWhatMajorDirect:  "Nur dieses eine Mal: Der Stack springt in einem Schritt auf die Major-Version (update.major direct). ",
		textMajorTarget:      "%s -> %s",
		textMajorObserve:     "Beobachte den Stack danach: Ein Ausfall in der Beobachtungszeit setzt das Update zurück, und eine Migration nach einer Major-Version kann spät fehlschlagen. Die Obergrenze in den Update-Regeln bleibt unverändert.",
	}
}
