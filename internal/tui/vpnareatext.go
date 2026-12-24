package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the tab VPN of the Network area: the hub of the own WireGuard network.
const (
	textNetTabVPN       kittui.TextID = "network.tab.vpn"
	textVPNHub          kittui.TextID = "vpn.hub"
	textVPNReading      kittui.TextID = "vpn.reading"
	textVPNStOff        kittui.TextID = "vpn.state.off"
	textVPNStRunning    kittui.TextID = "vpn.state.running"
	textVPNStDown       kittui.TextID = "vpn.state.down"
	textVPNOff          kittui.TextID = "vpn.text.off"
	textVPNRunning      kittui.TextID = "vpn.text.running"
	textVPNDown         kittui.TextID = "vpn.text.down"
	textVPNDNSName      kittui.TextID = "vpn.dnsname"
	textVPNHubAddress   kittui.TextID = "vpn.hubaddress"
	textVPNPort         kittui.TextID = "vpn.port"
	textVPNInterface    kittui.TextID = "vpn.interface"
	textVPNIfaceUp      kittui.TextID = "vpn.interface.up"
	textVPNIfaceMissing kittui.TextID = "vpn.interface.missing"
	textVPNReadFailed   kittui.TextID = "vpn.readfailed"
	textKeyVPNSetup     kittui.TextID = "key.vpnsetup"
	textKeyVPNRemove    kittui.TextID = "key.vpnremove"
	textTitleVPNSetup   kittui.TextID = "title.vpnsetup"
	textLeadVPNSetup    kittui.TextID = "lead.vpnsetup"
	textFieldVPNDNS     kittui.TextID = "field.vpndns"
	textHintVPNDNS      kittui.TextID = "hint.vpndns"
	textFieldVPNNetwork kittui.TextID = "field.vpnnetwork"
	textHintVPNNetwork  kittui.TextID = "hint.vpnnetwork"
	textFieldVPNPort    kittui.TextID = "field.vpnport"
	textHintVPNPort     kittui.TextID = "hint.vpnport"
	textAskVPNSetup     kittui.TextID = "ask.vpnsetup"
	textAskVPNSetupWG   kittui.TextID = "ask.vpnsetupwg"
	textLeadVPNInstall  kittui.TextID = "lead.vpninstall"
	textAskVPNRemove    kittui.TextID = "ask.vpnremove"
	textWhatVPNRemove   kittui.TextID = "what.vpnremove"
)

var vpnTexts = map[kittui.TextID][2]string{
	textNetTabVPN:    {"VPN", "VPN"},
	textVPNHub:       {"Your own VPN (WireGuard hub)", "Dein eigenes VPN (WireGuard-Zentrale)"},
	textVPNReading:   {"Reading the state of the hub…", "Der Zustand der Zentrale wird gelesen…"},
	textVPNStOff:     {"not set up", "nicht eingerichtet"},
	textVPNStRunning: {"running", "läuft"},
	textVPNStDown:    {"not running", "läuft nicht"},
	textVPNOff: {
		"{new} makes this host the hub of your own private network.",
		"{new} macht diesen Host zur Zentrale deines eigenen privaten Netzes.",
	},
	textVPNRunning: {
		"This host is the hub of your own WireGuard network. Other hosts and devices connect to the DNS name below and reach each other through this host.",
		"Dieser Host ist die Zentrale deines eigenen WireGuard-Netzes. Andere Hosts und Geräte verbinden sich mit dem DNS-Namen unten und erreichen einander über diesen Host.",
	},
	textVPNDown: {
		"This host is set up as the hub, but its interface is not up, so nobody can connect. Host > Services shows the log of the service wg-quick@qhost0 and restarts it.",
		"Dieser Host ist als Zentrale eingerichtet, aber seine Schnittstelle ist nicht oben, es kann sich also niemand verbinden. Host > Dienste zeigt das Protokoll des Dienstes wg-quick@qhost0 und startet ihn neu.",
	},
	textVPNDNSName:      {"DNS name", "DNS-Name"},
	textVPNHubAddress:   {"Address of the hub", "Adresse der Zentrale"},
	textVPNPort:         {"Port (UDP)", "Port (UDP)"},
	textVPNInterface:    {"Interface", "Schnittstelle"},
	textVPNIfaceUp:      {"up", "oben"},
	textVPNIfaceMissing: {"missing", "fehlt"},
	textVPNReadFailed: {
		"The state of the hub could not be read just now. The values above are from the last time it worked.",
		"Der Zustand der Zentrale ließ sich gerade nicht lesen. Die Werte oben stammen vom letzten erfolgreichen Lesen.",
	},
	textKeyVPNSetup:   {"set up hub", "Zentrale einrichten"},
	textKeyVPNRemove:  {"remove hub", "Zentrale entfernen"},
	textTitleVPNSetup: {"Set up the hub", "Zentrale einrichten"},
	textLeadVPNSetup: {
		"This makes this host the hub of your own WireGuard network. Before anything runs, you see every command and confirm it. " +
			"The private key is made on this host and stays in a file only root can read.",
		"Das macht diesen Host zur Zentrale deines eigenen WireGuard-Netzes. Bevor etwas läuft, siehst du jeden Befehl und bestätigst ihn. " +
			"Der private Schlüssel entsteht auf diesem Host und bleibt in einer Datei, die nur root lesen kann.",
	},
	textFieldVPNDNS: {"DNS name of the hub", "DNS-Name der Zentrale"},
	textHintVPNDNS: {
		"Required, for example vpn.example.org. Hosts and devices connect to this name. It must point to this host. Not an IP address.",
		"Pflicht, zum Beispiel vpn.example.org. Hosts und Geräte verbinden sich mit diesem Namen. Er muss auf diesen Host zeigen. Keine IP-Adresse.",
	},
	textFieldVPNNetwork: {"Network of the VPN", "Netz des VPN"},
	textHintVPNNetwork: {
		"A private IPv4 network from /16 to /29 that this host does not use yet. The hub gets its first address.",
		"Ein privates IPv4-Netz von /16 bis /29, das dieser Host noch nicht nutzt. Die Zentrale bekommt die erste Adresse.",
	},
	textFieldVPNPort: {"Port (UDP)", "Port (UDP)"},
	textHintVPNPort: {
		"The port the hub listens on. It is opened in the firewall with the reason WireGuard.",
		"Der Port, auf dem die Zentrale lauscht. Er wird in der Firewall mit dem Grund WireGuard geöffnet.",
	},
	textAskVPNSetup: {
		"Make this host the hub of your own WireGuard network at %s: network %s, port %s (UDP). It makes the key of the hub, " +
			"turns on forwarding, adds a firewall rule inside the network, opens the port and starts the interface qhost0.",
		"Diesen Host zur Zentrale deines eigenen WireGuard-Netzes unter %s machen: Netz %s, Port %s (UDP). Er erzeugt den Schlüssel der Zentrale, " +
			"schaltet die Weiterleitung ein, fügt eine Firewall-Regel im Netz hinzu, öffnet den Port und startet die Schnittstelle qhost0.",
	},
	textAskVPNSetupWG: {
		"WireGuard is not installed. Install it (the package wireguard-tools), then make this host the hub of your own WireGuard network at %s: " +
			"network %s, port %s (UDP). It makes the key of the hub, turns on forwarding, adds a firewall rule inside the network, opens the port " +
			"and starts the interface qhost0.",
		"WireGuard ist nicht installiert. Es wird installiert (das Paket wireguard-tools), dann wird dieser Host zur Zentrale deines eigenen " +
			"WireGuard-Netzes unter %s: Netz %s, Port %s (UDP). Er erzeugt den Schlüssel der Zentrale, schaltet die Weiterleitung ein, fügt eine " +
			"Firewall-Regel im Netz hinzu, öffnet den Port und startet die Schnittstelle qhost0.",
	},
	textLeadVPNInstall: {
		"One confirmation covers both steps. They run in this order, the install first:",
		"Eine Bestätigung deckt beide Schritte ab. Sie laufen in dieser Reihenfolge, zuerst die Installation:",
	},
	textAskVPNRemove: {
		"Remove the WireGuard hub %s from this host: stop the interface, delete the firewall rule, close the port and delete the configuration with the private key.",
		"Die WireGuard-Zentrale %s von diesem Host entfernen: die Schnittstelle stoppen, die Firewall-Regel löschen, den Port schließen und die Konfiguration mit dem privaten Schlüssel löschen.",
	},
	textWhatVPNRemove: {
		"Runs with sudo and cannot be undone. Members can no longer connect. The private key is deleted and not kept: a new hub makes a new key that every member has to learn. Forwarding stays on and WireGuard stays installed. If you are moving the hub, remove it only once the DNS name points to the new host, or hosts and devices lose their hub.",
		"Läuft mit sudo und lässt sich nicht zurücknehmen. Teilnehmer können sich nicht mehr verbinden. Der private Schlüssel wird gelöscht und nicht aufbewahrt: eine neue Zentrale erzeugt einen neuen Schlüssel, den jeder Teilnehmer neu lernen muss. Die Weiterleitung bleibt an und WireGuard bleibt installiert. Ziehst du die Zentrale um, entferne sie erst, wenn der DNS-Name auf den neuen Host zeigt, sonst verlieren Hosts und Geräte ihre Zentrale.",
	},
}

func vpnEnglish() map[kittui.TextID]string { return pickTexts(vpnTexts, 0) }

func vpnGerman() map[kittui.TextID]string { return pickTexts(vpnTexts, 1) }
