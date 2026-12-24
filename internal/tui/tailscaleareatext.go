package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Network area.
const (
	textAreaNetwork        kittui.TextID = "area.network"
	textNetTailscale       kittui.TextID = "network.tailscale"
	textNetName            kittui.TextID = "network.name"
	textNetNetwork         kittui.TextID = "network.network"
	textNetAddresses       kittui.TextID = "network.addresses"
	textNetVersion         kittui.TextID = "network.version"
	textNetReadFailed      kittui.TextID = "network.readfailed"
	textNetStNotRunning    kittui.TextID = "network.state.notrunning"
	textNetStNeedsLogin    kittui.TextID = "network.state.needslogin"
	textNetStNeedsApproval kittui.TextID = "network.state.needsapproval"
	textNetStStopped       kittui.TextID = "network.state.stopped"
	textNetStStarting      kittui.TextID = "network.state.starting"
	textNetStConnected     kittui.TextID = "network.state.connected"
	textNetStUnknown       kittui.TextID = "network.state.unknown"
	textNetNotRunning      kittui.TextID = "network.text.notrunning"
	textNetNeedsLogin      kittui.TextID = "network.text.needslogin"
	textNetNeedsApproval   kittui.TextID = "network.text.needsapproval"
	textNetStopped         kittui.TextID = "network.text.stopped"
	textNetStarting        kittui.TextID = "network.text.starting"
	textNetConnected       kittui.TextID = "network.text.connected"
	textNetUnknown         kittui.TextID = "network.text.unknown"
)

// tailscaleEnglish is the English text of the Network area, with the panel of NetBird.
func tailscaleEnglish() map[kittui.TextID]string {
	return joinTexts(netbirdEnglish(), map[kittui.TextID]string{
		textAreaNetwork:        "Network",
		textNetTailscale:       "Tailscale",
		textNetName:            "Name",
		textNetNetwork:         "Network",
		textNetAddresses:       "Addresses",
		textNetVersion:         "Version",
		textNetReadFailed:      "The state could not be read just now. The values above are from the last time it worked.",
		textNetStNotRunning:    "not running",
		textNetStNeedsLogin:    "not signed in",
		textNetStNeedsApproval: "waiting for approval",
		textNetStStopped:       "switched off",
		textNetStStarting:      "starting",
		textNetStConnected:     "connected",
		textNetStUnknown:       "unknown state",
		textNetNotRunning: "Tailscale is installed, but its background service (tailscaled) is not running, so this host is not connected. " +
			"An admin can start it with this command:\n" +
			"sudo systemctl start tailscaled",
		textNetNeedsLogin: "Tailscale is installed, but this host has not joined a network yet. To sign it in, an admin runs this command:\n" +
			"sudo qhost software configure tailscale --secrets-stdin\n" +
			"and passes the auth key as {\"auth-key\":\"...\"} on standard input. " +
			"The key comes from the admin of the network: Tailscale, or your own control server such as Headscale. For your own server, " +
			"also set the setting login-server. The key is never shown or logged.",
		textNetNeedsApproval: "This host has signed in, but the admin of the network has to approve it before it is connected. " +
			"Ask them to approve this host in their admin console. This page updates by itself.",
		textNetStopped: "Tailscale is signed in but switched off ('tailscale down'), so this host is not connected. " +
			"An admin can switch it on again with this command:\n" +
			"sudo tailscale up",
		textNetStarting:  "Tailscale is starting and has not connected yet. This usually takes a few seconds.",
		textNetConnected: "This host is connected to its private network and can be reached under the addresses below by the other hosts and devices of that network.",
		textNetUnknown:   "Tailscale reports a state that this version of Qatlas Host does not know. Run 'tailscale status' on the host to see what it says.",
	})
}

func tailscaleGerman() map[kittui.TextID]string {
	return joinTexts(netbirdGerman(), map[kittui.TextID]string{
		textAreaNetwork:        "Netzwerk",
		textNetTailscale:       "Tailscale",
		textNetName:            "Name",
		textNetNetwork:         "Netz",
		textNetAddresses:       "Adressen",
		textNetVersion:         "Version",
		textNetReadFailed:      "Der Zustand ließ sich gerade nicht lesen. Die Werte oben stammen vom letzten erfolgreichen Lesen.",
		textNetStNotRunning:    "läuft nicht",
		textNetStNeedsLogin:    "nicht angemeldet",
		textNetStNeedsApproval: "wartet auf Freigabe",
		textNetStStopped:       "ausgeschaltet",
		textNetStStarting:      "startet",
		textNetStConnected:     "verbunden",
		textNetStUnknown:       "unbekannter Zustand",
		textNetNotRunning: "Tailscale ist installiert, aber sein Hintergrunddienst (tailscaled) läuft nicht, dieser Host ist also nicht verbunden. " +
			"Ein Admin kann ihn mit diesem Befehl starten:\n" +
			"sudo systemctl start tailscaled",
		textNetNeedsLogin: "Tailscale ist installiert, aber dieser Host ist noch keinem Netz beigetreten. Zum Anmelden führt ein Admin diesen Befehl aus:\n" +
			"sudo qhost software configure tailscale --secrets-stdin\n" +
			"und übergibt den Auth-Key als {\"auth-key\":\"...\"} über die Standardeingabe. " +
			"Den Schlüssel stellt der Admin des Netzes aus: Tailscale oder dein eigener Verwaltungsserver, etwa Headscale. Für einen eigenen Server " +
			"wird zusätzlich die Einstellung login-server gesetzt. Der Schlüssel wird nie angezeigt oder protokolliert.",
		textNetNeedsApproval: "Dieser Host hat sich angemeldet, aber der Admin des Netzes muss ihn freigeben, bevor er verbunden ist. " +
			"Bitte ihn, diesen Host in seiner Verwaltung freizugeben. Diese Seite aktualisiert sich von selbst.",
		textNetStopped: "Tailscale ist angemeldet, aber ausgeschaltet ('tailscale down'), dieser Host ist also nicht verbunden. " +
			"Ein Admin schaltet es mit diesem Befehl wieder ein:\n" +
			"sudo tailscale up",
		textNetStarting:  "Tailscale startet und ist noch nicht verbunden. Das dauert meist wenige Sekunden.",
		textNetConnected: "Dieser Host ist mit seinem privaten Netz verbunden und für die anderen Hosts und Geräte dieses Netzes unter den Adressen unten erreichbar.",
		textNetUnknown:   "Tailscale meldet einen Zustand, den diese Version von Qatlas Host nicht kennt. Führe 'tailscale status' auf dem Host aus, um zu sehen, was es sagt.",
	})
}
