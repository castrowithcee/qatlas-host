package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the optional steps of the first setup.
const (
	textFsRowFirewall    kittui.TextID = "fs.row.firewall"
	textFsRowContainers  kittui.TextID = "fs.row.containers"
	textFsRowRestore     kittui.TextID = "fs.row.restore"
	textFsRestore        kittui.TextID = "fs.restore"
	textFsRestoreThen    kittui.TextID = "fs.restore.then"
	textKeyFsRestore     kittui.TextID = "key.fsrestore"
	textFsRowUpdates     kittui.TextID = "fs.row.updates"
	textFsRowBans        kittui.TextID = "fs.row.bans"
	textFsRowAreas       kittui.TextID = "fs.row.areas"
	textFsSkipped        kittui.TextID = "fs.skipped"
	textFsNotHere        kittui.TextID = "fs.nothere"
	textFsFwOn           kittui.TextID = "fs.fw.on"
	textFsFwOnFwd        kittui.TextID = "fs.fw.on.firewalld"
	textFsFwOther        kittui.TextID = "fs.fw.other"
	textFsAreasChosen    kittui.TextID = "fs.areas.chosen"
	textFsFirewall       kittui.TextID = "fs.firewall"
	textFsFirewallThen   kittui.TextID = "fs.firewall.then"
	textFsFwConfirm      kittui.TextID = "fs.fw.confirm"
	textFsFwConfirmThen  kittui.TextID = "fs.fw.confirm.then"
	textFsFwDone         kittui.TextID = "fs.fw.done"
	textFsContainers     kittui.TextID = "fs.containers"
	textFsContainersThen kittui.TextID = "fs.containers.then"
	textFsUpdates        kittui.TextID = "fs.updates"
	textFsUpdatesThen    kittui.TextID = "fs.updates.then"
	textFsUpdatesNoPlace kittui.TextID = "fs.updates.noplace"
	textFsUpdatesLater   kittui.TextID = "fs.updates.later"
	textFsBans           kittui.TextID = "fs.bans"
	textFsBansThen       kittui.TextID = "fs.bans.then"
	textFsAreas          kittui.TextID = "fs.areas"
	textFsAreasThen      kittui.TextID = "fs.areas.then"
	textFsStillOpen      kittui.TextID = "fs.stillopen"
	textFsMore           kittui.TextID = "fs.more"
	textFsWayPort        kittui.TextID = "fs.way.port"
	textFsWayFirewall    kittui.TextID = "fs.way.firewall"
	textFsWayContainers  kittui.TextID = "fs.way.containers"
	textFsWayUpdates     kittui.TextID = "fs.way.updates"
	textFsWayBans        kittui.TextID = "fs.way.bans"
	textFsWayAreas       kittui.TextID = "fs.way.areas"
	textKeySkip          kittui.TextID = "key.fsskip"
	textKeyFsFirewall    kittui.TextID = "key.fsfirewall"
	textKeyFsFwConfirm   kittui.TextID = "key.fsfwconfirm"
	textKeyFsContainers  kittui.TextID = "key.fscontainers"
	textKeyFsUpdates     kittui.TextID = "key.fsupdates"
	textKeyFsBans        kittui.TextID = "key.fsbans"
	textKeyFsAreas       kittui.TextID = "key.fsareas"
	textAskFsFirewall    kittui.TextID = "ask.fs.firewall"
	textAskFsFwWhat      kittui.TextID = "ask.fs.fw.what"
	// textFwCanEnable is the hint of the Firewall page where no firewall leads.
	textFwCanEnable    kittui.TextID = "fw.can.enable"
	textAskFsFwDocker  kittui.TextID = "ask.fs.fw.docker"
	textAskFsFwBack    kittui.TextID = "ask.fs.fw.back"
	textAskFsFwConfirm kittui.TextID = "ask.fs.fw.confirm"
	textAskFsBans      kittui.TextID = "ask.fs.bans"
	textAskFsAreas     kittui.TextID = "ask.fs.areas"
	textWhatFsAreas    kittui.TextID = "what.fs.areas"
	textFsAreaShow     kittui.TextID = "fs.area.show"
	textFsAreaHide     kittui.TextID = "fs.area.hide"
	textTitleFsAreas   kittui.TextID = "title.fsareas"
	textLeadFsAreas    kittui.TextID = "lead.fsareas"
	textFieldFsAreas   kittui.TextID = "field.fsareas"
	textHintFsAreas    kittui.TextID = "hint.fsareas"
)

func firstSetupOptEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFsRowFirewall:   "Firewall",
		textFsRowContainers: "Firewall for containers",
		textFsRowRestore:    "Restore from a backup",
		textFsRestore:       "Does this server replace another one? Then restore its backup first, else skip this.",
		textFsRestoreThen:   "The backup brings back accounts, data, stacks and settings.",
		textKeyFsRestore:    "restore from a backup",
		textFsRowUpdates:    "Automatic security updates",
		textFsRowBans:       "Blocking of failed logins",
		textFsRowAreas:      "Parts of Qatlas Host",
		textFsSkipped:       "skipped",
		textFsNotHere:       "not offered on this system",
		textFsFwOn:          "on (ufw)",
		textFsFwOnFwd:       "on (firewalld)",
		textFsFwOther:       "%s leads, see Security > Firewall",
		textFsAreasChosen:   "chosen",
		textFsFirewall: "Turn on the firewall %[1]s. It blocks every incoming connection except the ports you open. " +
			"Qatlas Host opens SSH on port %[2]s first, so your login keeps working.",
		textFsFirewallThen: "Then confirm it from a new SSH login: without that, Qatlas Host turns the firewall off again after %s.",
		textFsFwConfirm: "The firewall is on and SSH stays open on port %s. Confirm it from a new SSH login: open a new connection, " +
			"run sudo qhost setup there and confirm.",
		textFsFwConfirmThen: "Without the confirmation the firewall is turned off again at its deadline.",
		textFsFwDone: "Now open a new SSH connection and run sudo qhost setup there within %s: it confirms the change. " +
			"Do not close this session before.",
		textFsContainers:     "Docker opens the ports of containers past the firewall. Let ufw decide for them too.",
		textFsContainersThen: "Every port that containers publish now is opened in ufw first, so nothing that runs stops working.",
	}
}

func firstSetupMoreEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFsUpdates: "Install security updates automatically, without restarting the host.",
		textFsUpdatesThen: "Qatlas Host sets a timer at the time of the schedule and installs the system package for it if it is missing. " +
			"Host > Updates changes this later.",
		textFsUpdatesNoPlace: "The schedule cannot be read (%s), so the automatic updates cannot be set up here.",
		textFsUpdatesLater:   "Set them up later under Host > Updates.",
		textFsBans:           "Install fail2ban. It blocks addresses that fail to log in again and again.",
		textFsBansThen: "An address is blocked after %s failed SSH logins within %s, for %s. Qatlas Host installs the packages and writes one " +
			"file of its own. The settings are under Software.",
		textFsAreas:     "Choose the parts of Qatlas Host this host uses: Deployment for stacks, Control for other hosts you manage from here.",
		textFsAreasThen: "Hiding a part removes and stops nothing. Showing Deployment on a host without the deploy service goes on with its setup.",
		textFsStillOpen: "Still open:",
		textFsMore: "Not part of this setup: regular backups (Backups, or qhost backup target add and qhost backup enable) " +
			"and a VPN (Network > VPN). Both are worth setting up soon.",
		textFsWayPort:       "SSH port: Security > SSH",
		textFsWayFirewall:   "Firewall: Security > Firewall",
		textFsWayContainers: "Firewall for containers: Security > Firewall",
		textFsWayUpdates:    "Automatic security updates: Host > Updates",
		textFsWayBans:       "Blocking of failed logins: Software, recipe fail2ban",
		textFsWayAreas:      "Parts of Qatlas Host: Settings > Areas, or sudo qhost area on|off <area>",
		textKeySkip:         "skip",
		textKeyFsFirewall:   "turn on firewall",
		textKeyFsFwConfirm:  "confirm firewall",
		textKeyFsContainers: "firewall for containers",
		textKeyFsUpdates:    "set up updates",
		textKeyFsBans:       "install fail2ban",
		textKeyFsAreas:      "choose parts",
		textAskFsFirewall:   "Turn on the firewall %s?",
		textAskFsFwWhat: "%[1]s is installed if it is missing, SSH on port %[2]s is opened first, all other incoming connections are blocked " +
			"and %[1]s starts at boot. Ports of your services stay closed until you open them under Security > Firewall.",
		textFwCanEnable:    "No firewall leads this host. Press n to turn %s on. SSH stays open, and without a confirmation from a new login it is turned off again.",
		textAskFsFwDocker:  "If Docker runs, it is restarted so that it joins firewalld: its containers stop for a moment, and one without a restart policy stays stopped.",
		textAskFsFwBack:    "Unless a new login confirms the change within %s, it is taken back, so a mistake cannot lock you out.",
		textAskFsFwConfirm: "Confirm the firewall?",
		textAskFsBans:      "fail2ban blocks an address for %[1]s after %[2]s failed SSH logins within %[3]s.",
		textAskFsAreas:     "Change the parts of Qatlas Host?",
		textWhatFsAreas:    "Only what is shown changes. No service is stopped and nothing is removed.",
		textFsAreaShow:     "Show %s",
		textFsAreaHide:     "Hide %s",
		textTitleFsAreas:   "Parts of Qatlas Host",
		textLeadFsAreas:    "Tick what this host uses. Hiding a part removes and stops nothing.",
		textFieldFsAreas:   "Parts",
		textHintFsAreas:    "Space ticks a part. Deployment is for stacks that Qatlas Host rolls out, Control for other hosts you manage from here.",
	}
}

func firstSetupOptGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFsRowFirewall:   "Firewall",
		textFsRowContainers: "Firewall für Container",
		textFsRowRestore:    "Aus einem Backup wiederherstellen",
		textFsRestore:       "Ersetzt dieser Server einen anderen? Dann hole zuerst sein Backup zurück, sonst überspringen.",
		textFsRestoreThen:   "Das Backup bringt Konten, Daten, Stacks und Einstellungen zurück.",
		textKeyFsRestore:    "aus Backup wiederherstellen",
		textFsRowUpdates:    "Automatische Sicherheitsupdates",
		textFsRowBans:       "Sperre bei Fehlanmeldungen",
		textFsRowAreas:      "Bereiche von Qatlas Host",
		textFsSkipped:       "übersprungen",
		textFsNotHere:       "auf diesem System nicht angeboten",
		textFsFwOn:          "an (ufw)",
		textFsFwOnFwd:       "an (firewalld)",
		textFsFwOther:       "%s führt, siehe Sicherheit > Firewall",
		textFsAreasChosen:   "gewählt",
		textFsFirewall: "Schalte die Firewall %[1]s ein. Sie blockiert jede eingehende Verbindung außer den Ports, die du öffnest. " +
			"Qatlas Host öffnet zuerst SSH auf Port %[2]s, damit deine Anmeldung weiter klappt.",
		textFsFirewallThen: "Bestätige sie danach aus einer neuen SSH-Anmeldung. Ohne das schaltet Qatlas Host die Firewall nach %s wieder aus.",
		textFsFwConfirm: "Die Firewall ist an, SSH bleibt auf Port %s offen. Bestätige sie aus einer neuen SSH-Anmeldung: Öffne eine neue " +
			"Verbindung, führe dort sudo qhost setup aus und bestätige.",
		textFsFwConfirmThen: "Ohne die Bestätigung wird die Firewall zu ihrer Frist wieder ausgeschaltet.",
		textFsFwDone: "Öffne jetzt eine neue SSH-Verbindung und führe dort innerhalb von %s sudo qhost setup aus: Es bestätigt die Änderung. " +
			"Schließe diese Sitzung nicht vorher.",
		textFsContainers:     "Docker öffnet die Ports von Containern an der Firewall vorbei. Lass ufw auch für sie entscheiden.",
		textFsContainersThen: "Jeder Port, den Container jetzt veröffentlichen, wird zuerst in ufw geöffnet, damit nichts Laufendes ausfällt.",
	}
}

func firstSetupMoreGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFsUpdates: "Sicherheitsupdates automatisch einspielen, ohne den Host neu zu starten.",
		textFsUpdatesThen: "Qatlas Host setzt einen Timer zur Zeit des Zeitplans und installiert dafür das Systempaket, falls es fehlt. " +
			"Unter Host > Updates änderst du das später.",
		textFsUpdatesNoPlace: "Der Zeitplan lässt sich nicht lesen (%s), deshalb lassen sich die automatischen Updates hier nicht einrichten.",
		textFsUpdatesLater:   "Richte sie später unter Host > Updates ein.",
		textFsBans:           "fail2ban installieren. Es sperrt Adressen, die immer wieder falsche Anmeldungen versuchen.",
		textFsBansThen: "Eine Adresse wird nach %s fehlgeschlagenen SSH-Anmeldungen innerhalb von %s gesperrt, für %s. Qatlas Host installiert die Pakete " +
			"und schreibt eine eigene Datei. Die Einstellungen stehen unter Software.",
		textFsAreas:     "Wähle die Teile von Qatlas Host, die dieser Host nutzt: Deployment für Stacks, Leitstelle für andere Hosts, die du von hier verwaltest.",
		textFsAreasThen: "Ausblenden entfernt und stoppt nichts. Deployment auf einem Host ohne Deploy-Dienst einzublenden führt mit dessen Einrichtung weiter.",
		textFsStillOpen: "Noch offen:",
		textFsMore: "Nicht Teil dieser Einrichtung sind regelmäßige Backups (Backups, oder qhost backup target add und qhost backup enable) " +
			"und ein VPN (Netzwerk > VPN). Beides lohnt sich bald.",
		textFsWayPort:       "SSH-Port: Sicherheit > SSH",
		textFsWayFirewall:   "Firewall: Sicherheit > Firewall",
		textFsWayContainers: "Firewall für Container: Sicherheit > Firewall",
		textFsWayUpdates:    "Automatische Sicherheitsupdates: Host > Updates",
		textFsWayBans:       "Sperre bei Fehlanmeldungen: Software, Rezept fail2ban",
		textFsWayAreas:      "Bereiche von Qatlas Host: Einstellungen > Bereiche, oder sudo qhost area on|off <Bereich>",
		textKeySkip:         "überspringen",
		textKeyFsFirewall:   "Firewall einschalten",
		textKeyFsFwConfirm:  "Firewall bestätigen",
		textKeyFsContainers: "Firewall für Container",
		textKeyFsUpdates:    "Updates einrichten",
		textKeyFsBans:       "fail2ban installieren",
		textKeyFsAreas:      "Bereiche wählen",
		textAskFsFirewall:   "Die Firewall %s einschalten?",
		textAskFsFwWhat: "%[1]s wird installiert, falls es fehlt, SSH auf Port %[2]s wird zuerst geöffnet, alle anderen eingehenden Verbindungen werden " +
			"blockiert und %[1]s startet beim Hochfahren. Ports deiner Dienste bleiben zu, bis du sie unter Sicherheit > Firewall öffnest.",
		textFwCanEnable:    "Keine Firewall führt diesen Host. Drücke n, um %s einzuschalten. SSH bleibt offen, und ohne Bestätigung aus einer neuen Anmeldung wird sie wieder ausgeschaltet.",
		textAskFsFwDocker:  "Läuft Docker, wird es neu gestartet, damit es sich bei firewalld anmeldet: Seine Container stoppen kurz, und einer ohne Neustart-Regel bleibt gestoppt.",
		textAskFsFwBack:    "Bestätigt keine neue Anmeldung die Änderung innerhalb von %s, wird sie zurückgenommen, damit ein Fehler dich nicht aussperrt.",
		textAskFsFwConfirm: "Die Firewall bestätigen?",
		textAskFsBans:      "fail2ban sperrt eine Adresse für %[1]s nach %[2]s fehlgeschlagenen SSH-Anmeldungen innerhalb von %[3]s.",
		textAskFsAreas:     "Die Bereiche von Qatlas Host ändern?",
		textWhatFsAreas:    "Es ändert sich nur, was angezeigt wird. Kein Dienst wird gestoppt und nichts entfernt.",
		textFsAreaShow:     "%s einblenden",
		textFsAreaHide:     "%s ausblenden",
		textTitleFsAreas:   "Bereiche von Qatlas Host",
		textLeadFsAreas:    "Hake an, was dieser Host nutzt. Ausblenden entfernt und stoppt nichts.",
		textFieldFsAreas:   "Bereiche",
		textHintFsAreas:    "Leertaste hakt einen Bereich an. Deployment ist für Stacks, die Qatlas Host ausrollt, Leitstelle für andere Hosts, die du von hier verwaltest.",
	}
}
