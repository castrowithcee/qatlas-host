package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

const (
	textTicked            kittui.TextID = "prop.ticked"
	textTitleBatchApprove kittui.TextID = "title.batchapprove"
	textTitleBatchReject  kittui.TextID = "title.batchreject"
	textTitleBatchResult  kittui.TextID = "title.batchresult"
	textAskBatchApprove   kittui.TextID = "ask.batchapprove"
	textAskBatchReject    kittui.TextID = "ask.batchreject"
	textAskBatchOne       kittui.TextID = "ask.batchapproveone"
	textAskBatchRejectOne kittui.TextID = "ask.batchrejectone"
	textWhatBatchApprove  kittui.TextID = "what.batchapprove"
	textWhatBatchOwn      kittui.TextID = "batch.what.own"
	textWhatBatchReject   kittui.TextID = "what.batchreject"
	textBatchNone         kittui.TextID = "batch.none"
	textBatchFrom         kittui.TextID = "batch.from"
	textBatchReason       kittui.TextID = "batch.reason"
	textBatchLeftOut      kittui.TextID = "batch.leftout"
	textBatchUnread       kittui.TextID = "batch.unread"
	textBatchNotOpen      kittui.TextID = "batch.notopen"
	textBatchChanged      kittui.TextID = "batch.changed"
	textBatchFree         kittui.TextID = "batch.free"
	textBatchInput        kittui.TextID = "batch.input"
	textBatchUnknown      kittui.TextID = "batch.unknown"
	textBatchFinished     kittui.TextID = "batch.finished"
	textBatchSum          kittui.TextID = "batch.sum"
	textBatchApproved     kittui.TextID = "batch.approved"
	textBatchRejected     kittui.TextID = "batch.rejected"
	textBatchFailed       kittui.TextID = "batch.failed"
	textBatchRefused      kittui.TextID = "batch.refused"
	textBatchSkipped      kittui.TextID = "batch.skipped"
	textBatchExcluded     kittui.TextID = "batch.excluded"
	textBatchNotTried     kittui.TextID = "batch.nottried"
)

func batchEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTicked:            "%d selected · open a proposal to see its full effect",
		textTitleBatchApprove: "Approve proposals",
		textTitleBatchReject:  "Reject proposals",
		textTitleBatchResult:  "Result of the proposals",
		textAskBatchApprove:   "Approve %d proposals, one after another?",
		textAskBatchReject:    "Reject %d proposals?",
		textAskBatchOne:       "Approve %d proposal?",
		textAskBatchRejectOne: "Reject %d proposal?",
		textWhatBatchApprove:  "Each one is applied as root in the order shown. The first failure stops the rest, which stays open.",
		textWhatBatchOwn:      "Each one is applied as root in the order shown. One that a safety rule refuses changes nothing, and the others still run. Any other failure stops the rest.",
		textWhatBatchReject:   "They are closed as rejected and nothing on the host changes. The reason, if you give one, is shown to the submitters.",
		textBatchNone:         "None of them can be decided here.",
		textBatchFrom:         "From %s",
		textBatchReason:       "Reason of the submitter: %s",
		textBatchLeftOut:      "%s: %s",
		textBatchUnread:       "cannot be read (%s)",
		textBatchNotOpen:      "not open any more",
		textBatchChanged:      "changed since you selected it",
		textBatchFree:         "not included, a free command is decided one at a time",
		textBatchInput:        "not included, approving it needs your input",
		textBatchUnknown:      "not included, open it to see why",
		textBatchFinished:     "The sequence has ended.",
		textBatchSum:          "%d done, %d failed, %d left out, %d not attempted.",
		textBatchApproved:     "approved: %s",
		textBatchRejected:     "rejected: %s",
		textBatchFailed:       "failed: %s",
		textBatchRefused:      "Refused, nothing changed: %s",
		textBatchSkipped:      "skipped: %s",
		textBatchExcluded:     "not included: %s",
		textBatchNotTried:     "not attempted: %s",
	}
}

func batchGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textTicked:            "%d ausgewählt · öffne einen Vorschlag für die volle Wirkung",
		textTitleBatchApprove: "Vorschläge freigeben",
		textTitleBatchReject:  "Vorschläge ablehnen",
		textTitleBatchResult:  "Ergebnis der Vorschläge",
		textAskBatchApprove:   "%d Vorschläge nacheinander freigeben?",
		textAskBatchReject:    "%d Vorschläge ablehnen?",
		textAskBatchOne:       "%d Vorschlag freigeben?",
		textAskBatchRejectOne: "%d Vorschlag ablehnen?",
		textWhatBatchApprove:  "Jeder wird als root in der gezeigten Reihenfolge angewendet. Der erste Fehler hält den Rest an, er bleibt offen.",
		textWhatBatchOwn:      "Jeder wird als root in der gezeigten Reihenfolge angewendet. Lehnt eine Schutzregel einen ab, ändert er nichts, und die anderen laufen trotzdem. Jeder andere Fehler hält den Rest an.",
		textWhatBatchReject:   "Sie werden als abgelehnt geschlossen und am Host ändert sich nichts. Eine Begründung sehen die Einreicher.",
		textBatchNone:         "Keinen davon kannst du hier entscheiden.",
		textBatchFrom:         "Von %s",
		textBatchReason:       "Begründung des Absenders: %s",
		textBatchLeftOut:      "%s: %s",
		textBatchUnread:       "nicht lesbar (%s)",
		textBatchNotOpen:      "nicht mehr offen",
		textBatchChanged:      "seit der Auswahl geändert",
		textBatchFree:         "nicht enthalten, freie Befehle werden einzeln entschieden",
		textBatchInput:        "nicht enthalten, die Freigabe braucht deine Eingabe",
		textBatchUnknown:      "nicht enthalten, öffne ihn für den Grund",
		textBatchFinished:     "Die Folge ist beendet.",
		textBatchSum:          "%d erledigt, %d gescheitert, %d ausgelassen, %d nicht versucht.",
		textBatchApproved:     "freigegeben: %s",
		textBatchRejected:     "abgelehnt: %s",
		textBatchFailed:       "gescheitert: %s",
		textBatchRefused:      "Abgelehnt, nichts geändert: %s",
		textBatchSkipped:      "übersprungen: %s",
		textBatchExcluded:     "nicht enthalten: %s",
		textBatchNotTried:     "nicht versucht: %s",
	}
}
