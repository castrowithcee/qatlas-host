package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the suggested HTTP check in the check form.
const (
	textKeyCheckProbe      kittui.TextID = "key.checkprobe"
	textFieldSuggest       kittui.TextID = "field.checksuggest"
	textHintSuggest        kittui.TextID = "hint.checksuggest"
	textSuggestNone        kittui.TextID = "check.suggestnone"
	textSuggestChoice      kittui.TextID = "check.suggestchoice"
	textSuggestWeakMark    kittui.TextID = "check.suggestweakmark"
	textSuggestHead        kittui.TextID = "check.suggesthead"
	textSuggestItem        kittui.TextID = "check.suggestitem"
	textSuggestTexts       kittui.TextID = "check.suggesttexts"
	textSuggestWeak        kittui.TextID = "check.suggestweak"
	textSuggestBusy        kittui.TextID = "check.suggestbusy"
	textSuggestHelp        kittui.TextID = "check.suggesthelp"
	textSuggestProbeFailed kittui.TextID = "check.suggestprobefailed"
	textSuggestNoProbe     kittui.TextID = "check.suggestnoprobe"
	textProbeStatus        kittui.TextID = "check.probestatus"
	textProbeNoAnswer      kittui.TextID = "check.probenoanswer"
	textProbeFailed        kittui.TextID = "check.probefailed"
	textProbeFound         kittui.TextID = "check.probefound"
	textProbeMissing       kittui.TextID = "check.probemissing"
	textProbeExcluded      kittui.TextID = "check.probeexcluded"
	textProbeNotExcluded   kittui.TextID = "check.probenotexcluded"
	textProbeMatches       kittui.TextID = "check.probematches"
	textProbeDiffers       kittui.TextID = "check.probediffers"
)

func checkSuggestEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCheckProbe:      "ask once",
		textFieldSuggest:       "Suggested check",
		textHintSuggest:        "Choose a suggestion to fill the fields above with it. Nothing is saved until you save the form.",
		textSuggestNone:        "none",
		textSuggestChoice:      "%s, port %d, %s",
		textSuggestWeakMark:    "(weak)",
		textSuggestHead:        "Suggested HTTP check, not saved",
		textSuggestItem:        "Service %s, port %d, path %s, status %d.",
		textSuggestTexts:       "With a text check.",
		textSuggestWeak:        "Weak: the image is not known, so this only shows that something answers, not that the application is ready.",
		textSuggestBusy:        "Asking the container once ...",
		textSuggestHelp:        "%s asks the container of the stack once for the chosen suggestion and shows the status and whether the texts were found, never the answer. Choose it in the last field to fill the form.",
		textSuggestProbeFailed: "The request could not be made: %s",
		textSuggestNoProbe:     "The service gave no result for this suggestion.",
		textProbeStatus:        "Asked: status %d",
		textProbeNoAnswer:      "Asked: no answer",
		textProbeFailed:        "Asked: no answer (%s)",
		textProbeFound:         "text found",
		textProbeMissing:       "text not found",
		textProbeExcluded:      "excluded text present",
		textProbeNotExcluded:   "excluded text absent",
		textProbeMatches:       "as expected",
		textProbeDiffers:       "not as expected",
	}
}

func checkSuggestGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCheckProbe:      "einmal abfragen",
		textFieldSuggest:       "Vorgeschlagene Prüfung",
		textHintSuggest:        "Wähle einen Vorschlag, um die Felder oben damit zu füllen. Erst das Speichern des Formulars übernimmt ihn.",
		textSuggestNone:        "keiner",
		textSuggestChoice:      "%s, Port %d, %s",
		textSuggestWeakMark:    "(schwach)",
		textSuggestHead:        "Vorgeschlagene HTTP-Prüfung, nicht gespeichert",
		textSuggestItem:        "Dienst %s, Port %d, Pfad %s, Status %d.",
		textSuggestTexts:       "Mit Textprüfung.",
		textSuggestWeak:        "Schwach: das Image ist nicht bekannt, die Prüfung zeigt nur, dass etwas antwortet, nicht dass die Anwendung bereit ist.",
		textSuggestBusy:        "Frage den Container einmal ab ...",
		textSuggestHelp:        "%s fragt den Container des Stacks einmal nach dem gewählten Vorschlag und zeigt Status und ob die Texte gefunden wurden, nie die Antwort. Wähle ihn im letzten Feld, um das Formular zu füllen.",
		textSuggestProbeFailed: "Die Abfrage war nicht möglich: %s",
		textSuggestNoProbe:     "Der Dienst gab für diesen Vorschlag kein Ergebnis.",
		textProbeStatus:        "Abgefragt: Status %d",
		textProbeNoAnswer:      "Abgefragt: keine Antwort",
		textProbeFailed:        "Abgefragt: keine Antwort (%s)",
		textProbeFound:         "Text gefunden",
		textProbeMissing:       "Text nicht gefunden",
		textProbeExcluded:      "ausgeschlossener Text vorhanden",
		textProbeNotExcluded:   "ausgeschlossener Text nicht vorhanden",
		textProbeMatches:       "wie erwartet",
		textProbeDiffers:       "nicht wie erwartet",
	}
}
