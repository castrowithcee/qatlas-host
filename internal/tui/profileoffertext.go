package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of a profile that a control station proposes, and of its approval.
const (
	textPropKindOffer        kittui.TextID = "prop.kind.offer"
	textTitleOffer           kittui.TextID = "title.profileoffer"
	textTitleOfferApprove    kittui.TextID = "title.profileofferapprove"
	textTitleOfferDone       kittui.TextID = "title.profileofferdone"
	textOfferAlone           kittui.TextID = "prop.offer.alone"
	textBatchOffer           kittui.TextID = "batch.offer"
	textOfferWhat            kittui.TextID = "prop.offer.what"
	textOfferText            kittui.TextID = "prop.offer.text"
	textOfferOrderOpen       kittui.TextID = "prop.offer.orderopen"
	textAskOffer             kittui.TextID = "ask.profileoffer"
	textWhatOffer            kittui.TextID = "what.profileoffer"
	textAskOfferRun          kittui.TextID = "ask.profileofferrun"
	textOfferChanged         kittui.TextID = "prop.offer.changed"
	textOfferReplaces        kittui.TextID = "prop.offer.replaces"
	textOfferReplacesNone    kittui.TextID = "prop.offer.replacesnone"
	textOfferReplacesOne     kittui.TextID = "prop.offer.replacesone"
	textOfferFromHand        kittui.TextID = "prop.offer.fromhand"
	textOfferFromSource      kittui.TextID = "prop.offer.fromsource"
	textOfferWanted          kittui.TextID = "prop.offer.wanted"
	textOfferAssign          kittui.TextID = "prop.offer.assign"
	textOfferChanges         kittui.TextID = "prop.offer.changes"
	textOfferNoChange        kittui.TextID = "prop.offer.nochange"
	textOfferLeaveOut        kittui.TextID = "prop.offer.leaveout"
	textOfferChange          kittui.TextID = "prop.offer.change"
	textOfferLeftOut         kittui.TextID = "prop.offer.leftout"
	textOfferWaits           kittui.TextID = "prop.offer.waits"
	textOfferAccess          kittui.TextID = "prop.offer.access"
	textOfferPassword        kittui.TextID = "prop.offer.password"
	textOfferOpen            kittui.TextID = "prop.offer.open"
	textKeyOfferNext         kittui.TextID = "key.offernext"
	textOfferDone            kittui.TextID = "prop.offer.done"
	textOfferRest            kittui.TextID = "prop.offer.rest"
	textOfferRestView        kittui.TextID = "prop.offer.restview"
	textAskOfferRest         kittui.TextID = "ask.profileofferrest"
	textWhatOfferRest        kittui.TextID = "what.profileofferrest"
	textAskOfferRestRun      kittui.TextID = "ask.profileofferrestrun"
	textOfferRestDone        kittui.TextID = "prop.offer.restdone"
	textOfferDoneAll         kittui.TextID = "prop.offer.doneall"
	textOfferDoneRest        kittui.TextID = "prop.offer.donerest"
	textOfferNotAssigned     kittui.TextID = "prop.offer.notassigned"
	textOfferNotAssignedNote kittui.TextID = "prop.offer.notassignednote"
	textOfferMatched         kittui.TextID = "prop.offer.matched"
	textOfferConfirm         kittui.TextID = "prop.offer.confirm"
	textOfferFailed          kittui.TextID = "prop.offer.failed"
	textOfferOpenLeftOut     kittui.TextID = "prop.offer.openleftout"
	textOfferOpenWaits       kittui.TextID = "prop.offer.openwaits"
	textOfferOpenNotReached  kittui.TextID = "prop.offer.opennotreached"
	textAnswerOfferProfiles  kittui.TextID = "answer.offerprofiles"
	textOriginStation        kittui.TextID = "profile.originstation"
)

func profileOfferEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindOffer:        "profile",
		textTitleOffer:           "Profile proposed by a control station",
		textTitleOfferApprove:    "Approve a profile",
		textTitleOfferDone:       "Result of the approval",
		textOfferAlone:           "A profile is decided on its own, not together with other proposals.",
		textBatchOffer:           "not included, a profile is decided one at a time",
		textOfferWhat:            "Yes compares the host with the profile through sudo and shows every change with its commands. Nothing is changed before you answer that sheet.",
		textOfferText:            "Proposed profile for the layer %s, word for word",
		textOfferOrderOpen:       "A change of the host waits for its confirmation. Confirm it from a new login or wait until it is taken back, then approve the profile.",
		textAskOffer:             "Assign the profile of the control station %s to the layer %s and run the ticked changes?",
		textWhatOffer:            "The profile is assigned first, then the changes run one after the other, each with its own entry under Host > Changes. The first that fails ends the run, and what ran before it stays. What does not run stays a difference under Settings > Profiles.",
		textAskOfferRun:          "Assign the profile of the control station %s to the layer %s and run %d changes, with the initial password you entered?",
		textOfferChanged:         "The proposal, a profile of this host or a change is not what was shown before, so nothing ran. This is the state now. What you left out is still left out where it is the same change.",
		textOfferReplaces:        "What it replaces",
		textOfferReplacesNone:    "The layer %s has no profile yet.",
		textOfferReplacesOne:     "The profile of the layer %s now (- goes, + comes).",
		textOfferFromHand:        "It was assigned by hand.",
		textOfferFromSource:      "It was taken from the file %s of the profile source, commit %s.",
		textOfferWanted:          "Wanted state of this host with it, compared with the host now",
		textOfferAssign:          "Assigning, always first",
		textOfferChanges:         "Changes that match the host, in their order",
		textOfferNoChange:        "No other change of the host follows from it.",
		textOfferLeaveOut:        "[x] runs, [ ] is left out, [-] waits for another change. A change can bring up further differences, such as the ports of a firewall that was off. They do not run with this approval.",
		textOfferChange:          "Change %d of %d: %s, %s",
		textOfferLeftOut:         "Left out: this change does not run and stays a difference.",
		textOfferWaits:           "Not in this approval: a change before it is taken back unless a new login confirms it, and only one of that kind runs at a time. It stays a difference under Settings > Profiles, or runs now when you leave every such change before it out.",
		textOfferAccess:          "Access: this change decides who gets into this host.",
		textOfferPassword:        "You enter the initial password of this administrator after this sheet.",
		textOfferOpen:            "These differences stay, Qatlas Host has no change for them",
		textKeyOfferNext:         "next change",
		textOfferDone:            "The profile is assigned to the layer %s. Matched: %d, failed: %d, open: %d.",
		textOfferRest:            "The order of the control station %s assigned this profile already and ran what needs no approval. Only the changes that need one are shown. Nothing is assigned again.",
		textOfferRestView:        "Yes compares the host with the profile through sudo and shows the changes that still need an approval. Nothing is changed before you answer that sheet.",
		textAskOfferRest:         "Run the ticked changes of the profile that the control station %s assigned to the layer %s?",
		textWhatOfferRest:        "The changes run one after the other, each with its own entry under Host > Changes. The first that fails ends the run, and what ran before it stays. What does not run stays a difference under Settings > Profiles.",
		textAskOfferRestRun:      "Run %[3]d changes of the profile that the control station %[1]s assigned to the layer %[2]s, with the initial password you entered?",
		textOfferRestDone:        "The waiting changes of the layer %s ran. Matched: %d, failed: %d, open: %d.",
		textOfferDoneAll:         "No difference is left of what this approval showed. Settings > Profiles compares the host again.",
		textOfferDoneRest:        "What failed or is open stays a difference. Settings > Profiles compares the host again and offers it.",
		textOfferNotAssigned:     "The profile was not assigned to the layer %s",
		textOfferNotAssignedNote: "No change of the host ran after that.",
		textOfferMatched:         "matched",
		textOfferConfirm:         "matched, confirm it from a new login",
		textOfferFailed:          "failed",
		textOfferOpenLeftOut:     "open, left out",
		textOfferOpenWaits:       "open, waits for the confirmation",
		textOfferOpenNotReached:  "open, not reached",
		textAnswerOfferProfiles:  "open Profiles",
		textOriginStation:        "From control station %s",
	}
}

func profileOfferGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindOffer:        "Profil",
		textTitleOffer:           "Von einer Control station vorgeschlagenes Profil",
		textTitleOfferApprove:    "Profil freigeben",
		textTitleOfferDone:       "Ergebnis der Freigabe",
		textOfferAlone:           "Über ein Profil wird einzeln entschieden, nicht zusammen mit anderen Vorschlägen.",
		textBatchOffer:           "nicht enthalten, über ein Profil wird einzeln entschieden",
		textOfferWhat:            "Ja vergleicht den Host mit sudo mit dem Profil und zeigt jede Änderung mit ihren Befehlen. Vor deiner Antwort auf jenes Blatt ändert sich nichts.",
		textOfferText:            "Vorgeschlagenes Profil für die Ebene %s, im Wortlaut",
		textOfferOrderOpen:       "Eine Änderung am Host wartet auf ihre Bestätigung. Bestätige sie aus einer neuen Anmeldung oder warte, bis sie zurückgenommen ist, und gib dann das Profil frei.",
		textAskOffer:             "Das Profil der Control station %s der Ebene %s zuweisen und die angehakten Änderungen ausführen?",
		textWhatOffer:            "Zuerst wird das Profil zugewiesen, dann laufen die Änderungen nacheinander, jede mit eigenem Eintrag unter Host > Änderungen. Die erste, die scheitert, beendet den Lauf, und was vorher lief, bleibt. Was nicht läuft, bleibt eine Abweichung unter Einstellungen > Profile.",
		textAskOfferRun:          "Das Profil der Control station %s der Ebene %s zuweisen und %d Änderungen ausführen, mit dem eingegebenen Startpasswort?",
		textOfferChanged:         "Der Vorschlag, ein Profil dieses Hosts oder eine Änderung ist nicht mehr, was vorher gezeigt wurde, deshalb lief nichts. Das ist der Stand jetzt. Was du abgewählt hattest, bleibt abgewählt, wo es dieselbe Änderung ist.",
		textOfferReplaces:        "Was es ersetzt",
		textOfferReplacesNone:    "Die Ebene %s hat noch kein Profil.",
		textOfferReplacesOne:     "Das jetzige Profil der Ebene %s (- geht, + kommt).",
		textOfferFromHand:        "Es wurde von Hand zugewiesen.",
		textOfferFromSource:      "Es stammt aus der Datei %s der Profilquelle, Commit %s.",
		textOfferWanted:          "Soll dieses Hosts damit, verglichen mit dem Host jetzt",
		textOfferAssign:          "Zuweisen, immer zuerst",
		textOfferChanges:         "Änderungen, die den Host angleichen, in ihrer Reihenfolge",
		textOfferNoChange:        "Daraus folgt keine weitere Änderung am Host.",
		textOfferLeaveOut:        "[x] läuft, [ ] ist abgewählt, [-] wartet auf eine andere Änderung. Eine Änderung kann weitere Abweichungen aufdecken, etwa die Ports einer Firewall, die aus war. Sie laufen mit dieser Freigabe nicht.",
		textOfferChange:          "Änderung %d von %d: %s, %s",
		textOfferLeftOut:         "Abgewählt: Diese Änderung läuft nicht und bleibt eine Abweichung.",
		textOfferWaits:           "Nicht in dieser Freigabe: Eine Änderung davor wird zurückgenommen, wenn keine neue Anmeldung sie bestätigt, und davon läuft nur eine auf einmal. Diese bleibt eine Abweichung unter Einstellungen > Profile oder läuft jetzt, wenn du jede solche Änderung davor abwählst.",
		textOfferAccess:          "Zugang: Diese Änderung entscheidet, wer auf diesen Host kommt.",
		textOfferPassword:        "Das Startpasswort dieses Administrators gibst du nach diesem Blatt ein.",
		textOfferOpen:            "Diese Abweichungen bleiben, Qatlas Host hat keine Änderung dafür",
		textKeyOfferNext:         "nächste Änderung",
		textOfferDone:            "Das Profil ist der Ebene %s zugewiesen. Angeglichen: %d, gescheitert: %d, offen: %d.",
		textOfferRest:            "Der Auftrag der Control station %s hat dieses Profil bereits zugewiesen und ausgeführt, was keine Genehmigung braucht. Gezeigt werden nur die Änderungen, die eine brauchen. Zugewiesen wird nichts erneut.",
		textOfferRestView:        "Ja vergleicht den Host mit sudo mit dem Profil und zeigt die Änderungen, die noch eine Genehmigung brauchen. Vor deiner Antwort auf jenes Blatt ändert sich nichts.",
		textAskOfferRest:         "Die angehakten Änderungen des Profils ausführen, das die Control station %s der Ebene %s zugewiesen hat?",
		textWhatOfferRest:        "Die Änderungen laufen nacheinander, jede mit eigenem Eintrag unter Host > Änderungen. Die erste, die scheitert, beendet den Lauf, und was vorher lief, bleibt. Was nicht läuft, bleibt eine Abweichung unter Einstellungen > Profile.",
		textAskOfferRestRun:      "%[3]d Änderungen des Profils ausführen, das die Control station %[1]s der Ebene %[2]s zugewiesen hat, mit dem eingegebenen Startpasswort?",
		textOfferRestDone:        "Die wartenden Änderungen der Ebene %s sind gelaufen. Angeglichen: %d, gescheitert: %d, offen: %d.",
		textOfferDoneAll:         "Von dem, was diese Freigabe zeigte, ist keine Abweichung übrig. Einstellungen > Profile vergleicht den Host neu.",
		textOfferDoneRest:        "Was gescheitert oder offen ist, bleibt eine Abweichung. Einstellungen > Profile vergleicht den Host neu und bietet sie an.",
		textOfferNotAssigned:     "Das Profil wurde der Ebene %s nicht zugewiesen",
		textOfferNotAssignedNote: "Danach lief keine Änderung am Host.",
		textOfferMatched:         "angeglichen",
		textOfferConfirm:         "angeglichen, aus einer neuen Anmeldung bestätigen",
		textOfferFailed:          "gescheitert",
		textOfferOpenLeftOut:     "offen, abgewählt",
		textOfferOpenWaits:       "offen, wartet auf die Bestätigung",
		textOfferOpenNotReached:  "offen, nicht mehr gelaufen",
		textAnswerOfferProfiles:  "Profile öffnen",
		textOriginStation:        "Von Control station %s",
	}
}
