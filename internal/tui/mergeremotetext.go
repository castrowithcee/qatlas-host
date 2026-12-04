package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of merging the remote into a stack folder. The commit lines come from the texts of following it.
const (
	textKeyMerge         kittui.TextID = "key.merge"
	textTitleMerge       kittui.TextID = "title.merge"
	textAskMergePreview  kittui.TextID = "ask.mergepreview"
	textWhatMergePreview kittui.TextID = "what.mergepreview"
	textAskMerge         kittui.TextID = "ask.merge"
	textWhatMerge        kittui.TextID = "what.merge"
	textDoneMerged       kittui.TextID = "done.merged"
)

func mergeEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyMerge:         "merge remote",
		textTitleMerge:       "Merge the remote",
		textAskMergePreview:  "Show what merging the remote into %s would do?",
		textWhatMergePreview: "The working copy has commits the remote branch lacks. Nothing changes yet.",
		textAskMerge:         "Merge the remote into %[1]d local commit(s) of %[2]s and push the merge?",
		textWhatMerge: "A merge commit joins the local commits and the remote commit, and the branch moves to it. Files that are not " +
			"committed stay. Both sides must not change the same file. The merge is pushed and cannot be undone. Afterwards the " +
			"next poll deploys the stacks named below again.",
		textDoneMerged: "%s has the remote merged in. The merge commit:",
	}
}

func mergeGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyMerge:         "Remote mergen",
		textTitleMerge:       "Den Remote mergen",
		textAskMergePreview:  "Zeigen, was das Mergen des Remotes in %s täte?",
		textWhatMergePreview: "Die Arbeitskopie hat Commits, die dem Remote-Zweig fehlen. Noch ändert sich nichts.",
		textAskMerge:         "Den Remote in %[1]d lokale(n) Commit(s) von %[2]s mergen und den Merge pushen?",
		textWhatMerge: "Ein Merge-Commit verbindet die lokalen Commits mit dem Remote-Commit, und der Zweig wechselt darauf. Nicht " +
			"committete Dateien bleiben. Beide Seiten dürfen nicht dieselbe Datei geändert haben. Der Merge wird gepusht und lässt " +
			"sich nicht zurücknehmen. Danach rollt der nächste Abruf die unten genannten Stacks neu aus.",
		textDoneMerged: "%s hat den Remote eingemergt. Der Merge-Commit:",
	}
}
