package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposals a control station makes to a coupled host, from the view of that host.
const (
	textKeyCtlUpdates  kittui.TextID = "key.ctlupdates"
	textKeyCtlRecipe   kittui.TextID = "key.ctlrecipe"
	textKeyCtlService  kittui.TextID = "key.ctlservice"
	textKeyCtlWithdraw kittui.TextID = "key.ctlwithdraw"

	textTitleCtlUpdates  kittui.TextID = "title.ctlupdates"
	textTitleCtlRecipe   kittui.TextID = "title.ctlrecipe"
	textTitleCtlService  kittui.TextID = "title.ctlservice"
	textTitleCtlWithdraw kittui.TextID = "title.ctlwithdraw"

	textFieldCtlReason   kittui.TextID = "field.ctlreason"
	textHintCtlReason    kittui.TextID = "hint.ctlreason"
	textFieldCtlRecipe   kittui.TextID = "field.ctlrecipe"
	textHintCtlRecipe    kittui.TextID = "hint.ctlrecipe"
	textFieldCtlService  kittui.TextID = "field.ctlservice"
	textHintCtlService   kittui.TextID = "hint.ctlservice"
	textFieldCtlPropFor  kittui.TextID = "field.ctlproposal"
	textHintCtlPropFor   kittui.TextID = "hint.ctlproposal"
	textLeadCtlUpdates   kittui.TextID = "lead.ctlupdates"
	textLeadCtlRecipe    kittui.TextID = "lead.ctlrecipe"
	textLeadCtlService   kittui.TextID = "lead.ctlservice"
	textLeadCtlWithdraw  kittui.TextID = "lead.ctlwithdraw"
	textProblemCtlReason kittui.TextID = "problem.ctlreason"
	textProblemCtlUnit   kittui.TextID = "problem.ctlunit"

	textAskCtlUpdates  kittui.TextID = "ask.ctlupdates"
	textAskCtlRecipe   kittui.TextID = "ask.ctlrecipe"
	textAskCtlService  kittui.TextID = "ask.ctlservice"
	textAskCtlWithdraw kittui.TextID = "ask.ctlwithdraw"
	textWhatCtlSend    kittui.TextID = "what.ctlsend"
	textWhatCtlWithdr  kittui.TextID = "what.ctlwithdraw"
	textCtlReasonLine  kittui.TextID = "ctlp.reasonline"
	textAnswerCtlSend  kittui.TextID = "answer.ctlsend"
	textAnswerCtlWithd kittui.TextID = "answer.ctlwithdraw"

	textCtlSentTitle      kittui.TextID = "ctlp.senttitle"
	textCtlSentNote       kittui.TextID = "ctlp.sentnote"
	textCtlWithdrawnTitle kittui.TextID = "ctlp.withdrawntitle"
	textCtlWithdrawnNote  kittui.TextID = "ctlp.withdrawnnote"
	textCtlFailTitle      kittui.TextID = "ctlp.failtitle"
	textCtlNoRecipes      kittui.TextID = "ctlp.norecipes"
	textCtlNoOpen         kittui.TextID = "ctlp.noopen"

	textCtlPanelProposals kittui.TextID = "control.panel.proposals"
	textCtlPropRead       kittui.TextID = "ctlp.readrole"
	textCtlPropNote       kittui.TextID = "ctlp.note"
	textCtlPropReading    kittui.TextID = "ctlp.reading"
	textCtlPropNone       kittui.TextID = "ctlp.none"
	textCtlPropMore       kittui.TextID = "ctlp.more"
	textCtlPropFailedNote kittui.TextID = "ctlp.failednote"
	textCtlPropAdmin      kittui.TextID = "ctlp.admin"
	textCtlPropNoChannel  kittui.TextID = "ctlp.nochannel"
	textCtlPropOther      kittui.TextID = "ctlp.other"
	textCtlPropNextReload kittui.TextID = "ctlp.next.reload"

	textCtlKindUpdates kittui.TextID = "ctlp.kind.updates"
	textCtlKindRecipe  kittui.TextID = "ctlp.kind.recipe"
	textCtlKindService kittui.TextID = "ctlp.kind.service"
	textCtlKindOther   kittui.TextID = "ctlp.kind.other"

	textCtlStateOpen      kittui.TextID = "ctlp.state.open"
	textCtlStateWithdrawn kittui.TextID = "ctlp.state.withdrawn"
	textCtlStateRejected  kittui.TextID = "ctlp.state.rejected"
	textCtlStateApproving kittui.TextID = "ctlp.state.approving"
	textCtlStateApplied   kittui.TextID = "ctlp.state.applied"
	textCtlStateFailed    kittui.TextID = "ctlp.state.failed"
	textCtlStateExpired   kittui.TextID = "ctlp.state.expired"
	textCtlStateUnknown   kittui.TextID = "ctlp.state.unknown"

	textCtlWhyAreaOff     kittui.TextID = "ctlp.why.areaoff"
	textCtlWhyNotCoupled  kittui.TextID = "ctlp.why.notcoupled"
	textCtlWhyReadOnly    kittui.TextID = "ctlp.why.readonly"
	textCtlWhyUnreachable kittui.TextID = "ctlp.why.unreachable"
	textCtlWhyRejected    kittui.TextID = "ctlp.why.rejected"
	textCtlWhyTimedOut    kittui.TextID = "ctlp.why.timeout"
	textCtlWhyBadAnswer   kittui.TextID = "ctlp.why.invalidanswer"
	textCtlWhyUnsupported kittui.TextID = "ctlp.why.unsupported"
	textCtlWhyRefused     kittui.TextID = "ctlp.why.refused"
	textCtlWhyUnclear     kittui.TextID = "ctlp.why.unclear"
	textCtlWhyKeyChanged  kittui.TextID = "ctlp.why.hostkey"
	textCtlWhyInvalidArgs kittui.TextID = "ctlp.why.invalid"
	textCtlNextAreaOn     kittui.TextID = "ctlp.next.areaon"
	textCtlNextHosts      kittui.TextID = "ctlp.next.hosts"
	textCtlNextRole       kittui.TextID = "ctlp.next.role"
	textCtlNextCheckHost  kittui.TextID = "ctlp.next.checkhost"
	textCtlNextCouple     kittui.TextID = "ctlp.next.couple"
	textCtlNextAgain      kittui.TextID = "ctlp.next.again"
	textCtlNextVersion    kittui.TextID = "ctlp.next.version"
	textCtlNextUpdate     kittui.TextID = "ctlp.next.update"
	textCtlNextRefused    kittui.TextID = "ctlp.next.refused"
	textCtlNextList       kittui.TextID = "ctlp.next.list"
	textCtlNextKey        kittui.TextID = "ctlp.next.key"
	textCtlNextFix        kittui.TextID = "ctlp.next.fix"
)

func ctlFormsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlUpdates: "install updates", textKeyCtlRecipe: "recipe", textKeyCtlService: "restart a service", textKeyCtlWithdraw: "withdraw",

		textTitleCtlUpdates: "Propose to install updates", textTitleCtlRecipe: "Install or set up a recipe",
		textTitleCtlService: "Propose to restart a service", textTitleCtlWithdraw: "Withdraw a proposal",

		textFieldCtlReason: "Reason (optional)",
		textHintCtlReason:  "Why you propose it, at most 500 characters. The administrator of the host reads it first.",
		textFieldCtlRecipe: "Recipe", textHintCtlRecipe: "Only recipes that can be installed or set up from here are offered.",
		textFieldCtlService: "Service", textHintCtlService: "The full name of the service, such as nginx.service. It does not restart the host.",
		textFieldCtlPropFor: "Proposal", textHintCtlPropFor: "Only open proposals can be withdrawn.",
		textLeadCtlUpdates:   "Proposes to update the host when an administrator there applies it. Security updates alone are not offered, because they only run directly and the host does not permit that.",
		textLeadCtlRecipe:    "Proposes to install a software recipe, or to set up the one that is installed on the host.",
		textLeadCtlService:   "Proposes to restart one service: it stops and starts again when an administrator of the host applies the proposal.",
		textLeadCtlWithdraw:  "Closes an open proposal of this station on the host. A proposal that an administrator decided already stays as it is.",
		textProblemCtlReason: "The reason is text of at most 500 characters without control characters.",
		textProblemCtlUnit:   "Give the full name of one service, such as nginx.service.",

		textAskCtlUpdates:  "Propose to %s to install all available updates?",
		textAskCtlRecipe:   "Propose to %s to install the recipe %s?",
		textAskCtlService:  "Propose to %s to restart the service %s?",
		textAskCtlWithdraw: "Withdraw the proposal \"%s\" on %s?",
		textWhatCtlSend:    "Nothing changes on %s until an administrator there applies the proposal. That host checks it with its own rules and may refuse it.",
		textWhatCtlWithdr:  "The proposal is closed on %s and nobody can apply it any more.",
		textCtlReasonLine:  "Reason: %s",
		textAnswerCtlSend:  "yes, send the proposal", textAnswerCtlWithd: "yes, withdraw it",

		textCtlSentTitle:      "Proposal sent to %s.",
		textCtlSentNote:       "Nothing changes on that host until an administrator there applies it. The list shows its state.",
		textCtlWithdrawnTitle: "Proposal withdrawn on %s.",
		textCtlWithdrawnNote:  "It stays in the list as withdrawn.",
		textCtlFailTitle:      "The request to %s failed.",
		textCtlNoRecipes:      "No recipe can be installed or set up from here.",
		textCtlNoOpen:         "This station has no open proposal on the host.",
	}
}

func ctlViewEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCtlPanelProposals: "Proposals",
		textCtlPropRead: "This station has the role read on the host, so it can only look. To propose changes, an administrator of that host removes this station " +
			"under Host > Control stations and invites it again with the role propose. Then pair again under Host > Control stations.",
		textCtlPropNote:       "Nothing changes on the host until an administrator there applies a proposal.",
		textCtlPropReading:    "Reading the proposals from the host ...",
		textCtlPropNone:       "This station has no proposals on the host.",
		textCtlPropMore:       "Older proposals are left out.",
		textCtlPropFailedNote: "Why a change failed is shown on that host only.",
		textCtlPropAdmin:      "Reason of the administrator: %s",
		textCtlPropNoChannel:  "The proposals cannot be read here: the interface does not reach the host service.",
		textCtlPropOther:      "The host service answered: %s",
		textCtlPropNextReload: "Press {reload} to try again.",

		textCtlKindUpdates: "Install all available updates", textCtlKindRecipe: "Install the recipe %s",
		textCtlKindService: "Restart the service %s", textCtlKindOther: "Another change: %s",

		textCtlStateOpen: "open", textCtlStateWithdrawn: "withdrawn", textCtlStateRejected: "rejected", textCtlStateApproving: "being applied",
		textCtlStateApplied: "applied", textCtlStateFailed: "failed", textCtlStateExpired: "expired", textCtlStateUnknown: "unknown state",

		textCtlWhyAreaOff:     "The purpose area control is off on this host.",
		textCtlWhyNotCoupled:  "This host is not coupled to that host any more.",
		textCtlWhyReadOnly:    "That host gave this station the role read, which cannot propose.",
		textCtlWhyUnreachable: "No connection to the host could be made, or the SSH login failed. Nothing was sent.",
		textCtlWhyRejected:    "The host does not accept the key of this host any more.",
		textCtlWhyTimedOut:    "The host did not answer in time. Nothing was sent.",
		textCtlWhyBadAnswer:   "The host answered with something that is not a valid answer to the question.",
		textCtlWhyUnsupported: "The version of Qatlas Host on that host does not know proposals from a control station.",
		textCtlWhyRefused:     "The host refused: %s",
		textCtlWhyUnclear:     "No valid answer came back. The request may have arrived.",
		textCtlWhyKeyChanged:  "The host key the host showed is not the one saved when it was paired. Nothing was sent.",
		textCtlWhyInvalidArgs: "The request is not valid: %s",
		textCtlNextAreaOn:     "This interface cannot switch the control area on yet. An administrator of this host has to do it, then try again.",
		textCtlNextHosts:      "Press {reload} to read the hosts again.",
		textCtlNextRole:       "An administrator of that host removes this station under Host > Control stations and invites it again with the role propose. Then pair again under Host > Control stations.",
		textCtlNextCheckHost:  "Check that the host is on and that this host reaches its SSH port, then try again.",
		textCtlNextCouple:     "An administrator of that host invites this station again. Then pair again under Host > Control stations.",
		textCtlNextAgain:      "Try again in a moment.",
		textCtlNextVersion:    "Check the version of Qatlas Host on that host, then press {reload}.",
		textCtlNextUpdate:     "Update Qatlas Host on that host, then press {reload}.",
		textCtlNextRefused:    "Correct what the message names, or ask an administrator of that host.",
		textCtlNextList:       "Look in the list whether the proposal is there before you send it again. It is never sent again by itself.",
		textCtlNextKey:        "Check that host before you trust it. If its key changed on purpose, pair again under Host > Control stations.",
		textCtlNextFix:        "Correct the entries and try again.",
	}
}

func ctlFormsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlUpdates: "Updates einspielen", textKeyCtlRecipe: "Rezept", textKeyCtlService: "Einen Dienst neu starten", textKeyCtlWithdraw: "Zurückziehen",

		textTitleCtlUpdates: "Vorschlag: Updates einspielen", textTitleCtlRecipe: "Rezept installieren oder einstellen",
		textTitleCtlService: "Vorschlag: Einen Dienst neu starten", textTitleCtlWithdraw: "Vorschlag zurückziehen",

		textFieldCtlReason: "Grund (optional)",
		textHintCtlReason:  "Warum du es vorschlägst, höchstens 500 Zeichen. Der Admin des Hosts liest ihn zuerst.",
		textFieldCtlRecipe: "Rezept", textHintCtlRecipe: "Angeboten werden nur Rezepte, die sich von hier installieren oder einstellen lassen.",
		textFieldCtlService: "Dienst", textHintCtlService: "Der volle Name des Dienstes, etwa nginx.service. Der Host selbst wird nicht neu gestartet.",
		textFieldCtlPropFor: "Vorschlag", textHintCtlPropFor: "Nur offene Vorschläge lassen sich zurückziehen.",
		textLeadCtlUpdates:   "Schlägt vor, den Host zu aktualisieren, sobald ein Admin dort den Vorschlag übernimmt. Sicherheitsupdates allein stehen nicht zur Wahl, weil sie nur direkt laufen und der Host das nicht erlaubt.",
		textLeadCtlRecipe:    "Schlägt vor, ein Software-Rezept zu installieren oder das auf dem Host installierte einzustellen.",
		textLeadCtlService:   "Schlägt vor, einen Dienst neu zu starten: Er hält an und startet wieder, sobald ein Admin des Hosts den Vorschlag übernimmt.",
		textLeadCtlWithdraw:  "Schließt einen offenen Vorschlag dieser Leitstelle auf dem Host. Ein Vorschlag, über den ein Admin schon entschieden hat, bleibt, wie er ist.",
		textProblemCtlReason: "Der Grund ist Text von höchstens 500 Zeichen ohne Steuerzeichen.",
		textProblemCtlUnit:   "Gib den vollen Namen eines Dienstes an, etwa nginx.service.",

		textAskCtlUpdates:  "Dem Host %s vorschlagen, alle verfügbaren Updates einzuspielen?",
		textAskCtlRecipe:   "Dem Host %s vorschlagen, das Rezept %s zu installieren?",
		textAskCtlService:  "Dem Host %s vorschlagen, den Dienst %s neu zu starten?",
		textAskCtlWithdraw: "Den Vorschlag \"%s\" auf dem Host %s zurückziehen?",
		textWhatCtlSend:    "Auf %s ändert sich nichts, bis dort ein Admin den Vorschlag übernimmt. Der Host prüft ihn mit seinen eigenen Regeln und kann ihn ablehnen.",
		textWhatCtlWithdr:  "Der Vorschlag wird auf %s geschlossen, und niemand kann ihn mehr übernehmen.",
		textCtlReasonLine:  "Grund: %s",
		textAnswerCtlSend:  "ja, Vorschlag senden", textAnswerCtlWithd: "ja, zurückziehen",

		textCtlSentTitle:      "Vorschlag an %s gesendet.",
		textCtlSentNote:       "Auf dem Host ändert sich nichts, bis dort ein Admin ihn übernimmt. Die Liste zeigt seinen Stand.",
		textCtlWithdrawnTitle: "Vorschlag auf %s zurückgezogen.",
		textCtlWithdrawnNote:  "Er bleibt als zurückgezogen in der Liste.",
		textCtlFailTitle:      "Die Anfrage an %s ist fehlgeschlagen.",
		textCtlNoRecipes:      "Kein Rezept lässt sich von hier installieren oder einstellen.",
		textCtlNoOpen:         "Diese Leitstelle hat auf dem Host keinen offenen Vorschlag.",
	}
}

func ctlViewGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCtlPanelProposals: "Vorschläge",
		textCtlPropRead: "Diese Leitstelle hat auf dem Host die Rolle lesen und kann nur zusehen. Für Vorschläge entfernt ein Admin des Hosts diese Leitstelle " +
			"unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein, danach koppelst du unter Host > Leitstellen neu.",
		textCtlPropNote:       "Auf dem Host ändert sich nichts, bis dort ein Admin einen Vorschlag übernimmt.",
		textCtlPropReading:    "Die Vorschläge werden vom Host gelesen ...",
		textCtlPropNone:       "Diese Leitstelle hat auf dem Host keine Vorschläge.",
		textCtlPropMore:       "Ältere Vorschläge sind weggelassen.",
		textCtlPropFailedNote: "Warum eine Änderung fehlschlug, zeigt nur der Host selbst.",
		textCtlPropAdmin:      "Grund des Admins: %s",
		textCtlPropNoChannel:  "Die Vorschläge lassen sich hier nicht lesen: Die Oberfläche erreicht den Host-Dienst nicht.",
		textCtlPropOther:      "Der Host-Dienst antwortete: %s",
		textCtlPropNextReload: "Drücke {reload}, um es noch einmal zu versuchen.",

		textCtlKindUpdates: "Alle verfügbaren Updates einspielen", textCtlKindRecipe: "Das Rezept %s installieren",
		textCtlKindService: "Den Dienst %s neu starten", textCtlKindOther: "Andere Änderung: %s",

		textCtlStateOpen: "offen", textCtlStateWithdrawn: "zurückgezogen", textCtlStateRejected: "abgelehnt", textCtlStateApproving: "wird übernommen",
		textCtlStateApplied: "übernommen", textCtlStateFailed: "fehlgeschlagen", textCtlStateExpired: "abgelaufen", textCtlStateUnknown: "unbekannter Stand",

		textCtlWhyAreaOff:     "Der Zweckbereich control ist auf diesem Host aus.",
		textCtlWhyNotCoupled:  "Dieser Host ist mit jenem Host nicht mehr gekoppelt.",
		textCtlWhyReadOnly:    "Der Host hat dieser Leitstelle die Rolle lesen gegeben, die nichts vorschlagen darf.",
		textCtlWhyUnreachable: "Zum Host kam keine Verbindung zustande, oder die SSH-Anmeldung scheiterte. Es wurde nichts gesendet.",
		textCtlWhyRejected:    "Der Host nimmt den Schlüssel dieses Hosts nicht mehr an.",
		textCtlWhyTimedOut:    "Der Host hat nicht rechtzeitig geantwortet. Es wurde nichts gesendet.",
		textCtlWhyBadAnswer:   "Der Host hat mit etwas geantwortet, das keine gültige Antwort auf die Frage ist.",
		textCtlWhyUnsupported: "Die Version von Qatlas Host auf dem Host kennt keine Vorschläge einer Leitstelle.",
		textCtlWhyRefused:     "Der Host hat abgelehnt: %s",
		textCtlWhyUnclear:     "Es kam keine gültige Antwort zurück. Die Anfrage kann angekommen sein.",
		textCtlWhyKeyChanged:  "Der Host-Key, den der Host gezeigt hat, ist nicht der, der beim Koppeln gespeichert wurde. Es wurde nichts gesendet.",
		textCtlWhyInvalidArgs: "Die Anfrage ist ungültig: %s",
		textCtlNextAreaOn:     "Diese Oberfläche kann den Bereich Leitstelle noch nicht einschalten. Ein Administrator dieses Hosts muss es tun, versuche es dann noch einmal.",
		textCtlNextHosts:      "Drücke {reload}, um die Hosts neu zu lesen.",
		textCtlNextRole:       "Ein Admin des Hosts entfernt diese Leitstelle unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein. Koppele danach unter Host > Leitstellen neu.",
		textCtlNextCheckHost:  "Prüfe, ob der Host läuft und sein SSH-Port für diesen Host offen ist, und versuche es dann noch einmal.",
		textCtlNextCouple:     "Ein Admin des Hosts lädt diese Leitstelle neu ein. Koppele danach unter Host > Leitstellen neu.",
		textCtlNextAgain:      "Versuche es gleich noch einmal.",
		textCtlNextVersion:    "Prüfe die Version von Qatlas Host auf dem Host und drücke dann {reload}.",
		textCtlNextUpdate:     "Aktualisiere Qatlas Host auf dem Host und drücke dann {reload}.",
		textCtlNextRefused:    "Korrigiere, was die Meldung nennt, oder frage einen Admin des Hosts.",
		textCtlNextList:       "Sieh in der Liste nach, ob der Vorschlag dort steht, bevor du ihn noch einmal sendest. Er wird nie von selbst wiederholt.",
		textCtlNextKey:        "Prüfe den Host, bevor du ihm traust. Hat sich sein Schlüssel absichtlich geändert, koppele unter Host > Leitstellen neu.",
		textCtlNextFix:        "Korrigiere die Eingaben und versuche es noch einmal.",
	}
}
