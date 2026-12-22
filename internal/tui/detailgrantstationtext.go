package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of grants of control stations, on the stack detail.
const (
	textColGrantHolder           kittui.TextID = "col.grantholder"
	textGrantStation             kittui.TextID = "grant.station"
	textGrantAll                 kittui.TextID = "grant.all"
	textGrantKeyChanged          kittui.TextID = "grant.keychanged"
	textGrantNotCoupled          kittui.TextID = "grant.notcoupled"
	textGrantsStationsUnread     kittui.TextID = "grants.stationsunread"
	textHintGrantKey             kittui.TextID = "hint.grantkey"
	textProblemGrantKeyUser      kittui.TextID = "problem.grantkeyuser"
	textGrantLeadKey             kittui.TextID = "grant.leadkey"
	textAskGrantAddStation       kittui.TextID = "ask.grantaddstation"
	textAskGrantRemoveStation    kittui.TextID = "ask.grantremovestation"
	textAskGrantRemoveAll        kittui.TextID = "ask.grantremoveall"
	textWhatGrantRemoveStation   kittui.TextID = "what.grantremovestation"
	textDoneGrantAddedStation    kittui.TextID = "done.grantaddedstation"
	textDoneGrantReplacedStation kittui.TextID = "done.grantreplacedstation"
	textDoneGrantRemovedStation  kittui.TextID = "done.grantremovedstation"
	textDoneGrantAll             kittui.TextID = "done.grantall"
	textDoneGrantRemovedAll      kittui.TextID = "done.grantremovedall"
	textGrantsNoteStation        kittui.TextID = "grants.notestation"
)

func stationGrantEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColGrantHolder:           "who",
		textGrantStation:             "control station %s",
		textGrantAll:                 "all actions on all stacks",
		textGrantKeyChanged:          "invalid: the key changed",
		textGrantNotCoupled:          "invalid: not coupled",
		textGrantsStationsUnread:     "The control stations cannot be read, so only users are offered: %s",
		textHintGrantKey:             "Only for a control station: read it on the station itself (station_key of 'qhost control allowed'), not from this host.",
		textGrantsNoteStation:        "A grant of a control station applies to the station with its key.",
		textProblemGrantKeyUser:      "A fingerprint belongs to a control station only; leave it empty for a user.",
		textGrantLeadKey:             "For the key %s only.",
		textAskGrantAddStation:       "Allow the control station %s to %s (%s) without an approval?",
		textAskGrantRemoveStation:    "Withdraw the grant of the control station %s to %s (%s)?",
		textAskGrantRemoveAll:        "Withdraw the grant of the control station %s for all stacks of %s?",
		textWhatGrantRemoveStation:   "The control station needs an approval for this again.",
		textDoneGrantAddedStation:    "The control station %s may now %s (%s) without an approval.",
		textDoneGrantReplacedStation: "The grant of the control station %s to %s (%s) was replaced.",
		textDoneGrantRemovedStation:  "The grant of the control station %s to %s (%s) was withdrawn.",
		textDoneGrantAll:             "The control station %s may now run every action on all stacks of this engine without an approval.",
		textDoneGrantRemovedAll:      "The grant of the control station %s for all stacks was withdrawn.",
	}
}

func stationGrantGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColGrantHolder:           "wer",
		textGrantStation:             "Leitstelle %s",
		textGrantAll:                 "alle Aktionen an allen Stacks",
		textGrantKeyChanged:          "ungültig: Schlüssel getauscht",
		textGrantNotCoupled:          "ungültig: nicht gekoppelt",
		textGrantsStationsUnread:     "Die Leitstellen lassen sich nicht lesen, deshalb stehen nur Benutzer zur Wahl: %s",
		textHintGrantKey:             "Nur für eine Leitstelle: Lies ihn auf der Leitstelle selbst ab (station_key von 'qhost control allowed'), nicht von diesem Host.",
		textGrantsNoteStation:        "Die Freigabe einer Leitstelle gilt für diese Leitstelle mit ihrem Schlüssel.",
		textProblemGrantKeyUser:      "Ein Fingerabdruck gehört nur zu einer Leitstelle. Lass das Feld bei einem Benutzer leer.",
		textGrantLeadKey:             "Nur für den Schlüssel %s.",
		textAskGrantAddStation:       "Die Leitstelle %s erlauben: %s (%s), ohne Freigabe?",
		textAskGrantRemoveStation:    "Der Leitstelle %s die Freigabe entziehen: %s (%s)?",
		textAskGrantRemoveAll:        "Der Leitstelle %s die Freigabe für alle Stacks von %s entziehen?",
		textWhatGrantRemoveStation:   "Die Leitstelle braucht dafür wieder eine Freigabe.",
		textDoneGrantAddedStation:    "Die Leitstelle %s darf jetzt ohne Freigabe: %s (%s).",
		textDoneGrantReplacedStation: "Die Freigabe der Leitstelle %s für %s (%s) wurde ersetzt.",
		textDoneGrantRemovedStation:  "Die Freigabe der Leitstelle %s für %s (%s) wurde entzogen.",
		textDoneGrantAll:             "Die Leitstelle %s darf jetzt alle Aktionen an allen Stacks dieser Engine ohne Freigabe ausführen.",
		textDoneGrantRemovedAll:      "Die Freigabe der Leitstelle %s für alle Stacks wurde entzogen.",
	}
}
