package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kinds storage-clean, host-storage-clean and hook-service-refresh.
const (
	textPropKindClean             kittui.TextID = "prop.kind.clean"
	textPropKindHostClean         kittui.TextID = "prop.kind.hostclean"
	textPropKindHook              kittui.TextID = "prop.kind.hook"
	textPropActNoContentClean     kittui.TextID = "prop.act.nocontent.clean"
	textPropActNoContentHostClean kittui.TextID = "prop.act.nocontent.hostclean"
	textPropActNoContentHook      kittui.TextID = "prop.act.nocontent.hook"
	textPropActClean              kittui.TextID = "prop.act.clean"
	textPropActHostClean          kittui.TextID = "prop.act.hostclean"
	textPropActHook               kittui.TextID = "prop.act.hook"
	textPropActNoReceiver         kittui.TextID = "prop.act.noreceiver"
	textAskPropClean              kittui.TextID = "ask.propclean"
	textAskPropHostClean          kittui.TextID = "ask.prophostclean"
	textAskPropHook               kittui.TextID = "ask.prophook"
	textDonePropClean             kittui.TextID = "done.propclean"
	textDonePropHostClean         kittui.TextID = "done.prophostclean"
	textDonePropHook              kittui.TextID = "done.prophook"
)

func proposalCleanEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindClean:             "storage cleanup",
		textPropKindHostClean:         "host storage cleanup",
		textPropKindHook:              "webhook refresh",
		textPropActNoContentClean:     "No further content: the proposal asks to delete the expired data of the deploy service of this engine.",
		textPropActNoContentHostClean: "No further content: the proposal asks to delete the expired data of the host service.",
		textPropActNoContentHook:      "No further content: the proposal asks to restart the webhook receiver with the unit of this program.",
		textPropActClean: "Expired logs and history entries of the deploy service of this engine (action log, service log, release note cache) are deleted for good, " +
			"as each store would delete them itself at its next write. Entries inside their retention are kept. A deleted entry cannot be restored. " +
			"Backups, run history, channels and settings are not touched.",
		textPropActHostClean: "Expired logs and history entries of the host service (usage history, action log, closed proposals) are deleted for good, " +
			"as each store would delete them itself at its next write. Entries inside their retention are kept. A deleted entry cannot be restored. " +
			"The usage history is compacted afterwards, which needs free space as large as its file. Backups, channels and settings are not touched.",
		textPropActHook: "The webhook receiver (listens on %s, %d hooks) is restarted, so it is not reachable for a moment and a call in that moment is lost. " +
			"If its unit file differs from the one of this program, the file is rewritten and systemd reloads its units first. Hooks, secrets and the address stay as they are.",
		textPropActNoReceiver: "The webhook receiver is not set up any more, so there is nothing to refresh. The proposal cannot be approved; reject it.",
		textAskPropClean:      "Approve proposal %s and delete the expired data of the deploy service of this engine for good?",
		textAskPropHostClean:  "Approve proposal %s and delete the expired data of the host service for good?",
		textAskPropHook:       "Approve proposal %s and restart the webhook receiver?",
		textDonePropClean:     "The expired data of the deploy service is deleted.",
		textDonePropHostClean: "The expired data of the host service is deleted.",
		textDonePropHook:      "The webhook receiver is restarted with the unit of this program.",
	}
}

func proposalCleanGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindClean:             "Speicher aufräumen",
		textPropKindHostClean:         "Host-Speicher aufräumen",
		textPropKindHook:              "Webhook auffrischen",
		textPropActNoContentClean:     "Kein weiterer Inhalt: Der Vorschlag bittet darum, die abgelaufenen Daten des Deploy-Dienstes dieser Engine zu löschen.",
		textPropActNoContentHostClean: "Kein weiterer Inhalt: Der Vorschlag bittet darum, die abgelaufenen Daten des Host-Dienstes zu löschen.",
		textPropActNoContentHook:      "Kein weiterer Inhalt: Der Vorschlag bittet darum, den Webhook-Empfänger mit der Unit dieses Programms neu zu starten.",
		textPropActClean: "Abgelaufene Protokolle und Verlaufseinträge des Deploy-Dienstes dieser Engine (Aktionsprotokoll, Dienstprotokoll, Zwischenspeicher der Release-Notes) werden endgültig gelöscht, " +
			"so wie jeder Speicher sie bei seinem nächsten Schreiben selbst löschen würde. Einträge innerhalb ihrer Aufbewahrung bleiben. Ein gelöschter Eintrag lässt sich nicht wiederherstellen. " +
			"Backups, Run-Historie, Kanäle und Einstellungen bleiben unberührt.",
		textPropActHostClean: "Abgelaufene Protokolle und Verlaufseinträge des Host-Dienstes (Lastverlauf, Aktionsprotokoll, abgeschlossene Vorschläge) werden endgültig gelöscht, " +
			"so wie jeder Speicher sie bei seinem nächsten Schreiben selbst löschen würde. Einträge innerhalb ihrer Aufbewahrung bleiben. Ein gelöschter Eintrag lässt sich nicht wiederherstellen. " +
			"Der Lastverlauf wird danach verdichtet, das braucht freien Platz so groß wie seine Datei. Backups, Kanäle und Einstellungen bleiben unberührt.",
		textPropActHook: "Der Webhook-Empfänger (hört auf %s, %d Hooks) wird neu gestartet, ist also kurz nicht erreichbar, und ein Aufruf in diesem Moment geht verloren. " +
			"Weicht seine Unit-Datei von der dieses Programms ab, wird die Datei neu geschrieben und systemd lädt seine Units zuerst neu. Hooks, Geheimnisse und Adresse bleiben, wie sie sind.",
		textPropActNoReceiver: "Der Webhook-Empfänger ist nicht mehr eingerichtet, es gibt nichts aufzufrischen. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textAskPropClean:      "Vorschlag %s freigeben und die abgelaufenen Daten des Deploy-Dienstes dieser Engine endgültig löschen?",
		textAskPropHostClean:  "Vorschlag %s freigeben und die abgelaufenen Daten des Host-Dienstes endgültig löschen?",
		textAskPropHook:       "Vorschlag %s freigeben und den Webhook-Empfänger neu starten?",
		textDonePropClean:     "Die abgelaufenen Daten des Deploy-Dienstes sind gelöscht.",
		textDonePropHostClean: "Die abgelaufenen Daten des Host-Dienstes sind gelöscht.",
		textDonePropHook:      "Der Webhook-Empfänger ist mit der Unit dieses Programms neu gestartet.",
	}
}
