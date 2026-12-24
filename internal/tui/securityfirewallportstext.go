package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the forms that open and close a port on the Firewall page.
const (
	textFwWhy          kittui.TextID = "fw.why"
	textFwCannotChange kittui.TextID = "fw.cannotchange"
	textKeyFwOpen      kittui.TextID = "key.fwopen"
	textKeyFwClose     kittui.TextID = "key.fwclose"
	textTitleFwOpen    kittui.TextID = "title.fwopen"
	textTitleFwClose   kittui.TextID = "title.fwclose"
	textLeadFwOpen     kittui.TextID = "lead.fwopen"
	textLeadFwClose    kittui.TextID = "lead.fwclose"
	// The leads where firewalld is the firewall that qhost leads.
	textLeadFwOpenFirewalld  kittui.TextID = "lead.fwopen.firewalld"
	textLeadFwCloseFirewalld kittui.TextID = "lead.fwclose.firewalld"
	textFieldFwPort          kittui.TextID = "field.fwport"
	textHintFwPort           kittui.TextID = "hint.fwport"
	textFieldFwProto         kittui.TextID = "field.fwproto"
	textHintFwProto          kittui.TextID = "hint.fwproto"
	textFieldFwReason        kittui.TextID = "field.fwreason"
	textHintFwReason         kittui.TextID = "hint.fwreason"
	textFieldFwClose         kittui.TextID = "field.fwclose"
	textHintFwClose          kittui.TextID = "hint.fwclose"
	textFwTCP                kittui.TextID = "fw.tcp"
	textFwUDP                kittui.TextID = "fw.udp"
	textProblemFwPort        kittui.TextID = "problem.fwport"
	textAskFwOpen            kittui.TextID = "ask.fwopen"
	textAskFwClose           kittui.TextID = "ask.fwclose"
)

func firewallPortsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwWhy:          "why: %s",
		textFwCannotChange: "Qatlas Host opens and closes ports only in ufw or firewalld, and only where it leads the firewall. Here it does not, so this page only reads.",
		textKeyFwOpen:      "open port",
		textKeyFwClose:     "close port",
		textTitleFwOpen:    "Open a port",
		textTitleFwClose:   "Close a port",
		textLeadFwOpen: "This adds a rule to the firewall (ufw) that lets everyone on the internet reach the port. Whatever listens on it becomes reachable. " +
			"The reason is stored as the comment of the rule, so anyone who reads the firewall later sees why the port is open.",
		textLeadFwClose: "This deletes the ufw rule that lets everyone reach the port. The port of the SSH server is never closed.",
		textLeadFwOpenFirewalld: "This adds the port to the default zone of the firewall (firewalld), in the running firewall and in its permanent " +
			"configuration, so that everyone on the internet can reach it, also after a restart. Whatever listens on it becomes reachable. " +
			"firewalld keeps no comment per rule, so Qatlas Host saves the reason in /etc/qhost/port-reasons.json, where anyone who reads the firewall " +
			"with Qatlas Host later sees why the port is open.",
		textLeadFwCloseFirewalld: "This removes the port from the default zone of firewalld, in the running firewall and in its permanent configuration, " +
			"and its reason from /etc/qhost/port-reasons.json. A service of the zone such as ssh stays as it is. The port of the SSH server is never closed.",
		textFieldFwPort:   "Port",
		textHintFwPort:    "A number from 1 to 65535.",
		textFieldFwProto:  "Protocol",
		textHintFwProto:   "tcp for most services such as web servers, udp for some such as voice or games.",
		textFieldFwReason: "Reason",
		textHintFwReason:  "Required: one line, at most 120 characters, for example: web server of the demo shop.",
		textFieldFwClose:  "Port to close",
		textHintFwClose:   "Ports that the firewall lets through, with their reason.",
		textFwTCP:         "tcp",
		textFwUDP:         "udp",
		textProblemFwPort: "Enter a port number from 1 to 65535.",
		textAskFwOpen:     "Open port %s (%s) in the firewall (%s) for everyone? Reason: %s",
		textAskFwClose:    "Close port %s (%s) in the firewall (%s)?",
	}
}

func firewallPortsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwWhy:          "Grund: %s",
		textFwCannotChange: "Qatlas Host öffnet und schließt Ports nur in ufw oder firewalld und nur, wo es die Firewall führt. Hier ist das nicht der Fall, darum liest diese Seite nur.",
		textKeyFwOpen:      "Port öffnen",
		textKeyFwClose:     "Port schließen",
		textTitleFwOpen:    "Port öffnen",
		textTitleFwClose:   "Port schließen",
		textLeadFwOpen: "Das fügt der Firewall (ufw) eine Regel hinzu, die jedem im Internet den Zugriff auf den Port erlaubt. Was dort lauscht, wird erreichbar. " +
			"Der Grund wird als Kommentar der Regel gespeichert, so sieht jeder, der die Firewall später liest, warum der Port offen ist.",
		textLeadFwClose: "Das löscht die ufw-Regel, die jedem den Zugriff auf den Port erlaubt. Der Port des SSH-Servers wird nie geschlossen.",
		textLeadFwOpenFirewalld: "Das fügt den Port der Standardzone der Firewall (firewalld) hinzu, in der laufenden Firewall und in ihrer dauerhaften " +
			"Konfiguration, so dass jeder im Internet ihn erreicht, auch nach einem Neustart. Was dort lauscht, wird erreichbar. " +
			"firewalld kennt keinen Kommentar je Regel, darum speichert Qatlas Host den Grund in /etc/qhost/port-reasons.json, wo jeder, der die Firewall " +
			"später mit Qatlas Host liest, sieht, warum der Port offen ist.",
		textLeadFwCloseFirewalld: "Das entfernt den Port aus der Standardzone von firewalld, in der laufenden Firewall und in ihrer dauerhaften Konfiguration, " +
			"und seinen Grund aus /etc/qhost/port-reasons.json. Ein Dienst der Zone wie ssh bleibt, wie er ist. Der Port des SSH-Servers wird nie geschlossen.",
		textFieldFwPort:   "Port",
		textHintFwPort:    "Eine Zahl von 1 bis 65535.",
		textFieldFwProto:  "Protokoll",
		textHintFwProto:   "tcp für die meisten Dienste wie Webserver, udp für einige wie Sprache oder Spiele.",
		textFieldFwReason: "Grund",
		textHintFwReason:  "Pflicht: eine Zeile, höchstens 120 Zeichen, zum Beispiel: Webserver des Demo-Shops.",
		textFieldFwClose:  "Port zum Schließen",
		textHintFwClose:   "Ports, die die Firewall durchlässt, mit ihrem Grund.",
		textFwTCP:         "tcp",
		textFwUDP:         "udp",
		textProblemFwPort: "Gib eine Portnummer von 1 bis 65535 ein.",
		textAskFwOpen:     "Port %s (%s) in der Firewall (%s) für alle öffnen? Grund: %s",
		textAskFwClose:    "Port %s (%s) in der Firewall (%s) schließen?",
	}
}
