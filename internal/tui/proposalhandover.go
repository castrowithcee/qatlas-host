package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposals of a handover and of the handovers under way, which the list of the proposals shows.
const (
	textHovStopped             kittui.TextID = "hov.stopped"
	textHovEffectLater         kittui.TextID = "hov.effectlater"
	textPropKindHandoverExport kittui.TextID = "prop.kind.handoverexport"
	textPropKindHandoverImport kittui.TextID = "prop.kind.handoverimport"
	textPropKindHandoverRemove kittui.TextID = "prop.kind.handoverremove"
	textTitleHovExport         kittui.TextID = "title.hovexport"
	textTitleHovImport         kittui.TextID = "title.hovimport"
	textTitleHovImportInto     kittui.TextID = "title.hovimportinto"
	textTitleHovRemove         kittui.TextID = "title.hovremove"
	textTitleHovRemoveName     kittui.TextID = "title.hovremovename"
	textTitleHovResolve        kittui.TextID = "title.hovresolve"
	textAskHovEffect           kittui.TextID = "ask.hoveffect"
	textWhatHovEffect          kittui.TextID = "what.hoveffect"
	textAskHovRefused          kittui.TextID = "ask.hovrefused"
	textWhatHovRefused         kittui.TextID = "what.hovrefused"
	textAskHovExportSheet      kittui.TextID = "ask.hovexportsheet"
	textWhatHovExportSheet     kittui.TextID = "what.hovexportsheet"
	textAskHovImportSheet      kittui.TextID = "ask.hovimportsheet"
	textWhatHovImportSheet     kittui.TextID = "what.hovimportsheet"
	textAskHovRemoveSheet      kittui.TextID = "ask.hovremovesheet"
	textWhatHovRemoveSheet     kittui.TextID = "what.hovremovesheet"
	textAskHovExport           kittui.TextID = "ask.hovexport"
	textWhatHovExport          kittui.TextID = "what.hovexport"
	textAskHovImport           kittui.TextID = "ask.hovimport"
	textWhatHovImport          kittui.TextID = "what.hovimport"
	textAskHovRemove           kittui.TextID = "ask.hovremove"
	textWhatHovRemove          kittui.TextID = "what.hovremove"
	textDoneHovExport          kittui.TextID = "done.hovexport"
	textDoneHovImport          kittui.TextID = "done.hovimport"
	textDoneHovRemove          kittui.TextID = "done.hovremove"
	textHovCompareKey          kittui.TextID = "hov.comparekey"
	textHovCompareKeyHint      kittui.TextID = "hov.comparekeyhint"
	textHovCompareSum          kittui.TextID = "hov.comparesum"
	textHovCompareSumHint      kittui.TextID = "hov.comparesumhint"
	textHovCompare             kittui.TextID = "hov.compare"
	textProblemHovFolderAbs    kittui.TextID = "problem.hovfolderabs"
	textLeadHovRemove          kittui.TextID = "lead.hovremove"
	textLeadHovResolve         kittui.TextID = "lead.hovresolve"
	textDetailHovSize          kittui.TextID = "detail.hovsize"
	textDetailHovKey           kittui.TextID = "detail.hovkey"
	textDetailHovFolder        kittui.TextID = "detail.hovfolder"
	textDetailHovSource        kittui.TextID = "detail.hovsource"
	textDetailHovSum           kittui.TextID = "detail.hovsum"
	textHovCell                kittui.TextID = "hov.cell"
	textHovKindOut             kittui.TextID = "hov.kindout"
	textHovKindIn              kittui.TextID = "hov.kindin"
	textHovGone                kittui.TextID = "hov.gone"
	textHovFieldStack          kittui.TextID = "hov.fieldstack"
	textHovFieldPeer           kittui.TextID = "hov.fieldpeer"
	textHovFieldStation        kittui.TextID = "hov.fieldstation"
	textHovFieldKey            kittui.TextID = "hov.fieldkey"
	textHovFieldSum            kittui.TextID = "hov.fieldsum"
	textHovFieldSize           kittui.TextID = "hov.fieldsize"
	textHovFieldCreated        kittui.TextID = "hov.fieldcreated"
	textHovFieldProposal       kittui.TextID = "hov.fieldproposal"
	textHovSize                kittui.TextID = "hov.size"
	textHovNote                kittui.TextID = "hov.note"
	textHovNeedsAdmin          kittui.TextID = "hov.needsadmin"
	textHovWaySource           kittui.TextID = "hov.waysource"
	textHovWayTarget           kittui.TextID = "hov.waytarget"
	textHovNoResolve           kittui.TextID = "hov.noresolve"
	textKeyHovResolve          kittui.TextID = "key.hovresolve"
	textFieldHovOutcome        kittui.TextID = "field.hovoutcome"
	textHintHovOutcome         kittui.TextID = "hint.hovoutcome"
	textHovOutcomeImported     kittui.TextID = "hov.outcomeimported"
	textHovOutcomeFailed       kittui.TextID = "hov.outcomefailed"
	textAskHovResolve          kittui.TextID = "ask.hovresolve"
	textHovSaysImported        kittui.TextID = "hov.saysimported"
	textHovSaysFailed          kittui.TextID = "hov.saysfailed"
	textDoneHovResolve         kittui.TextID = "done.hovresolve"
)

var proposalHandoverTexts = map[kittui.TextID][2]string{
	textHovStopped: {
		"Stopped for a handover to %s (%s). See Deployment > Proposals.",
		"Gestoppt für eine Übergabe an %s (%s). Siehe Deployment > Proposals.",
	},
	textHovEffectLater: {
		"The whole effect is worked out when you approve, since only a run with root can: the move check, the preview of the import or the plan of the removal.",
		"Die ganze Wirkung wird beim Freigeben ausgearbeitet, weil das nur ein Lauf mit root kann: die Umzugsprüfung, die Vorschau des Imports oder der Plan des Entfernens.",
	},
	textPropKindHandoverExport: {
		"stack handover: export",
		"Stack-Übergabe: Export",
	},
	textPropKindHandoverImport: {
		"stack handover: import",
		"Stack-Übergabe: Import",
	},
	textPropKindHandoverRemove: {
		"stack handover: removal",
		"Stack-Übergabe: Entfernen",
	},
	textTitleHovExport: {
		"Handover: export",
		"Übergabe: Export",
	},
	textTitleHovImport: {
		"Handover: import",
		"Übergabe: Import",
	},
	textTitleHovImportInto: {
		"Handover: where the stack goes",
		"Übergabe: Wohin der Stack kommt",
	},
	textTitleHovRemove: {
		"Handover: removal",
		"Übergabe: Entfernen",
	},
	textTitleHovRemoveName: {
		"Handover: remove the stack",
		"Übergabe: Stack entfernen",
	},
	textTitleHovResolve: {
		"End a handover",
		"Eine Übergabe beenden",
	},
	textAskHovEffect: {
		"Read the effect of proposal %s for the stack %s?",
		"Wirkung des Vorschlags %s für den Stack %s lesen?",
	},
	textWhatHovEffect: {
		"Yes runs the command shown. It changes nothing: it prints the whole effect and a fingerprint of it, which the last command repeats. sudo asks for your password.",
		"Ja führt den gezeigten Befehl aus. Er ändert nichts, sondern gibt die ganze Wirkung und einen Fingerabdruck von ihr aus, den der letzte Befehl wiederholt. sudo fragt nach deinem Passwort.",
	},
	textAskHovRefused: {
		"The proposal for the stack %s cannot be approved now.",
		"Der Vorschlag für den Stack %s lässt sich jetzt nicht freigeben.",
	},
	textWhatHovRefused: {
		"The command refused it. Read below why and what to do. Nothing was changed.",
		"Der Befehl hat ihn abgelehnt. Unten steht, warum und was zu tun ist. Es wurde nichts geändert.",
	},
	textAskHovExportSheet: {
		"Export the stack %s for the host %s? Read the whole effect below.",
		"Den Stack %s für den Host %s exportieren? Lies unten die ganze Wirkung.",
	},
	textWhatHovExportSheet: {
		"The stack stands still from the export until it runs on the other host or the handover ends. All of it goes into the archive, with its secrets and data. Compare the fingerprint of the key first.",
		"Der Stack steht ab dem Export still, bis er auf dem anderen Host läuft oder die Übergabe endet. Alles von ihm kommt ins Archiv, mit Secrets und Daten. Vergleiche zuerst den Fingerabdruck des Schlüssels.",
	},
	textAskHovImportSheet: {
		"Import the stack %s from the host %s? Read the whole effect below.",
		"Den Stack %s vom Host %s importieren? Lies unten die ganze Wirkung.",
	},
	textWhatHovImportSheet: {
		"The archive is not trusted: the preview and all checks of an import by hand apply. Compare the SHA-256 checksum with the other host before you go on.",
		"Dem Archiv wird nicht vertraut: Es gelten die Vorschau und alle Prüfungen eines Imports von Hand. Vergleiche die SHA-256-Prüfsumme mit dem anderen Host, bevor du weitermachst.",
	},
	textAskHovRemoveSheet: {
		"Remove the stack %s from this host after its handover to %s? Read the whole effect below.",
		"Den Stack %s von diesem Host entfernen, nachdem er an %s übergeben wurde? Lies unten die ganze Wirkung.",
	},
	textWhatHovRemoveSheet: {
		"The other host reported the first run of the stack. Look at it there before you go on. Removing cannot be undone. Next you type the name and decide for each open port.",
		"Der andere Host hat den ersten Lauf des Stacks gemeldet. Sieh ihn dir dort an, bevor du weitermachst. Das Entfernen lässt sich nicht zurücknehmen. Als Nächstes tippst du den Namen und entscheidest je offenem Port.",
	},
	textAskHovExport: {
		"Approve proposal %s and export the stack %s for %s now?",
		"Vorschlag %s freigeben und den Stack %s jetzt für %s exportieren?",
	},
	textWhatHovExport: {
		"Yes runs the command shown. It stops the stack, exports it encrypted for the key of the other host and keeps the archive for the control station to fetch. If the proposal or the effect differs from what you read, nothing is done. The progress shows on the terminal.",
		"Ja führt den gezeigten Befehl aus. Er stoppt den Stack, exportiert ihn verschlüsselt für den Schlüssel des anderen Hosts und hält das Archiv für die Leitstelle bereit. Weicht der Vorschlag oder die Wirkung von dem ab, was du gelesen hast, geschieht nichts. Der Fortschritt erscheint im Terminal.",
	},
	textAskHovImport: {
		"Approve proposal %s and import the stack %s from %s now?",
		"Vorschlag %s freigeben und den Stack %s jetzt von %s importieren?",
	},
	textWhatHovImport: {
		"Yes runs the command shown. It sets the stack up on this host and starts it, as an import by hand does, in the place you chose. If a step fails or the effect differs from what you read, everything is taken back. The progress shows on the terminal.",
		"Ja führt den gezeigten Befehl aus. Er richtet den Stack auf diesem Host ein und startet ihn, wie ein Import von Hand, am gewählten Ort. Schlägt ein Schritt fehl oder weicht die Wirkung von dem ab, was du gelesen hast, wird alles zurückgenommen. Der Fortschritt erscheint im Terminal.",
	},
	textAskHovRemove: {
		"Approve proposal %s and remove the stack %s, handed over to %s, for good?",
		"Vorschlag %s freigeben und den Stack %s, der an %s übergeben wurde, endgültig entfernen?",
	},
	textWhatHovRemove: {
		"Yes runs the command shown. It removes the stack with its data, routes and webhooks as remove stack does, and closes the ports you chose. Without this approval the stack stays on this host, stopped.",
		"Ja führt den gezeigten Befehl aus. Er entfernt den Stack mit Daten, Routen und Webhooks wie Stack entfernen und schließt die gewählten Ports. Ohne diese Freigabe bleibt der Stack gestoppt auf diesem Host.",
	},
	textDoneHovExport: {
		"The stack %s was exported for the handover. It stays stopped until the handover ends.",
		"Der Stack %s wurde für die Übergabe exportiert. Er bleibt gestoppt, bis die Übergabe endet.",
	},
	textDoneHovImport: {
		"The stack %s was imported and set up on this host.",
		"Der Stack %s wurde importiert und auf diesem Host eingerichtet.",
	},
	textDoneHovRemove: {
		"The stack %s was removed from this host.",
		"Der Stack %s wurde von diesem Host entfernt.",
	},
	textHovCompareKey: {
		"Fingerprint of the key of the other host",
		"Fingerabdruck des Schlüssels des anderen Hosts",
	},
	textHovCompareKeyHint: {
		"Compare it with the fingerprint the other host shows. If they differ, reject the proposal: the archive would be for another host.",
		"Vergleiche ihn mit dem Fingerabdruck, den der andere Host zeigt. Weichen sie ab, lehne den Vorschlag ab: Das Archiv wäre für einen anderen Host.",
	},
	textHovCompareSum: {
		"SHA-256 checksum of the archive",
		"SHA-256-Prüfsumme des Archivs",
	},
	textHovCompareSumHint: {
		"Compare it with the checksum the other host shows. If they differ, reject the proposal: the archive does not come from there.",
		"Vergleiche sie mit der Prüfsumme, die der andere Host zeigt. Weichen sie ab, lehne den Vorschlag ab: Das Archiv kommt nicht von dort.",
	},
	textHovCompare: {
		"Compare the fingerprint and the checksum with what the other host shows in Deployment > Proposals or in 'qhost stack handover list'. They must be the same.",
		"Vergleiche Fingerabdruck und Prüfsumme mit dem, was der andere Host in Deployment > Proposals oder mit 'qhost stack handover list' zeigt. Sie müssen gleich sein.",
	},
	textProblemHovFolderAbs: {
		"Give an absolute path, starting with a slash, or leave the field empty.",
		"Gib einen absoluten Pfad an, beginnend mit einem Schrägstrich, oder lass das Feld leer.",
	},
	textLeadHovRemove: {
		"The stack goes for good, with its data. Type its name and decide for each open port whether it is closed.",
		"Der Stack geht endgültig, mit seinen Daten. Tippe seinen Namen und entscheide je offenem Port, ob er geschlossen wird.",
	},
	textLeadHovResolve: {
		"An import broke off or nobody reported its end. Look at the stack on this host first, then say how it ended.",
		"Ein Import ist abgebrochen oder niemand hat sein Ende gemeldet. Sieh dir zuerst den Stack auf diesem Host an und sage dann, wie es ausging.",
	},
	textDetailHovSize: {
		"Size: %s",
		"Größe: %s",
	},
	textDetailHovKey: {
		"Key fingerprint: %s",
		"Fingerabdruck des Schlüssels: %s",
	},
	textDetailHovFolder: {
		"Folder: %s",
		"Ordner: %s",
	},
	textDetailHovSource: {
		"Source: %s",
		"Quelle: %s",
	},
	textDetailHovSum: {
		"SHA-256: %s",
		"SHA-256: %s",
	},
	textHovCell: {
		"%s with %s",
		"%s mit %s",
	},
	textHovKindOut: {
		"stack handover: out",
		"Stack-Übergabe: ab",
	},
	textHovKindIn: {
		"stack handover: in",
		"Stack-Übergabe: an",
	},
	textHovGone: {
		"This handover is no longer listed. It has ended.",
		"Diese Übergabe steht nicht mehr in der Liste. Sie ist beendet.",
	},
	textHovFieldStack: {
		"stack",
		"Stack",
	},
	textHovFieldPeer: {
		"other host",
		"anderer Host",
	},
	textHovFieldStation: {
		"station",
		"Station",
	},
	textHovFieldKey: {
		"key fingerprint",
		"Schlüssel",
	},
	textHovFieldSum: {
		"SHA-256",
		"SHA-256",
	},
	textHovFieldSize: {
		"received",
		"empfangen",
	},
	textHovFieldCreated: {
		"created",
		"angelegt",
	},
	textHovFieldProposal: {
		"proposal",
		"Vorschlag",
	},
	textHovSize: {
		"%s of %s",
		"%s von %s",
	},
	textHovNote: {
		"Note: %s",
		"Hinweis: %s",
	},
	textHovNeedsAdmin: {
		"Waits for an administrator",
		"Wartet auf einen Administrator",
	},
	textHovWaySource: {
		"Find out whether the stack runs on %s. If it does not, start it here with: sudo qhost stack start %s. If it does, remove it here with: sudo qhost stack remove %s. The handover then ends by itself.",
		"Finde heraus, ob der Stack auf %s läuft. Wenn nicht, starte ihn hier mit: sudo qhost stack start %s. Wenn ja, entferne ihn hier mit: sudo qhost stack remove %s. Die Übergabe endet dann von selbst.",
	},
	textHovWayTarget: {
		"An import broke off or nobody reported its end. Look at the stack %s on this host and at its data. Then end the handover with the key shown below: it asks whether the stack runs rightly here or nothing of it is left.",
		"Ein Import ist abgebrochen oder niemand hat sein Ende gemeldet. Sieh dir den Stack %s auf diesem Host und seine Daten an. Beende die Übergabe dann mit der unten gezeigten Taste: Sie fragt, ob der Stack hier richtig läuft oder nichts von ihm übrig ist.",
	},
	textHovNoResolve: {
		"Only an import that waits for an administrator is ended here. Other handovers end by themselves or through the control station.",
		"Hier endet nur ein Import, der auf einen Administrator wartet. Andere Übergaben enden von selbst oder über die Leitstelle.",
	},
	textKeyHovResolve: {
		"Resolve",
		"Übergabe klären",
	},
	textFieldHovOutcome: {
		"Outcome",
		"Ergebnis",
	},
	textHintHovOutcome: {
		"Choose what you found out by looking at the stack on this host.",
		"Wähle, was du beim Ansehen des Stacks auf diesem Host herausgefunden hast.",
	},
	textHovOutcomeImported: {
		"the stack runs rightly on this host",
		"der Stack läuft auf diesem Host richtig",
	},
	textHovOutcomeFailed: {
		"nothing of the stack is left on this host",
		"auf diesem Host ist nichts vom Stack übrig",
	},
	textAskHovResolve: {
		"End the handover of the stack %s with what you chose?",
		"Die Übergabe des Stacks %s mit deiner Wahl beenden?",
	},
	textHovSaysImported: {
		"You say that the stack runs rightly here. %s never starts it again by itself, and the control station may propose to remove it there. The command is refused if the stack is not set up here or is stopped.",
		"Du sagst, dass der Stack hier richtig läuft. %s startet ihn nie von selbst wieder, und die Leitstelle darf vorschlagen, ihn dort zu entfernen. Der Befehl wird abgelehnt, wenn der Stack hier nicht eingerichtet oder gestoppt ist.",
	},
	textHovSaysFailed: {
		"You say that nothing of the stack is left here. %s starts it again once the control station ends the handover. The command is refused while the stack is still set up here.",
		"Du sagst, dass hier nichts vom Stack übrig ist. %s startet ihn wieder, sobald die Leitstelle die Übergabe beendet. Der Befehl wird abgelehnt, solange der Stack hier noch eingerichtet ist.",
	},
	textDoneHovResolve: {
		"The handover of the stack %s ended.",
		"Die Übergabe des Stacks %s ist beendet.",
	},
}
