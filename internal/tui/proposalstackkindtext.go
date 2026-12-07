package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kinds stack-promote and stack-datadir. The labels of stack, reason, owner and mode are
// those of stack-hold and of the data directory form.
const (
	textPropKindPromote         kittui.TextID = "prop.kind.promote"
	textPropPromoteSource       kittui.TextID = "prop.promote.source"
	textPropPromoteCommit       kittui.TextID = "prop.promote.commit"
	textPropPromoteSkipped      kittui.TextID = "prop.promote.skipped"
	textPropPromoteEffect       kittui.TextID = "prop.promote.effect"
	textPropPromoteNothing      kittui.TextID = "prop.promote.nothing"
	textAskProposalPromote      kittui.TextID = "ask.proppromote"
	textWhatProposalPromoteSudo kittui.TextID = "what.proppromote.sudo"
	textDonePropPromote         kittui.TextID = "done.proppromote"
	textPropKindDatadir         kittui.TextID = "prop.kind.datadir"
	textPropDatadirOwnerAuto    kittui.TextID = "prop.datadir.ownerauto"
	textPropDatadirDirs         kittui.TextID = "prop.datadir.dirs"
	textPropDatadirEffect       kittui.TextID = "prop.datadir.effect"
	textPropDatadirNone         kittui.TextID = "prop.datadir.none"
	textPropDatadirNoOwner      kittui.TextID = "prop.datadir.noowner"
	textAskProposalDatadir      kittui.TextID = "ask.propdatadir"
	textWhatProposalDatadirSudo kittui.TextID = "what.propdatadir.sudo"
	textDonePropDatadir         kittui.TextID = "done.propdatadir"
)

func proposalStackKindEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindPromote:   "stack promote",
		textPropPromoteSource: "source: %s",
		textPropPromoteCommit: "The versions are read from the commit %s that the source %s deployed last, not from its working copy. " +
			"If it deploys another commit before the approval runs, nothing is applied.",
		textPropPromoteSkipped: "Left alone: %s (%s).",
		textPropPromoteEffect: "Stack %s: a run starts that sets these versions. The new images are pulled first while the stack keeps running. " +
			"A stack with backup rules is then stopped and its data backed up, which takes it offline for that time. " +
			"All versions are committed to its .env in one commit and pushed, the stack is started and checked. " +
			"If a step fails, the run is rolled back and the data restored from the backup of the run.",
		textPropPromoteNothing: "The stack already has the versions of the source, or the source cannot be promoted from now. The proposal cannot be approved; reject it.",
		textAskProposalPromote: "Approve proposal %s and promote the versions of %s to the stack %s?",
		textWhatProposalPromoteSudo: "Yes runs the command shown. It marks the proposal as approved and then runs the same command as qhost stack promote does by hand, " +
			"bound to the source commit you saw. It refuses and applies nothing if the proposal or that commit differs from what you saw. The result is kept on the proposal.",
		textDonePropPromote:      "Promoted the versions of %s to the stack %s.",
		textPropKindDatadir:      "data directories",
		textPropDatadirOwnerAuto: "the one the finding proposes",
		textPropDatadirDirs:      "Stack %s: these directories are missing and are created below its folder, with owner %s and mode %s:",
		textPropDatadirEffect: "No existing directory is changed and nothing outside the stack folder is touched. " +
			"Then a run of the stack starts at the commit of the working copy. A deployed stack with backup rules is stopped for its backup and offline meanwhile, " +
			"and a failed run is rolled back.",
		textPropDatadirNone:    "The stack has no missing data directory now. The proposal cannot be approved; reject it.",
		textPropDatadirNoOwner: "The finding proposes no single owner and the proposal names none. The proposal cannot be approved; reject it.",
		textAskProposalDatadir: "Approve proposal %s and create the missing data directories as %s with mode %s and deploy the stack %s?",
		textWhatProposalDatadirSudo: "Yes runs the command shown. It marks the proposal as approved, creates the directories as root and starts a run of the stack, " +
			"like qhost stack datadir does by hand. It refuses and applies nothing if the proposal or the list of directories differs from what you saw. The result is kept on the proposal.",
		textDonePropDatadir: "Created the data directories of the stack %s and started a run.",
	}
}

func proposalStackKindGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindPromote:   "Stack-Versionen übernehmen",
		textPropPromoteSource: "Quelle: %s",
		textPropPromoteCommit: "Die Versionen werden aus dem Commit %s gelesen, den die Quelle %s zuletzt ausgerollt hat, nicht aus ihrer Arbeitskopie. " +
			"Rollt sie vorher einen anderen Commit aus, wird nichts angewendet.",
		textPropPromoteSkipped: "Bleibt unverändert: %s (%s).",
		textPropPromoteEffect: "Stack %s: Ein Lauf startet und setzt diese Versionen. Die neuen Images werden zuerst geladen, während der Stack weiterläuft. " +
			"Ein Stack mit Backup-Regeln wird danach gestoppt und seine Daten werden gesichert, dadurch ist er in dieser Zeit offline. " +
			"Alle Versionen kommen in einem Commit in seine .env und werden gepusht, der Stack wird gestartet und geprüft. " +
			"Scheitert ein Schritt, wird der Lauf zurückgerollt und die Daten aus dem Backup des Laufs wiederhergestellt.",
		textPropPromoteNothing: "Der Stack hat die Versionen der Quelle schon, oder von der Quelle lässt sich jetzt nicht übernehmen. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textAskProposalPromote: "Vorschlag %s freigeben und die Versionen von %s auf den Stack %s übernehmen?",
		textWhatProposalPromoteSudo: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben und führt dann denselben Befehl aus wie qhost stack promote von Hand, " +
			"gebunden an den Quell-Commit, den du gesehen hast. Er lehnt ab und wendet nichts an, wenn der Vorschlag oder dieser Commit von deiner Ansicht abweicht. Das Ergebnis bleibt am Vorschlag.",
		textDonePropPromote:      "Versionen von %s auf den Stack %s übernommen.",
		textPropKindDatadir:      "Datenordner",
		textPropDatadirOwnerAuto: "der, den der Befund vorschlägt",
		textPropDatadirDirs:      "Stack %s: Diese Ordner fehlen und werden unter seinem Ordner angelegt, mit Eigentümer %s und Modus %s:",
		textPropDatadirEffect: "Kein vorhandener Ordner wird geändert und nichts außerhalb des Stack-Ordners berührt. " +
			"Danach startet ein Lauf des Stacks beim Commit der Arbeitskopie. Ein ausgerollter Stack mit Backup-Regeln wird für sein Backup gestoppt und ist dabei offline, " +
			"ein gescheiterter Lauf wird zurückgerollt.",
		textPropDatadirNone:    "Der Stack hat jetzt keinen fehlenden Datenordner. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textPropDatadirNoOwner: "Der Befund schlägt keinen einzelnen Eigentümer vor und der Vorschlag nennt keinen. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textAskProposalDatadir: "Vorschlag %s freigeben, die fehlenden Datenordner als %s mit Modus %s anlegen und den Stack %s ausrollen?",
		textWhatProposalDatadirSudo: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben, legt die Ordner als root an und startet einen Lauf des Stacks, " +
			"wie qhost stack datadir von Hand. Er lehnt ab und wendet nichts an, wenn der Vorschlag oder die Liste der Ordner von deiner Ansicht abweicht. Das Ergebnis bleibt am Vorschlag.",
		textDonePropDatadir: "Datenordner des Stacks %s angelegt und einen Lauf gestartet.",
	}
}
