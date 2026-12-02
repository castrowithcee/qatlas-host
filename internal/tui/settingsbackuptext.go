package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Backups page of the Settings area.
const (
	textPageBackups         kittui.TextID = "page.backups"
	textKeyHostBackupsOff   kittui.TextID = "key.hostbackupsoff"
	textKeyHostBackupsOn    kittui.TextID = "key.hostbackupson"
	textHostBackupsOn       kittui.TextID = "hostbackups.on"
	textHostBackupsOff      kittui.TextID = "hostbackups.off"
	textHostBackupsUnusable kittui.TextID = "hostbackups.unusable"
	textHostBackupsOnBody   kittui.TextID = "hostbackups.onbody"
	textHostBackupsOffBody  kittui.TextID = "hostbackups.offbody"
	textHostBackupsProblem  kittui.TextID = "hostbackups.problem"
	textTitleHostBackups    kittui.TextID = "title.hostbackups"
	textAskHostBackupsOff   kittui.TextID = "ask.hostbackupsoff"
	textWhatHostBackupsOff  kittui.TextID = "what.hostbackupsoff"
	textAskHostBackupsOn    kittui.TextID = "ask.hostbackupson"
	textWhatHostBackupsOn   kittui.TextID = "what.hostbackupson"
	textDoneHostBackupsOff  kittui.TextID = "done.hostbackupsoff"
	textDoneHostBackupsOn   kittui.TextID = "done.hostbackupson"
)

func hostBackupsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageBackups:         "Backups",
		textKeyHostBackupsOff:   "switch off",
		textKeyHostBackupsOn:    "switch on",
		textHostBackupsOn:       "on",
		textHostBackupsOff:      "off",
		textHostBackupsUnusable: "file not usable",
		textHostBackupsOnBody: "Backups on this host are on. Before a run that changes a stack, its data is saved. A stack can switch its " +
			"own backups off in its Backup form.",
		textHostBackupsOffBody: "Backups on this host are off for all stacks. No run saves a stack's data first, and a rollback restores " +
			"only the commit. A backup you create yourself and a restore still work.",
		textHostBackupsProblem: "The backup switch of this host cannot be used: %s. The file is left as it is. Fix it or move it aside.",
		textTitleHostBackups:   "Backups on this host",
		textAskHostBackupsOff:  "Switch the backups of all stacks on this host off?",
		textWhatHostBackupsOff: "Then no run of any stack on this host is saved first, and a rollback takes back only the commit, " +
			"not the data.",
		textAskHostBackupsOn:   "Switch the backups of all stacks on this host on again?",
		textWhatHostBackupsOn:  "A run that changes a stack saves its data first again, unless the stack switched its own backups off.",
		textDoneHostBackupsOff: "Backups on this host are switched off.",
		textDoneHostBackupsOn:  "Backups on this host are switched on.",
	}
}

func hostBackupsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageBackups:         "Backups",
		textKeyHostBackupsOff:   "ausschalten",
		textKeyHostBackupsOn:    "einschalten",
		textHostBackupsOn:       "an",
		textHostBackupsOff:      "aus",
		textHostBackupsUnusable: "Datei nicht nutzbar",
		textHostBackupsOnBody: "Backups auf diesem Host sind an. Vor einem Lauf, der einen Stack ändert, werden seine Daten gesichert. " +
			"Ein Stack kann seine Backups im Formular Backup selbst ausschalten.",
		textHostBackupsOffBody: "Backups auf diesem Host sind für alle Stacks aus. Kein Lauf sichert vorher die Daten eines Stacks, und " +
			"ein Rollback stellt nur den Commit wieder her. Ein selbst erstelltes Backup und eine Wiederherstellung gehen weiter.",
		textHostBackupsProblem: "Der Backup-Schalter dieses Hosts ist nicht nutzbar: %s. Die Datei bleibt, wie sie ist. Behebe das oder lege sie beiseite.",
		textTitleHostBackups:   "Backups auf diesem Host",
		textAskHostBackupsOff:  "Die Backups aller Stacks auf diesem Host ausschalten?",
		textWhatHostBackupsOff: "Dann wird vor keinem Lauf eines Stacks auf diesem Host mehr gesichert, und ein Rollback nimmt nur den " +
			"Commit zurück, nicht die Daten.",
		textAskHostBackupsOn:   "Die Backups aller Stacks auf diesem Host wieder einschalten?",
		textWhatHostBackupsOn:  "Ein Lauf, der einen Stack ändert, sichert seine Daten wieder vorher, außer der Stack hat seine Backups selbst ausgeschaltet.",
		textDoneHostBackupsOff: "Backups auf diesem Host sind ausgeschaltet.",
		textDoneHostBackupsOn:  "Backups auf diesem Host sind eingeschaltet.",
	}
}
