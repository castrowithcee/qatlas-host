package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the comparison of a snapshot with this server, on the regular backup page.
const (
	textKeyBkCompare            kittui.TextID = "key.bkcompare"
	textTitleBkCompare          kittui.TextID = "title.bkcompare"
	textLeadBkCompare           kittui.TextID = "bkc.lead"
	textFieldBkComparePlan      kittui.TextID = "bkc.fieldplan"
	textHintBkComparePlan       kittui.TextID = "bkc.hintplan"
	textAskBkCompare            kittui.TextID = "bkc.ask"
	textWhatBkCompare           kittui.TextID = "bkc.what"
	textBkCompareFailed         kittui.TextID = "bkc.failed"
	textBkCompareHead           kittui.TextID = "bkc.head"
	textBkCompareSummary        kittui.TextID = "bkc.summary"
	textBkCompareFindings       kittui.TextID = "bkc.findings"
	textBkCompareNoFindings     kittui.TextID = "bkc.nofindings"
	textBkCompareFits           kittui.TextID = "bkc.fits"
	textBkComparePlan           kittui.TextID = "bkc.plan"
	textBkCompareConflict       kittui.TextID = "bkc.conflict"
	textBkCompareInfo           kittui.TextID = "bkc.info"
	textBkCompareAdvice         kittui.TextID = "bkc.advice"
	textBkComparePart           kittui.TextID = "bkc.part"
	textBkCompareFixed          kittui.TextID = "bkc.fixed"
	textAnswerBkCompareChoose   kittui.TextID = "bkc.answerchoose"
	textBkCompareMissing        kittui.TextID = "bkc.missing"
	textBkCompareMissingLarge   kittui.TextID = "bkc.missinglarge"
	textBkCompareMissingNewer   kittui.TextID = "bkc.missingnewer"
	textBkCompareMissingDamaged kittui.TextID = "bkc.missingdamaged"
	textBkCompareTake           kittui.TextID = "bkc.take"
	textBkCompareMerge          kittui.TextID = "bkc.merge"
	textBkCompareRecreate       kittui.TextID = "bkc.recreate"
	textBkCompareSkip           kittui.TextID = "bkc.skip"
)

// compareActionTexts name what a restore does with a part, by the word the comparison reports.
var compareActionTexts = map[string]kittui.TextID{"take": textBkCompareTake, "merge": textBkCompareMerge,
	"recreate": textBkCompareRecreate, "skip": textBkCompareSkip}

func init() {
	for id, p := range backupCompareTexts {
		backupRegularTexts[id] = p
	}
}

var backupCompareTexts = map[kittui.TextID][2]string{
	textKeyBkCompare:   {"compare", "vergleichen"},
	textTitleBkCompare: {"Compare with this server", "Mit diesem Server vergleichen"},
	textLeadBkCompare: {
		"Tick the parts the plan should show as chosen. This only changes the view: nothing is restored here, and parts that cannot work on this server are not in the list.",
		"Hake die Teile an, die der Plan als gewählt zeigen soll. Das ändert nur die Ansicht: Hier wird nichts wiederhergestellt, und Teile, die auf diesem Server nicht wirken können, stehen nicht in der Liste.",
	},
	textFieldBkComparePlan: {"Parts", "Teile"},
	textHintBkComparePlan:  {"space ticks a part", "Leertaste hakt ein Teil an"},
	textAskBkCompare: {
		"Compare the snapshot %s of the target %s with this server?",
		"Den Stand %s des Ziels %s mit diesem Server vergleichen?",
	},
	textWhatBkCompare: {
		"As root, Qatlas Host opens the repository with the key of the target and reads the description of the old server in the snapshot. It shows what fits, where problems are possible and what a restore does with each part. Nothing is changed and nothing is restored.",
		"Als root öffnet Qatlas Host das Repository mit dem Schlüssel des Ziels und liest die Beschreibung des alten Servers im Stand. Es zeigt, was passt, wo Probleme möglich sind und was eine Wiederherstellung mit jedem Teil tut. Nichts wird verändert und nichts wiederhergestellt.",
	},
	textBkCompareFailed: {"The snapshot %s could not be compared.", "Der Stand %s ließ sich nicht vergleichen."},
	textBkCompareHead: {
		"The snapshot %s of the target %s compared with this server",
		"Der Stand %s des Ziels %s im Vergleich mit diesem Server",
	},
	textBkCompareSummary: {
		"Possible conflicts: %d, notes: %d. No finding stops a restore.",
		"Mögliche Konflikte: %d, Hinweise: %d. Kein Befund verhindert eine Wiederherstellung.",
	},
	textBkCompareFindings:     {"Findings", "Befunde"},
	textBkCompareNoFindings:   {"None.", "Keine."},
	textBkCompareFits:         {"What fits", "Was passt"},
	textBkComparePlan:         {"Plan of a restore", "Plan der Wiederherstellung"},
	textBkCompareConflict:     {"Possible conflict", "Möglicher Konflikt"},
	textBkCompareInfo:         {"Note", "Hinweis"},
	textBkCompareAdvice:       {"What you can do: %s", "Was du tun kannst: %s"},
	textBkComparePart:         {"%s %s: %s, because %s", "%s %s: %s, weil %s"},
	textBkCompareFixed:        {"(fixed)", "(fest)"},
	textAnswerBkCompareChoose: {"choose parts", "Teile wählen"},
	textBkCompareMissing: {
		"This snapshot has no description of its server, so the needs, hardware, versions, accounts and ports cannot be compared. Only what the snapshot itself shows is.",
		"Dieser Stand hat keine Beschreibung seines Servers, daher lassen sich Bedarf, Hardware, Versionen, Konten und Ports nicht vergleichen, nur was der Stand selbst zeigt.",
	},
	textBkCompareMissingLarge: {
		"The description in this snapshot is larger than the limit and is not used. Only what the snapshot itself shows is compared.",
		"Die Beschreibung in diesem Stand ist größer als die Grenze und wird nicht genutzt. Verglichen wird nur, was der Stand selbst zeigt.",
	},
	textBkCompareMissingNewer: {
		"The description in this snapshot comes from a newer release of Qatlas Host than this one and is not used. Only what the snapshot itself shows is compared.",
		"Die Beschreibung in diesem Stand stammt von einem neueren Release von Qatlas Host als diesem und wird nicht genutzt. Verglichen wird nur, was der Stand selbst zeigt.",
	},
	textBkCompareMissingDamaged: {
		"The description in this snapshot is damaged and is not used. Only what the snapshot itself shows is compared.",
		"Die Beschreibung in diesem Stand ist beschädigt und wird nicht genutzt. Verglichen wird nur, was der Stand selbst zeigt.",
	},
	textBkCompareTake:     {"take over", "übernehmen"},
	textBkCompareMerge:    {"merge", "zusammenführen"},
	textBkCompareRecreate: {"recreate", "neu erzeugen"},
	textBkCompareSkip:     {"leave out", "auslassen"},
}
