package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The texts of the SSH port on the page SSH.
const (
	textKeySSHPort        kittui.TextID = "key.sshport"
	textKeySSHConfirm     kittui.TextID = "key.sshportconfirm"
	textKeySSHFinish      kittui.TextID = "key.sshportfinish"
	textSecPortTitle      kittui.TextID = "sec.port.title"
	textSecPortStd        kittui.TextID = "sec.port.std"
	textSecPortMoved      kittui.TextID = "sec.port.moved"
	textSecPortTrial      kittui.TextID = "sec.port.trial"
	textSecPortListens    kittui.TextID = "sec.port.listens"
	textSecPortSuggest    kittui.TextID = "sec.port.suggest"
	textSecPortIdle       kittui.TextID = "sec.port.idle"
	textSecPortWaiting    kittui.TextID = "sec.port.waiting"
	textSecPortLeft       kittui.TextID = "sec.port.left"
	textSecPortLate       kittui.TextID = "sec.port.late"
	textSecPortConfirmed  kittui.TextID = "sec.port.confirmed"
	textSecPortElsewhere  kittui.TextID = "sec.port.elsewhere"
	textSecPortProvider   kittui.TextID = "sec.port.provider"
	textSecPortForeignFW  kittui.TextID = "sec.port.foreignfw"
	textTitleSSHPort      kittui.TextID = "title.sshport"
	textFieldSSHPort      kittui.TextID = "field.sshport"
	textHintSSHPort       kittui.TextID = "hint.sshport"
	textProblemSSHPort    kittui.TextID = "problem.sshport"
	textLeadSSHPortUFW    kittui.TextID = "lead.sshport.ufw"
	textLeadSSHPortForeig kittui.TextID = "lead.sshport.foreign"
	textAskSSHPortOpen    kittui.TextID = "ask.sshport.open"
	textAskSSHPort        kittui.TextID = "ask.sshport"
	textAskSSHPortThen    kittui.TextID = "ask.sshport.then"
	textAskSSHPortBack    kittui.TextID = "ask.sshport.back"
	textHostDoneBackPort  kittui.TextID = "host.donerevertport"
	textAskSSHFinish      kittui.TextID = "ask.sshfinish"
	textAskSSHFinishWhat  kittui.TextID = "ask.sshfinish.what"
	textAskSSHFinishUFW   kittui.TextID = "ask.sshfinish.ufw"
	textAskSSHFinishOther kittui.TextID = "ask.sshfinish.other"
	textAskSSHClose       kittui.TextID = "ask.sshclose"
)

func securitySSHPortEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeySSHPort:     "change port",
		textKeySSHConfirm:  "confirm port change",
		textKeySSHFinish:   "finish port change",
		textSecPortTitle:   "Port",
		textSecPortStd:     "standard port 22",
		textSecPortMoved:   "not the standard port 22",
		textSecPortTrial:   "change waits for confirmation",
		textSecPortListens: "SSH listens on port",
		textSecPortSuggest: "Suggested new port: %d (random, free, no well-known port)",
		textSecPortIdle: "Moving SSH to another port keeps bots that try port 22 away. Steps: 1. Qatlas Host opens the new port in the firewall where it leads ufw or firewalld. " +
			"2. Qatlas Host lets SSH listen on the old and the new port, checks the settings and takes the change back by itself after %s unless you confirm. " +
			"3. You log in anew through the new port and confirm there. 4. Qatlas Host lets SSH listen on the new port only and closes the old port in the firewall. Open sessions stay open.",
		textSecPortWaiting: "Step 3: open a new SSH connection through port %[1]s, for example ssh -p %[1]s <user>@<host>, and run sudo qhost host confirm %[2]s there " +
			"(or open Qatlas Host in that connection and press n on this page). It works only from a login on the new port. " +
			"If nobody confirms, the host takes the change back by itself and SSH keeps the old port.",
		textSecPortLeft:      "Time left: %s",
		textSecPortLate:      "The deadline passed: the change is being taken back now.",
		textSecPortConfirmed: "Step 4: the new port works and the change is confirmed. Press n to let SSH listen on port %s only and to close the old port in the firewall.",
		textSecPortElsewhere: "SSH listens on several ports and no change waits for a confirmation. To finish the move, open Qatlas Host in an SSH login that came in on the new port: this page then offers the last step.",
		textSecPortProvider:  hostchange.SSHPortProviderNote.EN,
		textSecPortForeignFW: hostchange.SSHPortForeignFirewallNote.EN,
		textTitleSSHPort:     "Move SSH to another port",
		textFieldSSHPort:     "New port",
		textHintSSHPort:      "A number from 1 to 65535. The suggestion is random, free and no well-known port.",
		textProblemSSHPort:   "Enter a port number from 1 to 65535.",
		textLeadSSHPortUFW: "Qatlas Host opens the new port in the firewall first, then lets SSH listen on the old and the new port for a trial. " +
			"Nothing is closed yet. " + hostchange.SSHPortProviderNote.EN,
		textLeadSSHPortForeig: "Qatlas Host lets SSH listen on the old and the new port for a trial. Nothing is closed yet. " +
			hostchange.SSHPortForeignFirewallNote.EN + " " + hostchange.SSHPortProviderNote.EN,
		textAskSSHPortOpen: "Open port %s in the firewall, then move SSH to it?",
		textAskSSHPort:     "Move SSH to port %s?",
		textAskSSHPortThen: "Then Qatlas Host runs the second step, which writes the SSH settings, checks them and reloads SSH:",
		textAskSSHPortBack: "SSH then listens on both ports. Unless you confirm from a new login through port %[1]s within %[2]s, the host takes the change back by itself. " +
			"A rule that was added to the firewall stays. The Firewall page closes it.",
		textHostDoneBackPort: "Now open a new SSH connection through port %[3]s and run sudo qhost host confirm %[1]s there within %[2]s, or the change is taken back. " +
			"Do not close this session before.",
		textAskSSHFinish:      "Finish moving SSH to port %s?",
		textAskSSHFinishWhat:  "SSH then listens on port %s only and drops the old port. Open sessions stay open.",
		textAskSSHFinishUFW:   "Then Qatlas Host closes the old port %s in the firewall.",
		textAskSSHFinishOther: "Close the old port in your own firewall and at your provider yourself afterwards.",
		textAskSSHClose:       "Close the old port %s in the firewall?",
	}
}

func securitySSHPortGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeySSHPort:     "Port ändern",
		textKeySSHConfirm:  "Portwechsel bestätigen",
		textKeySSHFinish:   "Portwechsel abschließen",
		textSecPortTitle:   "Port",
		textSecPortStd:     "Standardport 22",
		textSecPortMoved:   "nicht der Standardport 22",
		textSecPortTrial:   "Änderung wartet auf Bestätigung",
		textSecPortListens: "SSH lauscht auf Port",
		textSecPortSuggest: "Vorgeschlagener neuer Port: %d (zufällig, frei, kein bekannter Port)",
		textSecPortIdle: "Ein anderer Port für SSH hält Bots fern, die Port 22 probieren. Schritte: 1. Qatlas Host gibt den neuen Port in der Firewall frei, wo es ufw oder firewalld führt. " +
			"2. Qatlas Host lässt SSH auf dem alten und dem neuen Port lauschen, prüft die Einstellungen und nimmt die Änderung nach %s von selbst zurück, wenn du nicht bestätigst. " +
			"3. Du meldest dich neu über den neuen Port an und bestätigst dort. 4. Qatlas Host lässt SSH nur noch auf dem neuen Port lauschen und schließt den alten Port in der Firewall. Offene Sitzungen bleiben offen.",
		textSecPortWaiting: "Schritt 3: Öffne eine neue SSH-Verbindung über Port %[1]s, zum Beispiel ssh -p %[1]s <Benutzer>@<Host>, und führe dort sudo qhost host confirm %[2]s aus " +
			"(oder öffne dort Qatlas Host und drücke auf dieser Seite n). Es geht nur aus einer Anmeldung über den neuen Port. " +
			"Bestätigt niemand, nimmt der Host die Änderung von selbst zurück, und SSH behält den alten Port.",
		textSecPortLeft:      "Restzeit: %s",
		textSecPortLate:      "Die Frist ist abgelaufen: Die Änderung wird gerade zurückgenommen.",
		textSecPortConfirmed: "Schritt 4: Der neue Port funktioniert und die Änderung ist bestätigt. Drücke n, damit SSH nur noch auf Port %s lauscht und der alte Port in der Firewall geschlossen wird.",
		textSecPortElsewhere: "SSH lauscht auf mehreren Ports, und keine Änderung wartet auf Bestätigung. Öffne zum Abschließen Qatlas Host in einer SSH-Anmeldung über den neuen Port: Diese Seite bietet dort den letzten Schritt an.",
		textSecPortProvider:  hostchange.SSHPortProviderNote.DE,
		textSecPortForeignFW: hostchange.SSHPortForeignFirewallNote.DE,
		textTitleSSHPort:     "SSH auf einen anderen Port legen",
		textFieldSSHPort:     "Neuer Port",
		textHintSSHPort:      "Eine Zahl von 1 bis 65535. Der Vorschlag ist zufällig, frei und kein bekannter Port.",
		textProblemSSHPort:   "Gib eine Portnummer von 1 bis 65535 ein.",
		textLeadSSHPortUFW: "Qatlas Host gibt den neuen Port zuerst in der Firewall frei und lässt SSH dann zur Probe auf dem alten und dem neuen Port lauschen. " +
			"Noch wird nichts geschlossen. " + hostchange.SSHPortProviderNote.DE,
		textLeadSSHPortForeig: "Qatlas Host lässt SSH zur Probe auf dem alten und dem neuen Port lauschen. Noch wird nichts geschlossen. " +
			hostchange.SSHPortForeignFirewallNote.DE + " " + hostchange.SSHPortProviderNote.DE,
		textAskSSHPortOpen: "Port %s in der Firewall freigeben und SSH darauf umstellen?",
		textAskSSHPort:     "SSH auf Port %s umstellen?",
		textAskSSHPortThen: "Danach führt Qatlas Host den zweiten Schritt aus: Er schreibt die SSH-Einstellungen, prüft sie und lädt SSH neu:",
		textAskSSHPortBack: "SSH lauscht danach auf beiden Ports. Bestätigst du aus einer neuen Anmeldung über Port %[1]s nicht innerhalb von %[2]s, nimmt der Host die Änderung von selbst zurück. " +
			"Eine Regel, die in der Firewall angelegt wurde, bleibt. Die Seite Firewall schließt sie.",
		textHostDoneBackPort: "Öffne jetzt eine neue SSH-Verbindung über Port %[3]s und führe dort sudo qhost host confirm %[1]s aus, innerhalb von %[2]s, sonst wird die Änderung zurückgenommen. " +
			"Schließe diese Sitzung nicht vorher.",
		textAskSSHFinish:      "Den Wechsel von SSH auf Port %s abschließen?",
		textAskSSHFinishWhat:  "SSH lauscht danach nur noch auf Port %s und gibt den alten Port auf. Offene Sitzungen bleiben offen.",
		textAskSSHFinishUFW:   "Danach schließt Qatlas Host den alten Port %s in der Firewall.",
		textAskSSHFinishOther: "Schließe den alten Port danach selbst in deiner eigenen Firewall und beim Anbieter.",
		textAskSSHClose:       "Den alten Port %s in der Firewall schließen?",
	}
}
