package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Unusual activity page. The kind texts are looked up by their prefix and the kind the security watch
// reports.
const (
	textPageAnomalies kittui.TextID = "page.anomalies"
	textKeyKnown      kittui.TextID = "key.known"
	textTitleKnown    kittui.TextID = "title.known"
	textAskKnown      kittui.TextID = "ask.known"
	textWhatKnown     kittui.TextID = "what.known"
	textAnoColWhat    kittui.TextID = "ano.col.what"
	textAnoColFrom    kittui.TextID = "ano.col.from"
	textAnoColKnown   kittui.TextID = "ano.col.known"
	textAnoEmpty      kittui.TextID = "ano.empty"
	textAnoExplain    kittui.TextID = "ano.explain"
	textAnoAttempts   kittui.TextID = "ano.attempts"
	textAnoMarked     kittui.TextID = "ano.marked"
	textAnoNotAdmin   kittui.TextID = "ano.notadmin"
	textAnoNoChannel  kittui.TextID = "ano.nochannel"
	textAnoFailed     kittui.TextID = "ano.failed"
	textAnoKind       kittui.TextID = "ano.kind."
)

func anomaliesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAnomalies:                "Unusual activity",
		textKeyKnown:                     "mark known",
		textTitleKnown:                   "Mark as known",
		textAskKnown:                     "Mark %s as a place you know? A later login from there is no longer reported as new.",
		textWhatKnown:                    "sudo asks for your password. Qatlas Host only adds this address to its list of known places.",
		textAnoColWhat:                   "what happened",
		textAnoColFrom:                   "from or detail",
		textAnoColKnown:                  "known place",
		textAnoEmpty:                     "Nothing unusual was found.",
		textAnoExplain:                   "Every minute Qatlas Host looks for unusual logins, new administrators, new SSH keys and newly opened ports, and sends each finding to your notification channels.",
		textAnoAttempts:                  "%d attempts",
		textAnoMarked:                    "%s is a known place now.",
		textAnoNotAdmin:                  "Only administrators (the group qhost) may read this.",
		textAnoNoChannel:                 "This interface has no way to reach the host service.",
		textAnoFailed:                    "The findings could not be read: %s",
		textAnoKind + "login-new-origin": "login from a new place",
		textAnoKind + "login-root":       "login as root",
		textAnoKind + "login-failures":   "many failed logins",
		textAnoKind + "admin-added":      "new administrator",
		textAnoKind + "ssh-key-added":    "new SSH key",
		textAnoKind + "port-opened":      "new open port",
	}
}

func anomaliesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAnomalies:                "Auffälligkeiten",
		textKeyKnown:                     "als bekannt markieren",
		textTitleKnown:                   "Als bekannt markieren",
		textAskKnown:                     "%s als bekannten Ort markieren? Eine spätere Anmeldung von dort wird nicht mehr als neu gemeldet.",
		textWhatKnown:                    "sudo fragt nach deinem Passwort. Qatlas Host trägt nur diese Adresse in seine Liste bekannter Orte ein.",
		textAnoColWhat:                   "was geschah",
		textAnoColFrom:                   "von oder Detail",
		textAnoColKnown:                  "bekannter Ort",
		textAnoEmpty:                     "Nichts Auffälliges gefunden.",
		textAnoExplain:                   "Qatlas Host sucht jede Minute nach auffälligen Anmeldungen, neuen Administratoren, neuen SSH-Schlüsseln und neu geöffneten Ports und schickt jeden Fund an deine Benachrichtigungskanäle.",
		textAnoAttempts:                  "%d Versuche",
		textAnoMarked:                    "%s ist jetzt ein bekannter Ort.",
		textAnoNotAdmin:                  "Nur Administratoren (die Gruppe qhost) dürfen das lesen.",
		textAnoNoChannel:                 "Diese Oberfläche hat keinen Weg zum Host-Dienst.",
		textAnoFailed:                    "Die Funde konnten nicht gelesen werden: %s",
		textAnoKind + "login-new-origin": "Anmeldung von einem neuen Ort",
		textAnoKind + "login-root":       "Anmeldung als root",
		textAnoKind + "login-failures":   "viele fehlgeschlagene Anmeldungen",
		textAnoKind + "admin-added":      "neuer Administrator",
		textAnoKind + "ssh-key-added":    "neuer SSH-Schlüssel",
		textAnoKind + "port-opened":      "neuer offener Port",
	}
}
