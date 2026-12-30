package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the automatic reaction on the Unusual activity page.
const (
	textKeyReaction         kittui.TextID = "key.ano.reaction"
	textTitleReaction       kittui.TextID = "title.anoreaction"
	textLeadReaction        kittui.TextID = "reaction.lead"
	textFieldReaction       kittui.TextID = "reaction.field"
	textHintReaction        kittui.TextID = "reaction.hint"
	textFieldReactionTime   kittui.TextID = "reaction.timefield"
	textHintReactionTime    kittui.TextID = "reaction.timehint"
	textReactionChoiceOn    kittui.TextID = "reaction.choice.on"
	textReactionChoiceOff   kittui.TextID = "reaction.choice.off"
	textProblemReactionTime kittui.TextID = "reaction.timeproblem"
	textAskReactionOn       kittui.TextID = "ask.anoreaction.on"
	textAskReactionOff      kittui.TextID = "ask.anoreaction.off"
	textReactionDoes        kittui.TextID = "reaction.does"
	textReactionLockout     kittui.TextID = "reaction.lockout"
	textReactionLimits      kittui.TextID = "reaction.limits"
	textReactionStops       kittui.TextID = "reaction.stops"
	textReactionOn          kittui.TextID = "reaction.on"
	textReactionOff         kittui.TextID = "reaction.off"
	textReactionUnread      kittui.TextID = "card.reaction.unread"
	textReactionUnreadDo    kittui.TextID = "card.reaction.unread.do"
	textAnoDone             kittui.TextID = "ano.done"
	textAnoDidSession       kittui.TextID = "ano.did.session"
	textAnoDidBlock         kittui.TextID = "ano.did.block"
	textAnoDidBlockUntil    kittui.TextID = "ano.did.blockuntil"
	textAnoNextSession      kittui.TextID = "ano.next.session"
	textAnoBlockOver        kittui.TextID = "ano.next.over"
	textAnoLift             kittui.TextID = "ano.next.lift"
)

var reactionTexts = map[kittui.TextID][2]string{
	textKeyReaction:   {"Automatic reaction", "Automatische Reaktion"},
	textTitleReaction: {"Automatic reaction", "Automatische Reaktion"},
	textLeadReaction: {"Whether Qatlas Host answers a suspected break-in after a login over SSH by itself.",
		"Ob Qatlas Host auf einen Einbruchsverdacht nach einer Anmeldung über SSH selbst reagiert."},
	textFieldReaction: {"reaction", "Reaktion"},
	textHintReaction: {"On: Qatlas Host ends the login and blocks the address without asking.",
		"An: Qatlas Host beendet die Anmeldung und sperrt die Adresse ohne Rückfrage."},
	textFieldReactionTime: {"block for", "sperren für"},
	textHintReactionTime: {"How long an address is blocked, from 1m to 24h, such as 30m or 2h.",
		"Wie lange eine Adresse gesperrt wird, von 1m bis 24h, etwa 30m oder 2h."},
	textReactionChoiceOn:    {"on", "an"},
	textReactionChoiceOff:   {"off", "aus"},
	textProblemReactionTime: {"Give a time from 1m to 24h, such as 2h.", "Gib eine Zeit von 1m bis 24h an, etwa 2h."},
	textAskReactionOn:       {"Switch the automatic reaction on?", "Automatische Reaktion einschalten?"},
	textAskReactionOff:      {"Switch the automatic reaction off?", "Automatische Reaktion ausschalten?"},
	textReactionDoes: {"After a suspected break-in Qatlas Host ends that login and blocks its address for %s, at once and without asking.",
		"Nach einem Einbruchsverdacht beendet Qatlas Host genau diese Anmeldung und sperrt ihre Adresse für %s, sofort und ohne Rückfrage."},
	textReactionLockout: {"This can lock out an administrator too, for example after many mistyped passwords. Mark your own addresses as known first ({known} on this page).",
		"Das kann auch einen Administrator aussperren, etwa nach vielen falsch getippten Passwörtern. Markiere zuerst deine eigenen Adressen als bekannt ({known} auf dieser Seite)."},
	textReactionLimits: {"Known addresses are never hit, at most %d times in an hour. Accounts and SSH keys stay as they are.",
		"Bekannte Adressen trifft es nie, höchstens %d-mal je Stunde. Konten und SSH-Schlüssel bleiben, wie sie sind."},
	textReactionStops: {"Blocks that stand end at their time. Qatlas Host then only reports and proposes.",
		"Bestehende Sperren enden zu ihrer Zeit. Qatlas Host meldet dann nur noch und schlägt vor."},
	textReactionOn: {"Automatic reaction: on. An address is blocked for %s.",
		"Automatische Reaktion: an. Eine Adresse wird für %s gesperrt."},
	textReactionOff:    {"Automatic reaction: off.", "Automatische Reaktion: aus."},
	textReactionUnread: {"The automatic reaction cannot be read", "Die automatische Reaktion ist nicht lesbar"},
	textReactionUnreadDo: {"Qatlas Host does not react by itself meanwhile, and it cannot be switched here. If reading again does not help, the file /etc/qhost/break-in-reaction.json may be damaged.",
		"Qatlas Host reagiert solange nicht selbst, und hier lässt sich nichts umschalten. Hilft erneutes Lesen nicht, ist vielleicht die Datei /etc/qhost/break-in-reaction.json beschädigt."},
	textAnoDone:          {"done by itself", "selbst getan"},
	textAnoDidSession:    {"Ended the session of %s", "Sitzung von %s beendet"},
	textAnoDidBlock:      {"Blocked %s", "%s gesperrt"},
	textAnoDidBlockUntil: {"Blocked %s until %s", "%s gesperrt bis %s"},
	textAnoNextSession: {"An ended session does not come back, the person can log in again.",
		"Eine beendete Sitzung kommt nicht zurück, die Person kann sich neu anmelden."},
	textAnoBlockOver: {"The block has ended.", "Die Sperre ist abgelaufen."},
	textAnoLift: {"To lift the block early, undo entry %s on Host > Changes.",
		"Früher aufheben: den Eintrag %s unter Host > Änderungen rückgängig machen."},
}

func reactionEnglish() map[kittui.TextID]string { return pickTexts(reactionTexts, 0) }
func reactionGerman() map[kittui.TextID]string  { return pickTexts(reactionTexts, 1) }
