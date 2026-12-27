package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts about backups that exist without qhost, on the regular backup page.
const (
	textBkfHead       kittui.TextID = "bkf.head"
	textBkfItem       kittui.TextID = "bkf.item"
	textBkfMore       kittui.TextID = "bkf.more"
	textBkfNote       kittui.TextID = "bkf.note"
	textBkfUnreadable kittui.TextID = "bkf.unreadable"
	textBkfTimer      kittui.TextID = "bkf.timer"
	textBkfCron       kittui.TextID = "bkf.cron"
	textBkfConfig     kittui.TextID = "bkf.config"
)

// init adds the texts to those of the page, so the page has one source for its texts.
func init() {
	for id, p := range backupForeignTexts {
		backupRegularTexts[id] = p
	}
}

var backupForeignTexts = map[kittui.TextID][2]string{
	textBkfHead: {
		"Backups with restic or borg that exist but Qatlas Host does not run: %d",
		"Backups mit restic oder borg, die es gibt und die Qatlas Host nicht führt: %d",
	},
	textBkfItem: {
		"%s, started by %s %s, repository %s, schedule %s, last run %s",
		"%s, gestartet über %s %s, Repository %s, Zeitplan %s, letzter Lauf %s",
	},
	textBkfMore: {"and %d more, 'qhost backup found' lists all", "und %d weitere, 'qhost backup found' listet alle"},
	textBkfNote: {
		"They keep running as they are until you take one over with its key on this page.",
		"Sie laufen unverändert weiter, bis du eines mit der Taste dieser Seite übernimmst.",
	},
	textBkfUnreadable: {
		"Not readable without sudo: %s. 'sudo qhost backup found' reads them.",
		"Ohne sudo nicht lesbar: %s. 'sudo qhost backup found' liest sie.",
	},
	textBkfTimer:  {"timer", "Timer"},
	textBkfCron:   {"cron", "cron"},
	textBkfConfig: {"config file", "Konfigurationsdatei"},
}
