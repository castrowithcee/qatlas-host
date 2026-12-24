package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of Host > Services. The description of a service and the lines of its log come from the host and
// stay as they are.
const (
	textPageServices kittui.TextID = "system.page.services"
	textColService   kittui.TextID = "col.service"
	textColBoot      kittui.TextID = "col.boot"
	textColDesc      kittui.TextID = "col.servicedesc"

	textSvcReading  kittui.TextID = "svc.reading"
	textSvcEmpty    kittui.TextID = "svc.empty"
	textSvcFailed   kittui.TextID = "svc.failed"
	textSvcRunning  kittui.TextID = "svc.state.running"
	textSvcStopped  kittui.TextID = "svc.state.stopped"
	textSvcFailedSt kittui.TextID = "svc.state.failed"
	textSvcBootNeed kittui.TextID = "svc.boot.need"
	textSvcBootMask kittui.TextID = "svc.boot.masked"
	textSvcOwnTag   kittui.TextID = "svc.owntag"
	textSvcOwnNote  kittui.TextID = "svc.ownnote"

	textSvcHeadDesc  kittui.TextID = "svc.head.desc"
	textSvcHeadState kittui.TextID = "svc.head.state"
	textSvcHeadSince kittui.TextID = "svc.head.since"
	textSvcHeadBoot  kittui.TextID = "svc.head.boot"
	textSvcHeadLog   kittui.TextID = "svc.head.log"
	textSvcStateLine kittui.TextID = "svc.stateline"
	textSvcUnknown   kittui.TextID = "svc.unknown"
	textSvcLogRead   kittui.TextID = "svc.log.reading"
	textSvcLogEmpty  kittui.TextID = "svc.log.empty"
	textSvcLogDenied kittui.TextID = "svc.log.denied"
	textSvcLogFailed kittui.TextID = "svc.log.failed"
	textSvcGone      kittui.TextID = "svc.gone"

	textKeySvcView    kittui.TextID = "key.svcview"
	textKeyBootOn     kittui.TextID = "key.bootson"
	textKeyBootOff    kittui.TextID = "key.bootsoff"
	textSvcNotNow     kittui.TextID = "svc.notnow"
	textAskSvcStart   kittui.TextID = "ask.svcstart"
	textAskSvcStop    kittui.TextID = "ask.svcstop"
	textAskSvcRestart kittui.TextID = "ask.svcrestart"
	textAskSvcEnable  kittui.TextID = "ask.svcenable"
	textAskSvcDisable kittui.TextID = "ask.svcdisable"
	textAskSvcLog     kittui.TextID = "ask.svclog"
	textWhatSvcLog    kittui.TextID = "what.svclog"
)

func servicesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageServices: "Services", textColService: "service", textColBoot: "at boot", textColDesc: "description",
		textSvcReading: "Reading the services of the host...", textSvcEmpty: "No services found.",
		textSvcFailed:  "The services could not be read: %s",
		textSvcRunning: "running", textSvcStopped: "stopped", textSvcFailedSt: "failed",
		textSvcBootNeed: "when needed", textSvcBootMask: "blocked",
		textSvcOwnTag:   "managed by Qatlas Host",
		textSvcOwnNote:  "%s is a service of Qatlas Host. Qatlas Host manages it itself (see qhost doctor and qhost update), so this page offers no action for it.",
		textSvcHeadDesc: "Description", textSvcHeadState: "State", textSvcHeadSince: "Since", textSvcHeadBoot: "Starts at boot",
		textSvcHeadLog: "Last log lines", textSvcStateLine: "%s (systemd: %s, %s)", textSvcUnknown: "unknown",
		textSvcLogRead:   "Reading the log...",
		textSvcLogEmpty:  "The service has not logged anything yet.",
		textSvcLogDenied: "The log was not read: it needs root or the group adm or systemd-journal. Reload asks to read it with sudo.",
		textSvcLogFailed: "The log could not be read: %s",
		textSvcGone:      "%s is no longer known to the system.",
		textKeySvcView:   "open", textKeyBootOn: "boot on", textKeyBootOff: "boot off",
		textSvcNotNow:     "That does not apply to %s as it is now.",
		textAskSvcStart:   "Start %s now?",
		textAskSvcStop:    "Stop %s now?",
		textAskSvcRestart: "Restart %s?",
		textAskSvcEnable:  "Start %s at every boot?",
		textAskSvcDisable: "Stop starting %s at boot?",
		textAskSvcLog:     "Only root may read the log of %s. Read it with sudo?",
		textWhatSvcLog:    "sudo asks for your password. Nothing is changed.",
	}
}

func servicesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageServices: "Dienste", textColService: "Dienst", textColBoot: "beim Hochfahren", textColDesc: "Beschreibung",
		textSvcReading: "Die Dienste des Hosts werden gelesen...", textSvcEmpty: "Keine Dienste gefunden.",
		textSvcFailed:  "Die Dienste ließen sich nicht lesen: %s",
		textSvcRunning: "läuft", textSvcStopped: "gestoppt", textSvcFailedSt: "fehlgeschlagen",
		textSvcBootNeed: "bei Bedarf", textSvcBootMask: "gesperrt",
		textSvcOwnTag:   "von Qatlas Host verwaltet",
		textSvcOwnNote:  "%s ist ein Dienst von Qatlas Host. Qatlas Host verwaltet ihn selbst (siehe qhost doctor und qhost update), deshalb bietet diese Seite dafür keine Aktion.",
		textSvcHeadDesc: "Beschreibung", textSvcHeadState: "Zustand", textSvcHeadSince: "Seit", textSvcHeadBoot: "Startet beim Hochfahren",
		textSvcHeadLog: "Letzte Logzeilen", textSvcStateLine: "%s (systemd: %s, %s)", textSvcUnknown: "unbekannt",
		textSvcLogRead:   "Das Log wird gelesen...",
		textSvcLogEmpty:  "Der Dienst hat noch nichts protokolliert.",
		textSvcLogDenied: "Das Log wurde nicht gelesen: Es braucht root oder die Gruppe adm oder systemd-journal. Neu laden fragt, ob es mit sudo gelesen wird.",
		textSvcLogFailed: "Das Log ließ sich nicht lesen: %s",
		textSvcGone:      "%s ist dem System nicht mehr bekannt.",
		textKeySvcView:   "öffnen", textKeyBootOn: "autostart an", textKeyBootOff: "autostart aus",
		textSvcNotNow:     "Das trifft auf %s in seinem jetzigen Zustand nicht zu.",
		textAskSvcStart:   "%s jetzt starten?",
		textAskSvcStop:    "%s jetzt stoppen?",
		textAskSvcRestart: "%s neu starten?",
		textAskSvcEnable:  "%s bei jedem Hochfahren starten?",
		textAskSvcDisable: "%s nicht mehr beim Hochfahren starten?",
		textAskSvcLog:     "Nur root darf das Log von %s lesen. Mit sudo lesen?",
		textWhatSvcLog:    "sudo fragt nach deinem Passwort. Es wird nichts geändert.",
	}
}
