package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the devices of the own WireGuard network: adding one, its configuration on screen and the file of it.
const (
	textKeyVPNDevice          kittui.TextID = "key.vpndevice"
	textTitleVPNDevice        kittui.TextID = "title.vpndevice"
	textLeadVPNDevice         kittui.TextID = "lead.vpndevice"
	textFieldVPNDeviceName    kittui.TextID = "field.vpndevicename"
	textHintVPNDeviceName     kittui.TextID = "hint.vpndevicename"
	textFieldVPNDeviceKey     kittui.TextID = "field.vpndevicekey"
	textHintVPNDeviceKey      kittui.TextID = "hint.vpndevicekey"
	textVPNDeviceKeyMade      kittui.TextID = "vpn.devicekey.made"
	textVPNDeviceKeyOwn       kittui.TextID = "vpn.devicekey.own"
	textFieldVPNDeviceReach   kittui.TextID = "field.vpndevicereach"
	textHintVPNDeviceReach    kittui.TextID = "hint.vpndevicereach"
	textVPNDeviceReachVPN     kittui.TextID = "vpn.devicereach.vpn"
	textVPNDeviceReachNet     kittui.TextID = "vpn.devicereach.internet"
	textFieldVPNDeviceDNS     kittui.TextID = "field.vpndevicedns"
	textHintVPNDeviceDNS      kittui.TextID = "hint.vpndevicedns"
	textFieldVPNDevicePubKey  kittui.TextID = "field.vpndevicepubkey"
	textHintVPNDevicePubKey   kittui.TextID = "hint.vpndevicepubkey"
	textProblemDeviceDNSNeeds kittui.TextID = "problem.vpndevicednsneeds"
	textProblemDeviceDNSOnly  kittui.TextID = "problem.vpndevicednsonly"
	textProblemDeviceKeyBad   kittui.TextID = "problem.vpndevicekeybad"
	textProblemDeviceKeyOnly  kittui.TextID = "problem.vpndevicekeyonly"
	textAskVPNDevice          kittui.TextID = "ask.vpndevice"
	textAskVPNDeviceOwn       kittui.TextID = "ask.vpndeviceown"
	textNoteVPNDeviceNet      kittui.TextID = "note.vpndeviceinternet"
	textAskVPNDeviceRemove    kittui.TextID = "ask.vpndeviceremove"
	textVPNDeviceRow          kittui.TextID = "vpn.device.row"
	textVPNPickDevice         kittui.TextID = "vpn.pick.device"
	textTitleVPNDeviceShown   kittui.TextID = "title.vpndeviceshown"
	textVPNDeviceShown        kittui.TextID = "vpn.deviceshown"
	textVPNDeviceScan         kittui.TextID = "vpn.devicescan"
	textVPNDeviceOnce         kittui.TextID = "vpn.deviceonce"
	textVPNDeviceOwnNote      kittui.TextID = "vpn.deviceownnote"
	textVPNDeviceSaved        kittui.TextID = "vpn.devicesaved"
	textAnswerVPNDeviceFile   kittui.TextID = "answer.vpndevicefile"
	textTitleVPNDeviceFile    kittui.TextID = "title.vpndevicefile"
	textVPNDeviceFileAsk      kittui.TextID = "vpn.devicefile.ask"
	textVPNDeviceFileAgain    kittui.TextID = "vpn.devicefile.again"
	textAnswerVPNDeviceWrite  kittui.TextID = "answer.vpndevicewrite"
)

var vpnDeviceTexts = map[kittui.TextID][2]string{
	textKeyVPNDevice:   {"add device", "Gerät hinzufügen"},
	textTitleVPNDevice: {"Add a device", "Gerät hinzufügen"},
	textLeadVPNDevice: {
		"A device is your own phone, tablet or laptop. It joins the network with a configuration for its WireGuard app and reaches the hosts of the network through this host. " +
			"By default Qatlas Host makes the key of the device, shows its configuration once as a QR code and forgets the private key. Or the app makes the key and you paste only its public key.",
		"Ein Gerät ist dein eigenes Handy, Tablet oder Notebook. Es tritt dem Netz mit einer Konfiguration für seine WireGuard-App bei und erreicht die Hosts des Netzes über diesen Host. " +
			"Standardmäßig erzeugt Qatlas Host den Schlüssel des Geräts, zeigt seine Konfiguration einmal als QR-Code und vergisst den privaten Schlüssel. Oder die App erzeugt den Schlüssel und du fügst nur den öffentlichen Schlüssel ein.",
	},
	textFieldVPNDeviceName: {"Name of the device", "Name des Geräts"},
	textHintVPNDeviceName: {
		"1 to 32 lowercase letters, digits and dashes, such as phone-anna.",
		"1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche, zum Beispiel phone-anna.",
	},
	textFieldVPNDeviceKey: {"Key", "Schlüssel"},
	textHintVPNDeviceKey: {
		"Qatlas Host makes the key pair here, or the WireGuard app of the device made it and you paste its public key below.",
		"Qatlas Host erzeugt das Schlüsselpaar hier, oder die WireGuard-App des Geräts hat es erzeugt und du fügst unten ihren öffentlichen Schlüssel ein.",
	},
	textVPNDeviceKeyMade:    {"Qatlas Host makes the key (shown once)", "Qatlas Host erzeugt den Schlüssel (einmal angezeigt)"},
	textVPNDeviceKeyOwn:     {"the app made the key (paste the public key)", "die App hat den Schlüssel erzeugt (öffentlichen Schlüssel einfügen)"},
	textFieldVPNDeviceReach: {"Network of the device", "Netz des Geräts"},
	textHintVPNDeviceReach: {
		"With the internet all traffic of the device goes through this host, which then forwards it to the internet.",
		"Mit Internet läuft der gesamte Verkehr des Geräts über diesen Host, der ihn dann ins Internet weiterleitet.",
	},
	textVPNDeviceReachVPN: {"only the VPN", "nur das VPN"},
	textVPNDeviceReachNet: {"the VPN and the internet", "das VPN und das Internet"},
	textFieldVPNDeviceDNS: {"DNS server (only with the internet)", "DNS-Server (nur mit Internet)"},
	textHintVPNDeviceDNS: {
		"The IP address of a DNS server the device asks, such as 9.9.9.9 or the one of your network. Required with the internet.",
		"Die IP-Adresse eines DNS-Servers, den das Gerät fragt, zum Beispiel 9.9.9.9 oder der deines Netzes. Mit Internet erforderlich.",
	},
	textFieldVPNDevicePubKey: {"Public key (only if the app made the key)", "Öffentlicher Schlüssel (nur wenn die App den Schlüssel erzeugt hat)"},
	textHintVPNDevicePubKey: {
		"44 characters that end in =, copied from the WireGuard app of the device. Never paste a private key.",
		"44 Zeichen, die auf = enden, aus der WireGuard-App des Geräts kopiert. Füge nie einen privaten Schlüssel ein.",
	},
	textProblemDeviceDNSNeeds: {"A device with the internet needs the IP address of a DNS server.", "Ein Gerät mit Internet braucht die IP-Adresse eines DNS-Servers."},
	textProblemDeviceDNSOnly:  {"A DNS server belongs to the choice with the internet only.", "Ein DNS-Server gehört nur zur Wahl mit Internet."},
	textProblemDeviceKeyBad: {
		"This is not a public WireGuard key: copy the 44 characters that end in = from the app.",
		"Das ist kein öffentlicher WireGuard-Schlüssel: kopiere die 44 Zeichen, die auf = enden, aus der App.",
	},
	textProblemDeviceKeyOnly: {"A public key belongs to the choice that the app made the key.", "Ein öffentlicher Schlüssel gehört nur zur Wahl, dass die App den Schlüssel erzeugt hat."},
	textAskVPNDevice: {
		"Add the device %s to the VPN: give it the next free address, add it as a peer to the interface qhost0 and to the configuration and record it as a device. " +
			"Qatlas Host makes its key pair here as root with wg genkey and shows the configuration once. It keeps no copy of the private key.",
		"Das Gerät %s zum VPN hinzufügen: ihm die nächste freie Adresse geben, es als Gegenstelle zur Schnittstelle qhost0 und zur Konfiguration hinzufügen und als Gerät festhalten. " +
			"Qatlas Host erzeugt sein Schlüsselpaar hier als root mit wg genkey und zeigt die Konfiguration einmal an. Es behält keine Kopie des privaten Schlüssels.",
	},
	textAskVPNDeviceOwn: {
		"Add the device %s to the VPN with the public key you pasted: give it the next free address, add it as a peer to the interface qhost0 and to the configuration and record it as a device. " +
			"No private key is made or shown here.",
		"Das Gerät %s mit dem eingefügten öffentlichen Schlüssel zum VPN hinzufügen: ihm die nächste freie Adresse geben, es als Gegenstelle zur Schnittstelle qhost0 und zur Konfiguration hinzufügen und als Gerät festhalten. " +
			"Hier wird kein privater Schlüssel erzeugt oder angezeigt.",
	},
	textNoteVPNDeviceNet: {
		"This host then forwards the internet traffic of the device and translates its addresses (NAT), so it appears on the internet with the address of this host. " +
			"The first such device adds the forwarding to the outside and the NAT, the last one removed takes them away.",
		"Dieser Host leitet dann den Internetverkehr des Geräts weiter und übersetzt seine Adressen (NAT), sodass er mit der Adresse dieses Hosts im Internet erscheint. " +
			"Das erste solche Gerät fügt die Weiterleitung nach außen und die NAT hinzu, das letzte entfernte nimmt sie wieder weg.",
	},
	textAskVPNDeviceRemove: {
		"Remove the device %s from the VPN: take it off the interface qhost0 and out of the configuration and the list, so it can no longer reach the hub or the other members. The configuration in its app stays.",
		"Das Gerät %s aus dem VPN entfernen: von der Schnittstelle qhost0, aus der Konfiguration und aus der Liste nehmen, sodass es die Zentrale und die anderen Teilnehmer nicht mehr erreicht. Die Konfiguration in seiner App bleibt.",
	},
	textVPNDeviceRow:        {"%s  %s  device (%s), added %s, last contact: %s", "%s  %s  Gerät (%s), hinzugefügt %s, letzter Kontakt: %s"},
	textVPNPickDevice:       {"%s (device, %s)", "%s (Gerät, %s)"},
	textTitleVPNDeviceShown: {"Configuration of a device", "Konfiguration eines Geräts"},
	textVPNDeviceShown:      {"Configuration of the device %s", "Konfiguration des Geräts %s"},
	textVPNDeviceScan: {
		"Scan the code with the WireGuard app of the device (add a tunnel, scan a QR code) or import the text. If the code is cut off, make the terminal larger or save the file.",
		"Scanne den Code mit der WireGuard-App des Geräts (Tunnel hinzufügen, QR-Code scannen) oder importiere den Text. Ist der Code abgeschnitten, vergrößere das Terminal oder speichere die Datei.",
	},
	textVPNDeviceOnce: {
		"This is the only time Qatlas Host shows the private key of the device. Qatlas Host forgets it when you close this screen and keeps no copy in a file, the journal, the log or its state. If it is lost, remove the device and add it again.",
		"Das ist das einzige Mal, dass Qatlas Host den privaten Schlüssel des Geräts zeigt. Qatlas Host vergisst ihn, wenn du diese Ansicht schließt, und behält keine Kopie in einer Datei, im Journal, im Log oder in seinem Zustand. Geht er verloren, entferne das Gerät und füge es neu hinzu.",
	},
	textVPNDeviceOwnNote: {
		"Fill these values into the tunnel that the WireGuard app of the device made. Its private key stays in the app.",
		"Trage diese Werte in den Tunnel ein, den die WireGuard-App des Geräts erzeugt hat. Ihr privater Schlüssel bleibt in der App.",
	},
	textVPNDeviceSaved: {
		"Saved to %s (readable by you only). Delete the file once the device has the configuration.",
		"Gespeichert in %s (nur für dich lesbar). Lösche die Datei, sobald das Gerät die Konfiguration hat.",
	},
	textAnswerVPNDeviceFile:  {"save as file", "als Datei speichern"},
	textTitleVPNDeviceFile:   {"Save the configuration", "Konfiguration speichern"},
	textAnswerVPNDeviceWrite: {"save", "speichern"},
	textVPNDeviceFileAsk: {
		"Path of the new file. Qatlas Host never writes over an existing file or a link. The file is readable by you only.",
		"Pfad der neuen Datei. Qatlas Host schreibt nie über eine bestehende Datei oder einen Link. Die Datei ist nur für dich lesbar.",
	},
	textVPNDeviceFileAgain: {"%s. Give another path.", "%s. Gib einen anderen Pfad an."},
}

func vpnDeviceEnglish() map[kittui.TextID]string { return pickTexts(vpnDeviceTexts, 0) }

func vpnDeviceGerman() map[kittui.TextID]string { return pickTexts(vpnDeviceTexts, 1) }
