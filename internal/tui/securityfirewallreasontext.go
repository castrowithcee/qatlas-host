package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the form that saves the reason of a port where qhost does not lead the firewall.
const (
	textKeyFwReason       kittui.TextID = "key.fwreason"
	textTitleFwReason     kittui.TextID = "title.fwreason"
	textLeadFwReason      kittui.TextID = "lead.fwreason"
	textFieldFwReasonPort kittui.TextID = "field.fwreasonport"
	textHintFwReasonPort  kittui.TextID = "hint.fwreasonport"
	textAskFwReason       kittui.TextID = "ask.fwreason"
	textFwReadsOnlyRules  kittui.TextID = "fw.readsonlyrules"
)

func firewallReasonEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFwReason:      "port reason",
		textTitleFwReason:    "Why is this port open?",
		textFwReadsOnlyRules: "qhost does not lead this firewall, so it does not open or close ports. You can still note why a port is open: qhost keeps the note in its own file.",
		textLeadFwReason: "This firewall has no place for a note on a rule, so qhost saves your note in its own file, /etc/qhost/port-reasons.json. " +
			"Nothing in the firewall changes. Saving again for the same port replaces the note.",
		textFieldFwReasonPort: "Port",
		textHintFwReasonPort:  "A port that the page lists, with its note if it has one.",
		textAskFwReason:       "Save the reason for port %s (%s)? Reason: %s",
	}
}

func firewallReasonGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFwReason:      "Port-Grund",
		textTitleFwReason:    "Warum ist dieser Port offen?",
		textFwReadsOnlyRules: "qhost führt diese Firewall nicht und öffnet oder schließt darum keine Ports. Du kannst aber festhalten, warum ein Port offen ist: qhost bewahrt die Notiz in einer eigenen Datei auf.",
		textLeadFwReason: "Diese Firewall hat keinen Platz für eine Notiz an einer Regel, darum speichert qhost deine Notiz in seiner eigenen Datei /etc/qhost/port-reasons.json. " +
			"An der Firewall ändert sich nichts. Speicherst du für denselben Port erneut, ersetzt die neue Notiz die alte.",
		textFieldFwReasonPort: "Port",
		textHintFwReasonPort:  "Ein Port, den die Seite auflistet, mit seiner Notiz, falls er eine hat.",
		textAskFwReason:       "Den Grund für Port %s (%s) speichern? Grund: %s",
	}
}
