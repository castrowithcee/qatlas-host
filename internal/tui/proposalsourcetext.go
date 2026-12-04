package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kind source-changes.
const (
	textPropKindSourceChanges  kittui.TextID = "prop.kind.sourcechanges"
	textPropSrcFolder          kittui.TextID = "prop.src.folder"
	textPropSrcActionCommit    kittui.TextID = "prop.src.actioncommit"
	textPropSrcActionDiscard   kittui.TextID = "prop.src.actiondiscard"
	textPropSrcFiles           kittui.TextID = "prop.src.files"
	textPropSrcStacks          kittui.TextID = "prop.src.stacks"
	textPropSrcNoStacks        kittui.TextID = "prop.src.nostacks"
	textPropSrcRuns            kittui.TextID = "prop.src.runs"
	textPropSrcPush            kittui.TextID = "prop.src.push"
	textPropSrcLoss            kittui.TextID = "prop.src.loss"
	textPropSrcDiffRoot        kittui.TextID = "prop.src.diffroot"
	textPropSrcDiffMore        kittui.TextID = "prop.src.diffmore"
	textPropSrcDiffFailed      kittui.TextID = "prop.src.difffailed"
	textPropSrcMoved           kittui.TextID = "prop.src.moved"
	textAskProposalSrcCommit   kittui.TextID = "ask.propsrc.commit"
	textAskProposalSrcDiscard  kittui.TextID = "ask.propsrc.discard"
	textWhatProposalSrcCommit  kittui.TextID = "what.propsrc.commit"
	textWhatProposalSrcDiscard kittui.TextID = "what.propsrc.discard"
	textDonePropSrcDiscarded   kittui.TextID = "done.propsrc.discarded"
)

func proposalSourceChangesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindSourceChanges: "local changes",
		textPropSrcFolder:         "folder: %s",
		textPropSrcActionCommit:   "action: commit these files",
		textPropSrcActionDiscard:  "action: DISCARD the local changes of these files",
		textPropSrcFiles:          "files (%d):",
		textPropSrcStacks:         "affected stacks: %s",
		textPropSrcNoStacks:       "No stack is affected: none of the files belongs to a stack.",
		textPropSrcRuns:           "After the commit, a run deploys the affected stacks again with these files.",
		textPropSrcPush:           "The commit is pushed to the remote of the folder, if it has one, after a check for secrets.",
		textPropSrcLoss:           "!! The local changes of these files are deleted. They cannot be brought back.",
		textPropSrcDiffRoot:       "Only root sees the diff of the files, because it can hold secrets. Open this interface as root, or run sudo qhost source diff.",
		textPropSrcDiffMore:       "The diff of %d more files is not shown. Read it with sudo qhost source diff.",
		textPropSrcDiffFailed:     "The diff cannot be read: %s",
		textPropSrcMoved:          "The folder changed since the proposal was submitted: its head moved, or a file is no longer changed as listed. Reject the proposal and ask for a new one.",
		textAskProposalSrcCommit:  "Approve proposal %s and commit these files?",
		textAskProposalSrcDiscard: "Approve proposal %s and DELETE the local changes of these files?",
		textWhatProposalSrcCommit: "Yes runs the command shown. It marks the proposal as approved, then commits exactly these files, as qhost source commit does, with the check for secrets and the push. " +
			"It refuses and changes nothing if the head or a file is not as it was when the proposal was submitted.",
		textWhatProposalSrcDiscard: "Yes runs the command shown. It marks the proposal as approved, then deletes the local changes of exactly these files, as qhost source discard does. They cannot be brought back. " +
			"It refuses and changes nothing if the head or a file is not as it was when the proposal was submitted.",
		textDonePropSrcDiscarded: "Discarded the local changes of %d files.",
	}
}

func proposalSourceChangesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindSourceChanges: "lokale Änderungen",
		textPropSrcFolder:         "Ordner: %s",
		textPropSrcActionCommit:   "Aktion: diese Dateien committen",
		textPropSrcActionDiscard:  "Aktion: lokale Änderungen dieser Dateien VERWERFEN",
		textPropSrcFiles:          "Dateien (%d):",
		textPropSrcStacks:         "betroffene Stacks: %s",
		textPropSrcNoStacks:       "Kein Stack ist betroffen: Keine der Dateien gehört zu einem Stack.",
		textPropSrcRuns:           "Nach dem Commit rollt ein Lauf die betroffenen Stacks mit diesen Dateien neu aus.",
		textPropSrcPush:           "Der Commit wird nach einer Prüfung auf Secrets ins Remote des Ordners gepusht, falls er eines hat.",
		textPropSrcLoss:           "!! Die lokalen Änderungen dieser Dateien werden gelöscht. Sie lassen sich nicht zurückholen.",
		textPropSrcDiffRoot:       "Nur root sieht den Diff der Dateien, weil er Secrets enthalten kann. Öffne diese Oberfläche als root oder führe sudo qhost source diff aus.",
		textPropSrcDiffMore:       "Der Diff von %d weiteren Dateien wird nicht gezeigt. Lies ihn mit sudo qhost source diff.",
		textPropSrcDiffFailed:     "Der Diff lässt sich nicht lesen: %s",
		textPropSrcMoved:          "Der Ordner hat sich seit dem Einreichen geändert: Sein Head ist weitergerückt, oder eine Datei ist nicht mehr wie aufgelistet geändert. Lehne den Vorschlag ab und bitte um einen neuen.",
		textAskProposalSrcCommit:  "Vorschlag %s freigeben und diese Dateien committen?",
		textAskProposalSrcDiscard: "Vorschlag %s freigeben und die lokalen Änderungen dieser Dateien LÖSCHEN?",
		textWhatProposalSrcCommit: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben und committet dann genau diese Dateien, so wie qhost source commit es tut, mit Prüfung auf Secrets und Push. " +
			"Er lehnt ab und ändert nichts, wenn Head oder eine Datei nicht mehr so ist wie beim Einreichen.",
		textWhatProposalSrcDiscard: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben und löscht dann die lokalen Änderungen genau dieser Dateien, so wie qhost source discard es tut. Sie lassen sich nicht zurückholen. " +
			"Er lehnt ab und ändert nichts, wenn Head oder eine Datei nicht mehr so ist wie beim Einreichen.",
		textDonePropSrcDiscarded: "Lokale Änderungen von %d Dateien verworfen.",
	}
}
