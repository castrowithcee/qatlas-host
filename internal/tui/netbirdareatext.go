package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the NetBird panel of the Network area; the shared ones (connected, addresses) are Tailscale's.
const (
	textNetNetbird  kittui.TextID = "network.netbird"
	textNbServer    kittui.TextID = "network.netbird.server"
	textNbStWaiting kittui.TextID = "network.netbird.state.waiting"
	textNbWaiting   kittui.TextID = "network.netbird.text.waiting"
	textNbConnected kittui.TextID = "network.netbird.text.connected"
	textNbForeign   kittui.TextID = "network.netbird.text.foreign"
)

func netbirdEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textNetNetbird:  "NetBird",
		textNbServer:    "Management server",
		textNbStWaiting: "not connected",
		textNbWaiting:   "This host has no address in the NetBird network yet, usually because the setup key is missing or refused, the management server cannot be reached or the container does not run. Set the key under Software > Recipes, and see the log of the client under Deployment > Containers. This page updates by itself.",
		textNbConnected: "This host is connected to its NetBird network and can be reached under the addresses below by the other hosts and devices " +
			"of that network, directly where the network allows it.",
		textNbForeign: "NetBird is running on this host, but Qatlas Host did not set it up. Qatlas Host only shows it here and changes nothing about it.",
	}
}

func netbirdGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textNetNetbird:  "NetBird",
		textNbServer:    "Verwaltungsserver",
		textNbStWaiting: "nicht verbunden",
		textNbWaiting:   "Dieser Host hat noch keine Adresse im NetBird-Netz, meist weil der Setup-Key fehlt oder abgelehnt wurde, der Verwaltungsserver nicht erreichbar ist oder der Container nicht läuft. Setze den Schlüssel unter Software > Rezepte, und sieh das Protokoll des Clients unter Deployment > Container. Diese Seite aktualisiert sich von selbst.",
		textNbConnected: "Dieser Host ist mit seinem NetBird-Netz verbunden und für die anderen Hosts und Geräte dieses Netzes unter den Adressen " +
			"unten erreichbar, direkt, wo das Netz es erlaubt.",
		textNbForeign: "NetBird läuft auf diesem Host, aber Qatlas Host hat es nicht eingerichtet. Qatlas Host zeigt es hier nur an und ändert daran nichts.",
	}
}
