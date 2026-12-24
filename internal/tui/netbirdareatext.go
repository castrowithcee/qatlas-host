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
		textNbWaiting: "Qatlas Host set NetBird up as a container (the stack netbird), but this host has no address in the NetBird network yet. " +
			"From here Qatlas Host cannot tell why. Usually the setup key is missing or was refused, the management server cannot be reached, " +
			"or the container does not run. An admin can look at the log of the client with:\n" +
			"sudo docker logs netbird-netbird-1\n" +
			"To give the host a setup key, an admin runs:\n" +
			"sudo qhost software configure netbird --secrets-stdin\n" +
			"and passes the key as {\"setup-key\":\"...\"} on standard input. The key comes from the admin of your NetBird: NetBird Cloud or " +
			"your own management server, which is set with the setting management-url. The key is never shown or logged. This page updates by itself.",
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
		textNbWaiting: "Qatlas Host hat NetBird als Container eingerichtet (der Stack netbird), aber dieser Host hat noch keine Adresse im NetBird-Netz. " +
			"Von hier aus kann Qatlas Host nicht sagen, warum. Meist fehlt der Setup-Key oder wurde abgelehnt, der Verwaltungsserver ist nicht erreichbar " +
			"oder der Container läuft nicht. Ein Admin sieht das Protokoll des Clients mit:\n" +
			"sudo docker logs netbird-netbird-1\n" +
			"Um dem Host einen Setup-Key zu geben, führt ein Admin aus:\n" +
			"sudo qhost software configure netbird --secrets-stdin\n" +
			"und übergibt den Schlüssel als {\"setup-key\":\"...\"} über die Standardeingabe. Den Schlüssel stellt der Admin deines NetBird aus: " +
			"NetBird Cloud oder dein eigener Verwaltungsserver, der mit der Einstellung management-url gesetzt wird. Der Schlüssel wird nie angezeigt " +
			"oder protokolliert. Diese Seite aktualisiert sich von selbst.",
		textNbConnected: "Dieser Host ist mit seinem NetBird-Netz verbunden und für die anderen Hosts und Geräte dieses Netzes unter den Adressen " +
			"unten erreichbar, direkt, wo das Netz es erlaubt.",
		textNbForeign: "NetBird läuft auf diesem Host, aber Qatlas Host hat es nicht eingerichtet. Qatlas Host zeigt es hier nur an und ändert daran nichts.",
	}
}
