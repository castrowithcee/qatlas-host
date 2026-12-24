package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

const (
	textRevertTitle     kittui.TextID = "revert.title"
	textRevertExplain   kittui.TextID = "revert.explain"
	textRevertLine      kittui.TextID = "revert.line"
	textRevertLeftMin   kittui.TextID = "revert.left.min"
	textRevertLeftSec   kittui.TextID = "revert.left.sec"
	textRevertConfirm   kittui.TextID = "revert.confirm"
	textRevertNow       kittui.TextID = "revert.now"
	textRevertAsk       kittui.TextID = "revert.ask"
	textRevertWhat      kittui.TextID = "revert.what"
	textRevertDone      kittui.TextID = "revert.done"
	textRevertTooLate   kittui.TextID = "revert.toolate"
	textRevertNotice    kittui.TextID = "revert.notice"
	textRevertNoticeNow kittui.TextID = "revert.notice.now"

	textUnfinishedTitle   kittui.TextID = "revert.unfinished.title"
	textUnfinishedExplain kittui.TextID = "revert.unfinished.explain"
	textUnfinishedAt      kittui.TextID = "revert.unfinished.at"
	textUnfinishedOpen    kittui.TextID = "revert.unfinished.open"
	textUnfinishedNotice  kittui.TextID = "revert.unfinished.notice"
)

func revertEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textRevertTitle: "Waiting for your confirmation",
		textRevertExplain: "If nobody confirms, the host takes the change back by itself at the deadline. Confirming shows that you can still log in, " +
			"so it works only from a new SSH login opened after the change, not from tmux, screen, the console or the session that made the change.",
		textRevertLine:    "Change %s",
		textRevertLeftMin: "%d min left",
		textRevertLeftSec: "%d s left",
		textRevertConfirm: "enter: confirm",
		textRevertNow:     "being taken back now",
		textRevertAsk:     "Keep the change made at %s?",
		textRevertWhat: "Confirming keeps the change and deletes the order that would take it back at %s. It works only from a new SSH login " +
			"that began after the change: from an older session, tmux, screen or the console it is refused and nothing changes. " +
			"Without a confirmation the host takes the change back by itself at the deadline.",
		textRevertDone:    "The change stays. It will not be taken back.",
		textRevertTooLate: "The deadline has passed: this change is being taken back now, so there is nothing left to confirm.",
		textRevertNotice: "A change to this host is taken back at %s unless you confirm it from a new SSH login (not tmux or screen). " +
			"Open the Overview from the menu (m) to see it.",
		textRevertNoticeNow: "A change to this host was not confirmed in time and is being taken back now.",

		textUnfinishedTitle: "Changes that did not finish",
		textUnfinishedExplain: "Such a change was cut off, could not be taken back or still runs, so only a part of it may be in place. It cannot be confirmed. " +
			"The host takes it back by itself at the time shown. The journal under Host > Changes lets you take it back earlier.",
		textUnfinishedAt:     "taken back %s",
		textUnfinishedOpen:   "enter: journal",
		textUnfinishedNotice: "A change to this host did not finish and may be in place only in part. The host takes it back at %s. Host > Changes lets you do it earlier.",
	}
}

func revertGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textRevertTitle: "Wartet auf deine Bestätigung",
		textRevertExplain: "Bestätigt niemand, nimmt der Host die Änderung zur Frist von selbst zurück. Das Bestätigen zeigt, dass du dich noch anmelden kannst. " +
			"Es geht deshalb nur aus einer neuen SSH-Anmeldung, die nach der Änderung begann, nicht aus tmux, screen, der Konsole oder der Sitzung, die die Änderung gemacht hat.",
		textRevertLine:    "Änderung %s",
		textRevertLeftMin: "noch %d Min.",
		textRevertLeftSec: "noch %d s",
		textRevertConfirm: "Enter: bestätigen",
		textRevertNow:     "wird gerade zurückgenommen",
		textRevertAsk:     "Die Änderung von %s behalten?",
		textRevertWhat: "Bestätigen behält die Änderung und löscht den Auftrag, der sie um %s zurücknehmen würde. Es geht nur aus einer neuen SSH-Anmeldung, " +
			"die nach der Änderung begann: Aus einer älteren Sitzung, aus tmux, screen oder der Konsole wird es abgelehnt, und nichts ändert sich. " +
			"Ohne Bestätigung nimmt der Host die Änderung zur Frist von selbst zurück.",
		textRevertDone:    "Die Änderung bleibt. Sie wird nicht zurückgenommen.",
		textRevertTooLate: "Die Frist ist abgelaufen: Die Änderung wird gerade zurückgenommen, es gibt nichts mehr zu bestätigen.",
		textRevertNotice: "Eine Änderung an diesem Host wird um %s zurückgenommen, wenn du sie nicht in einer neuen SSH-Anmeldung bestätigst (nicht in tmux oder screen). " +
			"Öffne die Übersicht im Menü (m), um sie zu sehen.",
		textRevertNoticeNow: "Eine Änderung an diesem Host wurde nicht rechtzeitig bestätigt und wird gerade zurückgenommen.",

		textUnfinishedTitle: "Nicht abgeschlossene Änderungen",
		textUnfinishedExplain: "Eine solche Änderung brach ab, ließ sich nicht zurücknehmen oder läuft noch, sie steht also womöglich nur zum Teil. Sie lässt sich nicht bestätigen. " +
			"Der Host nimmt sie zur gezeigten Zeit von selbst zurück. Im Journal unter Host > Änderungen nimmst du sie früher zurück.",
		textUnfinishedAt:     "Rücknahme %s",
		textUnfinishedOpen:   "Enter: Journal",
		textUnfinishedNotice: "Eine Änderung an diesem Host wurde nicht abgeschlossen und steht womöglich nur zum Teil. Der Host nimmt sie um %s zurück. Unter Host > Änderungen geht das früher.",
	}
}
