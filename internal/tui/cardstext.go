package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The titles and texts of the cards: the title says what is, the text what to do about it.
const (
	textCardOlder       kittui.TextID = "card.older"
	textCardStale       kittui.TextID = "card.stale"
	textCardStaleDo     kittui.TextID = "card.stale.do"
	textCardServiceDown kittui.TextID = "card.servicedown"

	textCardUpdFailed    kittui.TextID = "card.updates.failed"
	textCardUpdNoList    kittui.TextID = "card.updates.nolist"
	textCardUpdNoListDo  kittui.TextID = "card.updates.nolist.do"
	textCardUpdOld       kittui.TextID = "card.updates.old"
	textCardUpdOldDo     kittui.TextID = "card.updates.old.do"
	textCardReboot       kittui.TextID = "card.reboot"
	textCardRebootUntil  kittui.TextID = "card.reboot.until"
	textCardRebootList   kittui.TextID = "card.reboot.list"
	textCardAutoFailed   kittui.TextID = "card.auto.failed"
	textCardAutoOffDo    kittui.TextID = "card.auto.off.do"
	textCardAutoNoPlace  kittui.TextID = "card.auto.noplace"
	textCardAutoNoPlDo   kittui.TextID = "card.auto.noplace.do"
	textCardUsersFailed  kittui.TextID = "card.users.failed"
	textCardFolderFailed kittui.TextID = "card.folder.failed"
	textCardJournal      kittui.TextID = "card.journal"
	textCardJournalDo    kittui.TextID = "card.journal.do"
	textCardLogFailed    kittui.TextID = "card.log.failed"
	textCardDeployLog    kittui.TextID = "card.deploylog.failed"
	textCardChainFailed  kittui.TextID = "card.chain.failed"
	textCardChainBroken  kittui.TextID = "card.chain.broken"
	textCardChainDo      kittui.TextID = "card.chain.broken.do"
	textCardPropFailed   kittui.TextID = "card.proposals.failed"
	textCardSvcFailed    kittui.TextID = "card.services.failed"
	textCardSvcGoneDo    kittui.TextID = "card.service.gone.do"
	textCardSvcLog       kittui.TextID = "card.service.log"
	textCardSvcLogDo     kittui.TextID = "card.service.log.do"
	textCardSvcLogFailed kittui.TextID = "card.service.log.failed"
	textCardStnFailed    kittui.TextID = "card.stations.failed"
	textCardPermFailed   kittui.TextID = "card.permissions.failed"
	textCardStnMissing   kittui.TextID = "card.station.missing"

	textCardSSHRead       kittui.TextID = "card.ssh.read"
	textCardSSHReadDo     kittui.TextID = "card.ssh.read.do"
	textCardPortWait      kittui.TextID = "card.port.wait"
	textCardPortWaitDo    kittui.TextID = "card.port.wait.do"
	textCardPortProvider  kittui.TextID = "card.port.provider"
	textCardPortForeign   kittui.TextID = "card.port.foreign"
	textCardPortLate      kittui.TextID = "card.port.late"
	textCardPortLateDo    kittui.TextID = "card.port.late.do"
	textCardPortBad       kittui.TextID = "card.port.unfinished"
	textCardPortFinish    kittui.TextID = "card.port.finish"
	textCardPortFinishDo  kittui.TextID = "card.port.finish.do"
	textCardVPNWait       kittui.TextID = "card.sshvpn.wait"
	textCardVPNWaitDo     kittui.TextID = "card.sshvpn.wait.do"
	textCardVPNLate       kittui.TextID = "card.sshvpn.late"
	textCardVPNLateDo     kittui.TextID = "card.sshvpn.late.do"
	textCardVPNBad        kittui.TextID = "card.sshvpn.unfinished"
	textCardFwRules       kittui.TextID = "card.fw.rules"
	textCardFwRulesDo     kittui.TextID = "card.fw.rules.do"
	textCardFwFailed      kittui.TextID = "card.fw.failed"
	textCardFwFailedDo    kittui.TextID = "card.fw.failed.do"
	textCardFwMissing     kittui.TextID = "card.fw.missing"
	textCardFwInactive    kittui.TextID = "card.fw.inactive"
	textCardFwInactiveDo  kittui.TextID = "card.fw.inactive.do"
	textCardTake          kittui.TextID = "card.fw.take"
	textCardTakeAbort     kittui.TextID = "card.fw.take.abort"
	textCardAsGaps        kittui.TextID = "card.assess.gaps"
	textCardAsRoot        kittui.TextID = "card.assess.root"
	textCardAnoFailed     kittui.TextID = "card.anomalies.failed"
	textCardBanFailed     kittui.TextID = "card.bans.failed"
	textCardBanMissing    kittui.TextID = "card.bans.missing"
	textCardFsFailed      kittui.TextID = "card.setup.failed"
	textCardFsUnfinished  kittui.TextID = "card.setup.unfinished"
	textCardFsProviderOut kittui.TextID = "card.setup.provider"
)

var cardTexts = map[kittui.TextID]tuiparts.Pair{
	textCardOlder:   {"The page shows what was read before.", "Die Seite zeigt, was vorher gelesen wurde."},
	textCardStale:   {"The host was changed since this page was read.", "Der Host wurde geändert, seit diese Seite gelesen wurde."},
	textCardStaleDo: {"Read it again to see how it is now.", "Lies sie neu, um den jetzigen Stand zu sehen."},
	textCardServiceDown: {"The host service is not running, and this interface cannot start it. Host > Services shows its state and its last log lines.",
		"Der Host-Dienst läuft nicht, und diese Oberfläche kann ihn nicht starten. Host > Dienste zeigt seinen Zustand und seine letzten Logzeilen."},

	textCardUpdFailed: {"The updates cannot be read.", "Die Updates lassen sich nicht lesen."},
	textCardUpdNoList: {"The package list of the source %s is not loaded yet.", "Die Paketliste der Quelle %s ist noch nicht geladen."},
	textCardUpdNoListDo: {"Without it nobody can tell which updates exist. Refreshing asks the package sources over the network and installs nothing.",
		"Ohne sie ist nicht bekannt, welche Updates es gibt. Das Auffrischen fragt die Paketquellen über das Netzwerk und installiert nichts."},
	textCardUpdOld: {"The package list was last refreshed %s.", "Die Paketliste wurde zuletzt %s aufgefrischt."},
	textCardUpdOldDo: {"Newer updates are missing here. Refreshing asks the package sources over the network and installs nothing.",
		"Neuere Updates fehlen hier. Das Auffrischen fragt die Paketquellen über das Netzwerk und installiert nichts."},
	textCardReboot:      {"The host needs a restart.", "Der Host braucht einen Neustart."},
	textCardRebootUntil: {"Until then the old versions keep running.", "Bis dahin laufen die alten Versionen weiter."},
	textCardRebootList:  {"Press {rebootlist} to see which packages these are.", "Drücke {rebootlist}, um zu sehen, welche Pakete das sind."},
	textCardAutoFailed:  {"The setting of the automatic updates cannot be read.", "Die Einstellung der automatischen Updates lässt sich nicht lesen."},
	textCardAutoOffDo: {"The system's switch for them is off or their timer is stopped. Setting them up again turns them on.",
		"Ihr Schalter im System ist aus oder ihr Timer ist gestoppt. Sie neu einzurichten schaltet sie ein."},
	textCardAutoNoPlace: {"The schedule cannot be read.", "Der Zeitplan lässt sich nicht lesen."},
	textCardAutoNoPlDo: {"The time of the automatic updates is not known, and they cannot be set up here until it can be read.",
		"Die Zeit der automatischen Updates ist nicht bekannt, und sie lassen sich hier erst einrichten, wenn er lesbar ist."},

	textCardUsersFailed:  {"The users and groups cannot be read.", "Benutzer und Gruppen lassen sich nicht lesen."},
	textCardFolderFailed: {"The rights of %s cannot be shown.", "Die Rechte von %s lassen sich nicht zeigen."},
	textCardJournal:      {"The changes of the host are not read yet.", "Die Änderungen am Host sind noch nicht gelesen."},
	textCardJournalDo: {"They are in a journal that only root can read. Reading it runs through sudo and changes nothing.",
		"Sie stehen in einem Journal, das nur root lesen kann. Das Lesen läuft über sudo und ändert nichts."},
	textCardLogFailed:   {"The action log cannot be read.", "Das Aktionsprotokoll lässt sich nicht lesen."},
	textCardDeployLog:   {"The action log of this deploy service cannot be read.", "Das Aktionsprotokoll dieses Deploy-Dienstes lässt sich nicht lesen."},
	textCardChainFailed: {"The chain of hashes of the action log cannot be checked.", "Die Kette der Hashes des Aktionsprotokolls lässt sich nicht prüfen."},
	textCardChainBroken: {"The chain of hashes of the action log is broken.", "Die Kette der Hashes des Aktionsprotokolls ist gebrochen."},
	textCardChainDo: {"From there on the log no longer proves what happened, and Qatlas Host cannot repair it. Find out who had root access then.",
		"Ab dort belegt das Protokoll nicht mehr, was geschehen ist, und Qatlas Host kann es nicht reparieren. Kläre, wer damals root-Zugang hatte."},
	textCardPropFailed: {"The proposals cannot be read.", "Die Vorschläge lassen sich nicht lesen."},
	textCardSvcFailed:  {"The services cannot be read.", "Die Dienste lassen sich nicht lesen."},
	textCardSvcGoneDo:  {"It was removed or renamed. Press {back} to return to the list.", "Er wurde entfernt oder umbenannt. Drücke {back}, um zur Liste zurückzukehren."},
	textCardSvcLog:     {"The log of the service was not read.", "Das Log des Dienstes wurde nicht gelesen."},
	textCardSvcLogDo: {"It needs root or the group adm or systemd-journal. Reloading asks whether to read it with sudo.",
		"Es braucht root oder die Gruppe adm oder systemd-journal. Neu laden fragt, ob es mit sudo gelesen wird."},
	textCardSvcLogFailed: {"The log of the service cannot be read.", "Das Log des Dienstes lässt sich nicht lesen."},
	textCardStnFailed:    {"The control stations cannot be read.", "Die Leitstellen lassen sich nicht lesen."},
	textCardPermFailed:   {"The permissions cannot be read.", "Die Berechtigungen lassen sich nicht lesen."},
	textCardStnMissing:   {"Some grants or runs of this control station are missing here.", "Einige Freigaben oder Ausführungen dieser Leitstelle fehlen hier."},

	textCardSSHRead: {"The settings of SSH are not read yet.", "Die Einstellungen von SSH sind noch nicht gelesen."},
	textCardSSHReadDo: {"Only root can read them. Reading them asks for your sudo password and changes nothing.",
		"Nur root kann sie lesen. Das Lesen fragt nach deinem sudo-Passwort und ändert nichts."},
	textCardPortWait: {"The move of SSH to port %d waits for your confirmation.", "Der Wechsel von SSH auf Port %d wartet auf deine Bestätigung."},
	textCardPortWaitDo: {"Open a new SSH login through port %d, start Qatlas Host there and confirm on this page. Only a login through the new port can confirm. " +
		"Without it the host takes the change back by itself, and SSH keeps the old port.",
		"Öffne eine neue SSH-Anmeldung über Port %d, starte dort Qatlas Host und bestätige auf dieser Seite. Nur eine Anmeldung über den neuen Port kann bestätigen. " +
			"Ohne sie nimmt der Host die Änderung von selbst zurück, und SSH behält den alten Port."},
	textCardPortProvider: {"If that login does not come through, a firewall of your provider may block the port. Open it there too.",
		"Kommt diese Anmeldung nicht durch, sperrt womöglich eine Firewall deines Anbieters den Port. Gib ihn auch dort frei."},
	textCardPortForeign: {"Qatlas Host does not lead the firewall of this host, so open the port there yourself as well.",
		"Qatlas Host führt die Firewall dieses Hosts nicht, gib den Port darum auch dort selbst frei."},
	textCardPortLate: {"The move of SSH to port %d is being taken back.", "Der Wechsel von SSH auf Port %d wird gerade zurückgenommen."},
	textCardPortLateDo: {"The deadline passed without a confirmation, so SSH keeps the old port. Start the move again when you are ready.",
		"Die Frist ist ohne Bestätigung abgelaufen, darum behält SSH den alten Port. Beginne den Wechsel neu, wenn du bereit bist."},
	textCardPortBad:    {"The move of SSH to another port did not finish.", "Der Wechsel von SSH auf einen anderen Port wurde nicht abgeschlossen."},
	textCardPortFinish: {"SSH still listens on the old port as well.", "SSH lauscht noch auch auf dem alten Port."},
	textCardPortFinishDo: {"The new port %d works and the change is confirmed. Finish the move, then SSH listens on that port only, and where Qatlas Host leads the firewall it closes the old port there.",
		"Der neue Port %d funktioniert, und die Änderung ist bestätigt. Schließe den Wechsel ab, dann lauscht SSH nur noch auf diesem Port, und wo Qatlas Host die Firewall führt, schließt es den alten Port dort."},
	textCardVPNWait: {"SSH is closed to the outside and waits for your confirmation.", "SSH ist nach außen geschlossen und wartet auf deine Bestätigung."},
	textCardVPNWaitDo: {"Open a new SSH login through the VPN, start Qatlas Host there and confirm in its Overview. A login from outside the VPN cannot confirm. " +
		"Without a confirmation the host takes the change back by itself, and SSH is open to everyone again.",
		"Öffne eine neue SSH-Anmeldung über das VPN, starte dort Qatlas Host und bestätige in der Übersicht. Eine Anmeldung von außerhalb des VPN kann nicht bestätigen. " +
			"Ohne Bestätigung nimmt der Host die Änderung von selbst zurück, und SSH ist wieder für alle offen."},
	textCardVPNLate: {"SSH is being opened to everyone again.", "SSH wird gerade wieder für alle geöffnet."},
	textCardVPNLateDo: {"The deadline passed without a confirmation. Close SSH again when you can log in through the VPN.",
		"Die Frist ist ohne Bestätigung abgelaufen. Schließe SSH erneut, wenn du dich über das VPN anmelden kannst."},
	textCardVPNBad: {"The change of who can reach SSH did not finish.", "Die Änderung, wer SSH erreicht, wurde nicht abgeschlossen."},

	textCardFwRules: {"The rules of the firewall are not read yet.", "Die Regeln der Firewall sind noch nicht gelesen."},
	textCardFwRulesDo: {"Only root can read them, so it is unknown which ports the firewall lets through. Reading them runs through sudo and changes nothing.",
		"Nur root kann sie lesen, darum ist unbekannt, welche Ports die Firewall durchlässt. Das Lesen läuft über sudo und ändert nichts."},
	textCardFwFailed:   {"The rules of the firewall cannot be read.", "Die Regeln der Firewall lassen sich nicht lesen."},
	textCardFwFailedDo: {"It is unknown which ports the firewall lets through. Read them again.", "Es ist unbekannt, welche Ports die Firewall durchlässt. Lies sie neu."},
	textCardFwMissing:  {"Ports of containers are missing here.", "Ports von Containern fehlen hier."},
	textCardFwInactive: {"The firewall for containers is not active.", "Die Firewall für Container ist nicht aktiv."},
	textCardFwInactiveDo: {"It is set up, but its table was not loaded at the start, so Docker publishes ports past firewalld. " +
		"Host > Services shows the reason in the log of the unit %s, but Qatlas Host cannot start it yet.",
		"Sie ist eingerichtet, aber ihre Tabelle wurde beim Start nicht geladen, darum veröffentlicht Docker Ports an firewalld vorbei. " +
			"Host > Dienste zeigt den Grund im Log der Unit %s, aber Qatlas Host kann sie noch nicht starten."},
	textCardTake:       {"Qatlas Host can take over the firewall of %s.", "Qatlas Host kann die Firewall von %s übernehmen."},
	textCardTakeAbort:  {"Qatlas Host does not take over the firewall of %s.", "Qatlas Host übernimmt die Firewall von %s nicht."},
	textCardAsGaps:     {"Not every check has a full result.", "Nicht jede Prüfung hat ein vollständiges Ergebnis."},
	textCardAsRoot:     {"Reading again runs them with sudo and changes nothing.", "Neu laden führt sie mit sudo aus und ändert nichts."},
	textCardAnoFailed:  {"The unusual activity cannot be read.", "Die Auffälligkeiten lassen sich nicht lesen."},
	textCardBanFailed:  {"The blocked addresses cannot be read.", "Die gesperrten Adressen lassen sich nicht lesen."},
	textCardBanMissing: {"The list of blocked addresses is not complete.", "Die Liste der gesperrten Adressen ist nicht vollständig."},

	textCardFsFailed:      {"The host cannot be read.", "Der Host lässt sich nicht lesen."},
	textCardFsUnfinished:  {"A change of the first setup did not finish.", "Eine Änderung der Ersteinrichtung wurde nicht abgeschlossen."},
	textCardFsProviderOut: {"A firewall of your provider can block the new port.", "Eine Firewall deines Anbieters kann den neuen Port sperren."},
}
