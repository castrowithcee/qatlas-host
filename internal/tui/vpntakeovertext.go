package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the VPNs that qhost found and does not lead, and of the take-over of a WireGuard.
const (
	textKeyVPNTakeOver       kittui.TextID = "key.vpntakeover"
	textVPNFound             kittui.TextID = "vpn.found"
	textVPNFoundNote         kittui.TextID = "vpn.found.note"
	textVPNFoundLead         kittui.TextID = "vpn.found.lead"
	textVPNFoundDown         kittui.TextID = "vpn.found.down"
	textVPNFoundFits         kittui.TextID = "vpn.found.fits"
	textVPNFoundNoFit        kittui.TextID = "vpn.found.nofit"
	textVPNFoundPeer         kittui.TextID = "vpn.found.peer"
	textVPNFoundEndpoint     kittui.TextID = "vpn.found.endpoint"
	textVPNFoundHeadscale    kittui.TextID = "vpn.found.headscale"
	textVPNFoundNoRoot       kittui.TextID = "vpn.found.noroot"
	textVPNRoleHub           kittui.TextID = "vpn.role.hub"
	textVPNRoleMember        kittui.TextID = "vpn.role.member"
	textVPNRoleOther         kittui.TextID = "vpn.role.other"
	textVPNPickTakeOver      kittui.TextID = "vpn.pick.takeover"
	textVPNTakeOverNoDNS     kittui.TextID = "vpn.takeover.nodns"
	textVPNTakeOverGone      kittui.TextID = "vpn.takeover.gone"
	textTitleVPNTakeOver     kittui.TextID = "title.vpntakeover"
	textLeadVPNTakeOver      kittui.TextID = "lead.vpntakeover"
	textFieldVPNTakeOver     kittui.TextID = "field.vpntakeover"
	textHintVPNTakeOverDNS   kittui.TextID = "hint.vpntakeoverdns"
	textAskVPNTakeOverHub    kittui.TextID = "ask.vpntakeoverhub"
	textAskVPNTakeOverMember kittui.TextID = "ask.vpntakeovermember"
	textVPNTakenOver         kittui.TextID = "vpn.takenover"
)

var vpnTakeOverTexts = map[kittui.TextID][2]string{
	textKeyVPNTakeOver: {"take over WireGuard", "WireGuard übernehmen"},
	textVPNFound:       {"Found on this host", "Auf diesem Host gefunden"},
	textVPNFoundNote:   {"not led by Qatlas Host", "nicht von Qatlas Host geführt"},
	textVPNFoundLead: {
		"Qatlas Host found VPNs that it does not lead. Looking changes nothing, and a private key is never read or shown. NetBird and Tailscale have their own panels.",
		"Qatlas Host hat VPNs gefunden, die es nicht führt. Das Ansehen ändert nichts, und ein privater Schlüssel wird nie gelesen oder angezeigt. NetBird und Tailscale haben eigene Felder.",
	},
	textVPNFoundDown: {"not up", "nicht oben"},
	textVPNFoundFits: {
		"Qatlas Host can take it over: it keeps its key, address, port and peers and leads it from then on.",
		"Qatlas Host kann es übernehmen: Es behält Schlüssel, Adresse, Port und Gegenstellen und führt es ab dann.",
	},
	textVPNFoundNoFit: {"Qatlas Host cannot take it over: %s", "Qatlas Host kann es nicht übernehmen: %s"},
	textVPNFoundPeer:  {"Peer %s, allowed %s, last contact %s", "Gegenstelle %s, erlaubt %s, letzter Kontakt %s"},
	textVPNFoundEndpoint: {
		", endpoint %s", ", Endpunkt %s",
	},
	textVPNFoundHeadscale: {
		"Headscale (%s): a control server for Tailscale clients runs on this host. Qatlas Host only shows it and does not lead it.",
		"Headscale (%s): Auf diesem Host läuft ein Steuerserver für Tailscale-Clients. Qatlas Host zeigt ihn nur an und führt ihn nicht.",
	},
	textVPNFoundNoRoot: {
		"Without root, Qatlas Host sees only the interfaces and their addresses. Start Qatlas Host with sudo to see the configurations, the peers and whether a WireGuard can be taken over.",
		"Ohne root sieht Qatlas Host nur die Schnittstellen und ihre Adressen. Starte Qatlas Host mit sudo, dann siehst du die Konfigurationen, die Gegenstellen und ob sich ein WireGuard übernehmen lässt.",
	},
	textVPNRoleHub:       {"hub", "Zentrale"},
	textVPNRoleMember:    {"member", "Teilnehmer"},
	textVPNRoleOther:     {"other", "anderes"},
	textVPNPickTakeOver:  {"%s (%s, %s)", "%s (%s, %s)"},
	textVPNTakeOverNoDNS: {"%s is a member: it takes no DNS name. Leave the field empty.", "%s ist ein Teilnehmer und braucht keinen DNS-Namen. Lass das Feld leer."},
	textVPNTakeOverGone:  {"%s cannot be taken over any more. Close this form and read again.", "%s lässt sich nicht mehr übernehmen. Schließe das Formular und lies neu."},
	textTitleVPNTakeOver: {"Take over WireGuard", "WireGuard übernehmen"},
	textLeadVPNTakeOver: {
		"Qatlas Host leads a WireGuard that is there already from now on. It keeps its key, address, port and peers and moves to the interface qhost0. Before anything runs, you see every command and confirm it.",
		"Qatlas Host führt ein vorhandenes WireGuard ab jetzt. Es behält Schlüssel, Adresse, Port und Gegenstellen und zieht auf die Schnittstelle qhost0 um. Bevor etwas läuft, siehst du jeden Befehl und bestätigst ihn.",
	},
	textFieldVPNTakeOver: {"WireGuard to take over", "WireGuard, das übernommen wird"},
	textHintVPNTakeOverDNS: {
		"Only for a hub, required: the name its members reach it by, for example vpn.example.org. It must point to this host. Leave it empty for a member.",
		"Nur für eine Zentrale, Pflicht: der Name, unter dem ihre Teilnehmer sie erreichen, zum Beispiel vpn.example.org. Er muss auf diesen Host zeigen. Für einen Teilnehmer leer lassen.",
	},
	textAskVPNTakeOverHub: {
		"Take over the WireGuard %s as the hub of your own network at %s: it keeps its key, its address %s, its port %s (UDP) and its %s peers, which become members. " +
			"The configuration moves to qhost0, the old service stops and wg-quick@qhost0 starts, so the VPN is down for a moment. Qatlas Host turns on forwarding, " +
			"adds a firewall rule inside the network and opens the port where no rule opens it yet.",
		"Das WireGuard %s als Zentrale deines eigenen Netzes unter %s übernehmen: Es behält seinen Schlüssel, seine Adresse %s, seinen Port %s (UDP) und seine %s Gegenstellen, die Teilnehmer werden. " +
			"Die Konfiguration zieht nach qhost0 um, der alte Dienst stoppt und wg-quick@qhost0 startet, das VPN ist also kurz unterbrochen. Qatlas Host schaltet die Weiterleitung ein, " +
			"fügt eine Firewall-Regel im Netz hinzu und öffnet den Port, wo ihn noch keine Regel öffnet.",
	},
	textAskVPNTakeOverMember: {
		"Take over the WireGuard %s as a member of the hub %s: it keeps its key, its address %s and the hub as its peer. The configuration moves to qhost0, " +
			"the old service stops and wg-quick@qhost0 starts, so the VPN is down for a moment.",
		"Das WireGuard %s als Teilnehmer der Zentrale %s übernehmen: Es behält seinen Schlüssel, seine Adresse %s und die Zentrale als Gegenstelle. Die Konfiguration zieht nach qhost0 um, " +
			"der alte Dienst stoppt und wg-quick@qhost0 startet, das VPN ist also kurz unterbrochen.",
	},
	textVPNTakenOver: {
		"This host took over its WireGuard from a configuration that was there. There is no invitation and no answer for the hub: the hub knows this host already.",
		"Dieser Host hat sein WireGuard aus einer vorhandenen Konfiguration übernommen. Es gibt weder Einladung noch Antwort für die Zentrale: Die Zentrale kennt diesen Host schon.",
	},
}

func vpnTakeOverEnglish() map[kittui.TextID]string { return pickTexts(vpnTakeOverTexts, 0) }

func vpnTakeOverGerman() map[kittui.TextID]string { return pickTexts(vpnTakeOverTexts, 1) }
