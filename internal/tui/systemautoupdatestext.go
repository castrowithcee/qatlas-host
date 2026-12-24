package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the automatic updates on Host > Updates.
const (
	textKeyAutoUpdates kittui.TextID = "key.autoupdates"

	textAutoHead         kittui.TextID = "autoupdates.head"
	textAutoFailed       kittui.TextID = "autoupdates.failed"
	textAutoNone         kittui.TextID = "autoupdates.unsupported"
	textAutoShort        kittui.TextID = "autoupdates.short"
	textAutoShortNoPlace kittui.TextID = "autoupdates.short.noplace"
	textAutoStOwn        kittui.TextID = "autoupdates.state.own"
	textAutoStOwnOff     kittui.TextID = "autoupdates.state.ownoff"
	textAutoStMissing    kittui.TextID = "autoupdates.state.missing"
	textAutoStForeign    kittui.TextID = "autoupdates.state.foreign"
	textAutoStIdle       kittui.TextID = "autoupdates.state.idle"
	textAutoOwn          kittui.TextID = "autoupdates.own"
	textAutoOwnOff       kittui.TextID = "autoupdates.ownoff"
	textAutoMissing      kittui.TextID = "autoupdates.missing"
	textAutoForeign      kittui.TextID = "autoupdates.foreign"
	textAutoIdle         kittui.TextID = "autoupdates.idle"
	textAutoBefore       kittui.TextID = "autoupdates.before"
	textAutoTime         kittui.TextID = "autoupdates.time"
	textAutoTimeWill     kittui.TextID = "autoupdates.timewill"
	textAutoNoPlace      kittui.TextID = "autoupdates.noplace"
	textAutoSelAll       kittui.TextID = "autoupdates.sel.all"
	textAutoSelSec       kittui.TextID = "autoupdates.sel.security"
	textAutoRebootOn     kittui.TextID = "autoupdates.reboot.on"
	textAutoRebootOff    kittui.TextID = "autoupdates.reboot.off"
	textAutoOn           kittui.TextID = "autoupdates.on"
	textAutoOff          kittui.TextID = "autoupdates.off"
	textAutoUnknown      kittui.TextID = "autoupdates.unknown"

	textTitleAuto      kittui.TextID = "title.autoupdates"
	textLeadAuto       kittui.TextID = "lead.autoupdates"
	textFieldAutoSel   kittui.TextID = "field.autosel"
	textHintAutoSel    kittui.TextID = "hint.autosel"
	textFieldAutoBoot  kittui.TextID = "field.autoreboot"
	textHintAutoBoot   kittui.TextID = "hint.autoreboot"
	textAskAuto        kittui.TextID = "ask.autoupdates"
	textAskAutoBootOn  kittui.TextID = "ask.autoupdates.reboot.on"
	textAskAutoBootOff kittui.TextID = "ask.autoupdates.reboot.off"
	textAskAutoWhen    kittui.TextID = "ask.autoupdates.when"
	textAskAutoFiles   kittui.TextID = "ask.autoupdates.files"
	textAskAutoInstall kittui.TextID = "ask.autoupdates.install"
	textAskAutoKeep    kittui.TextID = "ask.autoupdates.keep"
	textAskAutoVariant kittui.TextID = "ask.autoupdates.variant"
	textRiskAutoReboot kittui.TextID = "risk.autoupdates.reboot"
)

func autoUpdatesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyAutoUpdates: "automatic updates",

		textAutoHead:         "Automatic updates",
		textAutoFailed:       "The setting of the automatic updates cannot be read: %s",
		textAutoNone:         "Qatlas Host cannot set up automatic updates on this system yet.",
		textAutoShort:        "Automatic updates: %s. Time of their place: %s at %s (%s).",
		textAutoShortNoPlace: "Automatic updates: %s. The time of their place is not known.",
		textAutoStOwn:        "set up by Qatlas Host",
		textAutoStOwnOff:     "set up by Qatlas Host, but not running",
		textAutoStMissing:    "not set up",
		textAutoStForeign:    "running without Qatlas Host",
		textAutoStIdle:       "not running",
		textAutoOwn:          "Set up by Qatlas Host. They install %s, and the host %s.",
		textAutoOwnOff:       "Set up by Qatlas Host, but not running: the system's switch for them is off or its timer is stopped. Setting them up again turns them on. They would install %s, and the host %s.",
		textAutoMissing:      "Not set up. The system's service for them, %s, is not installed. Setting them up installs it, after you confirm.",
		textAutoForeign:      "Already running here without Qatlas Host, through the system's service %s. Taking them over keeps that service and adds Qatlas Host's own settings on top. Files of the system are not changed.",
		textAutoIdle:         "Not running. The system's service %s is installed but switched off. Setting them up turns it on with Qatlas Host's own settings.",
		textAutoBefore:       "Set before Qatlas Host: the daily run is %s, the timer %s is %s.",
		textAutoTime:         "They start %s at %s (%s), in the place \"Updates of the host\" of the schedule, which comes after the backup and the deployment.",
		textAutoTimeWill:     "Once set up, they start %s at %s (%s), in the place \"Updates of the host\" of the schedule, which comes after the backup and the deployment.",
		textAutoNoPlace:      "The schedule cannot be read, so the time of the automatic updates is not known: %s",
		textAutoSelAll:       "all updates",
		textAutoSelSec:       "security updates only",
		textAutoRebootOn:     "restarts by itself when an update needs it",
		textAutoRebootOff:    "is not restarted",
		textAutoOn:           "switched on",
		textAutoOff:          "switched off",
		textAutoUnknown:      "unknown",

		textTitleAuto:      "Automatic updates",
		textLeadAuto:       "The host installs updates by itself at the time of the schedule. Qatlas Host sets this up, or takes over what is already there.",
		textFieldAutoSel:   "Install",
		textHintAutoSel:    "Security updates fix known holes and rarely change how software behaves. All updates also bring new versions.",
		textFieldAutoBoot:  "Restart the host by itself",
		textHintAutoBoot:   "Some updates only take effect after a restart. Yes restarts right after such an update, which stops every service and stack for a moment. No leaves the restart to you.",
		textAskAuto:        "Set up automatic updates: %s, %s?",
		textAskAutoBootOn:  "with a restart when an update needs one",
		textAskAutoBootOff: "no restart",
		textAskAutoWhen:    "They start %s at %s (%s), in the place \"Updates of the host\" of the schedule.",
		textAskAutoFiles:   "Qatlas Host writes three files of its own. Files of the system, such as the settings of the package, stay as they are:",
		textAskAutoInstall: "The package %s is not installed. It is installed now, from the package sources of this host.",
		textAskAutoKeep:    "%s is already in use here. It stays in use, and Qatlas Host adds its own settings on top.",
		textAskAutoVariant: "The timer %s runs the updates here as well. It is stopped and switched off, so that they are not installed twice. Undo switches it back on.",
		textRiskAutoReboot: "The restart stops all services and all stacks of this host. A late update run can hit the window of the deployment while it is still running.",
	}
}

func autoUpdatesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyAutoUpdates: "automatische Updates",

		textAutoHead:         "Automatische Updates",
		textAutoFailed:       "Die Einstellung der automatischen Updates lässt sich nicht lesen: %s",
		textAutoNone:         "Automatische Updates kann Qatlas Host auf diesem System noch nicht einrichten.",
		textAutoShort:        "Automatische Updates: %s. Zeit ihres Platzes: %s um %s (%s).",
		textAutoShortNoPlace: "Automatische Updates: %s. Die Zeit ihres Platzes ist nicht bekannt.",
		textAutoStOwn:        "von Qatlas Host eingerichtet",
		textAutoStOwnOff:     "von Qatlas Host eingerichtet, laufen aber nicht",
		textAutoStMissing:    "nicht eingerichtet",
		textAutoStForeign:    "laufen ohne Qatlas Host",
		textAutoStIdle:       "laufen nicht",
		textAutoOwn:          "Von Qatlas Host eingerichtet. Sie installieren %s, und der Host %s.",
		textAutoOwnOff:       "Von Qatlas Host eingerichtet, aber nicht aktiv: Der Schalter des Systems dafür ist aus oder sein Timer steht. Erneutes Einrichten schaltet sie ein. Sie würden %s installieren, und der Host %s.",
		textAutoMissing:      "Nicht eingerichtet. Der Dienst des Systems dafür, %s, ist nicht installiert. Das Einrichten installiert ihn nach deiner Bestätigung.",
		textAutoForeign:      "Laufen hier schon ohne Qatlas Host, über den Dienst des Systems %s. Beim Übernehmen bleibt dieser Dienst in Gebrauch, und Qatlas Host legt seine eigenen Einstellungen darüber. Dateien des Systems bleiben unverändert.",
		textAutoIdle:         "Laufen nicht. Der Dienst des Systems %s ist installiert, aber ausgeschaltet. Das Einrichten schaltet ihn mit den eigenen Einstellungen von Qatlas Host ein.",
		textAutoBefore:       "Vor Qatlas Host eingestellt: Der tägliche Lauf ist %s, der Timer %s ist %s.",
		textAutoTime:         "Sie starten %s um %s (%s), im Platz „Updates des Hosts“ des Zeitplans, der nach dem Backup und dem Deployment kommt.",
		textAutoTimeWill:     "Nach dem Einrichten starten sie %s um %s (%s), im Platz „Updates des Hosts“ des Zeitplans, der nach dem Backup und dem Deployment kommt.",
		textAutoNoPlace:      "Der Zeitplan lässt sich nicht lesen, deshalb ist die Zeit der automatischen Updates nicht bekannt: %s",
		textAutoSelAll:       "alle Updates",
		textAutoSelSec:       "nur Sicherheitsupdates",
		textAutoRebootOn:     "startet von selbst neu, wenn ein Update es braucht",
		textAutoRebootOff:    "wird nicht neu gestartet",
		textAutoOn:           "eingeschaltet",
		textAutoOff:          "ausgeschaltet",
		textAutoUnknown:      "unbekannt",

		textTitleAuto:      "Automatische Updates",
		textLeadAuto:       "Der Host installiert Updates von selbst zur Zeit des Zeitplans. Qatlas Host richtet das ein oder übernimmt, was schon da ist.",
		textFieldAutoSel:   "Installieren",
		textHintAutoSel:    "Sicherheitsupdates schließen bekannte Lücken und ändern selten, wie sich Software verhält. Alle Updates bringen auch neue Versionen.",
		textFieldAutoBoot:  "Host von selbst neu starten",
		textHintAutoBoot:   "Manche Updates wirken erst nach einem Neustart. Ja startet gleich nach so einem Update neu und hält dabei jeden Dienst und jeden Stack kurz an. Nein überlässt den Neustart dir.",
		textAskAuto:        "Automatische Updates einrichten: %s, %s?",
		textAskAutoBootOn:  "mit Neustart, wenn ein Update ihn braucht",
		textAskAutoBootOff: "ohne Neustart",
		textAskAutoWhen:    "Sie starten %s um %s (%s), im Platz „Updates des Hosts“ des Zeitplans.",
		textAskAutoFiles:   "Qatlas Host schreibt drei eigene Dateien. Dateien des Systems, etwa die Einstellungen des Pakets, bleiben unverändert:",
		textAskAutoInstall: "Das Paket %s ist nicht installiert. Es wird jetzt aus den Paketquellen dieses Hosts installiert.",
		textAskAutoKeep:    "%s ist hier schon in Gebrauch. Es bleibt in Gebrauch, und Qatlas Host legt seine eigenen Einstellungen darüber.",
		textAskAutoVariant: "Der Timer %s führt die Updates hier ebenfalls aus. Er wird angehalten und ausgeschaltet, damit sie nicht doppelt installiert werden. Rückgängig schaltet ihn wieder ein.",
		textRiskAutoReboot: "Der Neustart hält alle Dienste und alle Stacks dieses Hosts an. Ein verspäteter Lauf der Updates kann in das Fenster des Deployments fallen, solange es noch läuft.",
	}
}
