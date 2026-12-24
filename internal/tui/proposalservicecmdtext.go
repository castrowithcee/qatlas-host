package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kinds stack-backup, notify-test, host-notify-test and window-reset.
const (
	textPropKindBackup      kittui.TextID = "prop.kind.backup"
	textPropKindTest        kittui.TextID = "prop.kind.test"
	textPropKindHostTest    kittui.TextID = "prop.kind.hosttest"
	textPropKindReset       kittui.TextID = "prop.kind.reset"
	textPropActChannel      kittui.TextID = "prop.act.channel"
	textPropActNoContent    kittui.TextID = "prop.act.nocontent"
	textPropActBackup       kittui.TextID = "prop.act.backup"
	textPropActBackupKeep   kittui.TextID = "prop.act.backupkeep"
	textPropActTest         kittui.TextID = "prop.act.test"
	textPropActWindow       kittui.TextID = "prop.act.window"
	textPropActTargetMail   kittui.TextID = "prop.act.target.mail"
	textPropActTargetChat   kittui.TextID = "prop.act.target.chat"
	textPropActTargetHidden kittui.TextID = "prop.act.target.hidden"
	textPropActNoChannel    kittui.TextID = "prop.act.nochannel"
	textPropActNoOwnWindow  kittui.TextID = "prop.act.noownwindow"
	textAskPropBackup       kittui.TextID = "ask.propbackup"
	textAskPropTest         kittui.TextID = "ask.proptest"
	textAskPropReset        kittui.TextID = "ask.propreset"
	textWhatPropAction      kittui.TextID = "what.propaction"
	textDonePropBackup      kittui.TextID = "done.propbackup"
	textDonePropTest        kittui.TextID = "done.proptest"
	textDonePropReset       kittui.TextID = "done.propreset"
)

func proposalServiceCmdEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindBackup:    "stack backup",
		textPropKindTest:      "channel test",
		textPropKindHostTest:  "host channel test",
		textPropKindReset:     "window reset",
		textPropActChannel:    "channel: %s",
		textPropActNoContent:  "No further content: the proposal asks to remove the own maintenance window of this engine.",
		textPropActBackup:     "Stack %s is stopped, its data folders and volumes are saved, and then it is started again. It is down while the backup runs, which can take long. Nothing is changed in its files.",
		textPropActBackupKeep: "The stack has %d backups now. Afterwards the backups beyond its retention limits are deleted for good, oldest first.",
		textPropActTest: "One short test message is sent through the channel %s (%s), once and without retries. Target: %s. " +
			"The message leaves this host. Nothing else changes.",
		textPropActWindow: "The own maintenance window of this engine (%s) is removed. Its maintenance runs then follow the host window, " +
			"or the default window while the host has none. The host window is not touched.",
		textPropActTargetMail:   "mail to %s through %s",
		textPropActTargetChat:   "the Telegram chat %s",
		textPropActTargetHidden: "the address kept in the credential store, which is not shown here",
		textPropActNoChannel:    "The channel does not exist any more. The proposal cannot be approved. Reject it.",
		textPropActNoOwnWindow:  "This engine follows the host window already, so there is nothing to remove. The proposal cannot be approved. Reject it.",
		textAskPropBackup:       "Approve proposal %s and back up the stack %s now?",
		textAskPropTest:         "Approve proposal %s and send a test message through the channel %s?",
		textAskPropReset:        "Approve proposal %s and remove the own maintenance window?",
		textWhatPropAction: "Yes runs the command shown. It marks the proposal as approved, reads the proposal and what it acts on again, " +
			"and then runs the same command as Qatlas Host does by hand. Nothing is done if either differs from what you saw. The result is kept on the proposal.",
		textDonePropBackup: "The stack %s is backed up.",
		textDonePropTest:   "The test message through the channel %s was sent.",
		textDonePropReset:  "The own maintenance window is removed. The engine follows the host window again.",
	}
}

func proposalServiceCmdGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindBackup:    "Stack sichern",
		textPropKindTest:      "Kanal testen",
		textPropKindHostTest:  "Host-Kanal testen",
		textPropKindReset:     "Fenster zurücksetzen",
		textPropActChannel:    "Kanal: %s",
		textPropActNoContent:  "Kein weiterer Inhalt: Der Vorschlag bittet darum, das eigene Wartungsfenster dieser Engine zu entfernen.",
		textPropActBackup:     "Der Stack %s wird angehalten, seine Datenordner und Volumes werden gesichert, dann wird er wieder gestartet. Während der Sicherung steht er still, das kann lange dauern. An seinen Dateien ändert sich nichts.",
		textPropActBackupKeep: "Der Stack hat jetzt %d Backups. Danach werden die Backups über seine Aufbewahrungsgrenzen hinaus endgültig gelöscht, die ältesten zuerst.",
		textPropActTest: "Eine kurze Testnachricht geht einmal und ohne Wiederholung über den Kanal %s (%s). Ziel: %s. " +
			"Die Nachricht verlässt diesen Host. Sonst ändert sich nichts.",
		textPropActWindow: "Das eigene Wartungsfenster dieser Engine (%s) wird entfernt. Ihre Wartungsläufe folgen dann dem Fenster des Hosts, " +
			"oder dem Standardfenster, solange der Host keines hat. Das Fenster des Hosts bleibt unberührt.",
		textPropActTargetMail:   "Mail an %s über %s",
		textPropActTargetChat:   "den Telegram-Chat %s",
		textPropActTargetHidden: "die im Zugangsspeicher abgelegte Adresse, die hier nicht angezeigt wird",
		textPropActNoChannel:    "Den Kanal gibt es nicht mehr. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textPropActNoOwnWindow:  "Diese Engine folgt schon dem Fenster des Hosts, es gibt nichts zu entfernen. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textAskPropBackup:       "Vorschlag %s freigeben und den Stack %s jetzt sichern?",
		textAskPropTest:         "Vorschlag %s freigeben und eine Testnachricht über den Kanal %s senden?",
		textAskPropReset:        "Vorschlag %s freigeben und das eigene Wartungsfenster entfernen?",
		textWhatPropAction: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben, liest den Vorschlag und das, worauf er wirkt, noch einmal " +
			"und führt dann denselben Befehl aus wie Qatlas Host von Hand. Weicht eines von beiden vom Gezeigten ab, geschieht nichts. Das Ergebnis bleibt am Vorschlag.",
		textDonePropBackup: "Der Stack %s ist gesichert.",
		textDonePropTest:   "Die Testnachricht über den Kanal %s wurde gesendet.",
		textDonePropReset:  "Das eigene Wartungsfenster ist entfernt. Die Engine folgt wieder dem Fenster des Hosts.",
	}
}
