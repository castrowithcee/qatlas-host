package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the moving of the hub: the package of the old hub, the import on the new host and the check of the DNS name.
const (
	textKeyVPNMove            kittui.TextID = "key.vpnmove"
	textKeyVPNImport          kittui.TextID = "key.vpnimport"
	textKeyVPNDNS             kittui.TextID = "key.vpndns"
	textVPNMove               kittui.TextID = "vpn.move"
	textVPNMoveText           kittui.TextID = "vpn.move.text"
	textTitleVPNMoveExport    kittui.TextID = "title.vpnmoveexport"
	textTitleVPNMoveImport    kittui.TextID = "title.vpnmoveimport"
	textLeadVPNMoveExport     kittui.TextID = "lead.vpnmoveexport"
	textLeadVPNMoveImport     kittui.TextID = "lead.vpnmoveimport"
	textFieldVPNMoveFile      kittui.TextID = "field.vpnmovefile"
	textHintVPNMoveExportFile kittui.TextID = "hint.vpnmoveexportfile"
	textHintVPNMoveImportFile kittui.TextID = "hint.vpnmoveimportfile"
	textFieldVPNMovePassword  kittui.TextID = "field.vpnmovepassword"
	textHintVPNMovePassword   kittui.TextID = "hint.vpnmovepassword"
	textFieldVPNMoveRepeat    kittui.TextID = "field.vpnmoverepeat"
	textHintVPNMoveRepeat     kittui.TextID = "hint.vpnmoverepeat"
	textFieldVPNMoveOpen      kittui.TextID = "field.vpnmoveopen"
	textHintVPNMoveOpen       kittui.TextID = "hint.vpnmoveopen"
	textProblemVPNMoveShort   kittui.TextID = "problem.vpnmoveshort"
	textProblemVPNMoveNoFile  kittui.TextID = "problem.vpnmovenofile"
	textAskVPNMoveExport      kittui.TextID = "ask.vpnmoveexport"
	textAskVPNMoveImport      kittui.TextID = "ask.vpnmoveimport"
	textAskVPNMoveImportWG    kittui.TextID = "ask.vpnmoveimportwg"
	textVPNMoveWritten        kittui.TextID = "vpn.move.written"
	textVPNMoveHolds          kittui.TextID = "vpn.move.holds"
	textVPNMoveKeepApart      kittui.TextID = "vpn.move.keepapart"
	textVPNMoveNext           kittui.TextID = "vpn.move.next"
	textVPNMoveNotWritten     kittui.TextID = "vpn.move.notwritten"
	textVPNMoveNotWrittenWhy  kittui.TextID = "vpn.move.notwrittenwhy"
	textVPNDNSUnchecked       kittui.TextID = "vpn.dns.unchecked"
	textVPNDNSBusy            kittui.TextID = "vpn.dns.busy"
	textVPNDNSHere            kittui.TextID = "vpn.dns.here"
	textVPNDNSElsewhere       kittui.TextID = "vpn.dns.elsewhere"
	textVPNDNSNone            kittui.TextID = "vpn.dns.none"
	textVPNDNSFailed          kittui.TextID = "vpn.dns.failed"
	textVPNDNSErr             kittui.TextID = "vpn.dns.err"
	textVPNDNSHintFail        kittui.TextID = "vpn.dns.hintfail"
	textVPNDNSHintNAT         kittui.TextID = "vpn.dns.hintnat"
)

var vpnMoveTexts = map[kittui.TextID][2]string{
	textKeyVPNMove:   {"move hub", "Zentrale umziehen"},
	textKeyVPNImport: {"import hub package", "Umzugspaket einspielen"},
	textKeyVPNDNS:    {"check DNS name", "DNS-Namen prüfen"},
	textVPNMove:      {"Moving the hub to another host", "Umzug der Zentrale auf einen anderen Host"},
	textVPNMoveText: {
		"The hub can move to another host without touching a single member or device, because they all find it by its DNS name. The steps:\n" +
			"1. Here, \"move hub\" writes a moving package: one file that a password of your choice encrypts. It holds the private key of this hub, " +
			"its network, port and DNS name and every host and device with its internet setting. Nothing changes on this host, and the hub keeps running.\n" +
			"2. On the new host, which has no hub, \"import hub package\" opens the file with the password and sets that host up as the hub with the same key and members.\n" +
			"3. At your DNS provider, point the DNS name to the new host. Qatlas Host sets no DNS record. \"check DNS name\" shows where the name points, compared with the host it runs on.\n" +
			"4. Once the name points to the new host, remove the old hub here. Remove it earlier and hosts and devices lose their hub, because its key goes with it.",
		"Die Zentrale kann auf einen anderen Host umziehen, ohne dass sich ein einziger Teilnehmer oder ein einziges Gerät ändert, denn alle finden sie über ihren DNS-Namen. Die Schritte:\n" +
			"1. Hier schreibt \"Zentrale umziehen\" ein Umzugspaket: eine Datei, die ein Passwort deiner Wahl verschlüsselt. Sie enthält den privaten Schlüssel dieser Zentrale, " +
			"ihr Netz, ihren Port und ihren DNS-Namen und jeden Host und jedes Gerät mit seiner Internet-Einstellung. Auf diesem Host ändert sich nichts, und die Zentrale läuft weiter.\n" +
			"2. Auf dem neuen Host, der keine Zentrale hat, öffnet \"Umzugspaket einspielen\" die Datei mit dem Passwort und richtet diesen Host als Zentrale mit demselben Schlüssel und denselben Teilnehmern ein.\n" +
			"3. Lass bei deinem DNS-Anbieter den DNS-Namen auf den neuen Host zeigen. Qatlas Host setzt keinen DNS-Eintrag. \"DNS-Namen prüfen\" zeigt, wohin der Name zeigt, verglichen mit dem Host, auf dem es läuft.\n" +
			"4. Sobald der Name auf den neuen Host zeigt, entferne hier die alte Zentrale. Entfernst du sie früher, verlieren Hosts und Geräte ihre Zentrale, denn ihr Schlüssel geht mit.",
	},
	textTitleVPNMoveExport: {"Move the hub: make the package", "Zentrale umziehen: Paket erzeugen"},
	textTitleVPNMoveImport: {"Move the hub here: import the package", "Zentrale hierher umziehen: Paket einspielen"},
	textLeadVPNMoveExport: {
		"This writes the moving package of this hub into a new file. It holds the private key of this hub, its network, port and DNS name and every host and device with its internet setting. " +
			"The password you choose encrypts it (PBKDF2 with SHA-256, then AES-256-GCM) and is not in the file. Whoever has the file and the password can run this hub, so keep them apart " +
			"and delete the file after the move. Nothing changes on this host, and the hub keeps running until you remove it.",
		"Das schreibt das Umzugspaket dieser Zentrale in eine neue Datei. Es enthält den privaten Schlüssel dieser Zentrale, ihr Netz, ihren Port und ihren DNS-Namen und jeden Host und jedes Gerät mit seiner Internet-Einstellung. " +
			"Das Passwort, das du wählst, verschlüsselt es (PBKDF2 mit SHA-256, dann AES-256-GCM) und steht nicht in der Datei. Wer die Datei und das Passwort hat, kann diese Zentrale betreiben: bewahre sie getrennt auf " +
			"und lösche die Datei nach dem Umzug. Auf diesem Host ändert sich nichts, und die Zentrale läuft weiter, bis du sie entfernst.",
	},
	textLeadVPNMoveImport: {
		"This makes this host the hub of your network from a moving package, with the key and the members of the old hub, so that no host and no device changes. " +
			"The package is opened with its password first, and the question shows what it holds and every command. The old hub keeps running with the same key until you remove it. " +
			"This host must not be a hub or a member yet.",
		"Das macht diesen Host aus einem Umzugspaket zur Zentrale deines Netzes, mit dem Schlüssel und den Teilnehmern der alten Zentrale, damit sich kein Host und kein Gerät ändert. " +
			"Das Paket wird zuerst mit seinem Passwort geöffnet, und die Frage zeigt, was es enthält, und jeden Befehl. Die alte Zentrale läuft mit demselben Schlüssel weiter, bis du sie entfernst. " +
			"Dieser Host darf noch keine Zentrale und kein Teilnehmer sein.",
	},
	textFieldVPNMoveFile: {"File of the package", "Datei des Pakets"},
	textHintVPNMoveExportFile: {
		"A new file in a folder that exists, for example /home/you/hub-move.pkg. Qatlas Host never writes over a file. It belongs to you and only you can read it (mode 0600).",
		"Eine neue Datei in einem Ordner, der existiert, zum Beispiel /home/du/hub-move.pkg. Qatlas Host schreibt nie über eine Datei. Sie gehört dir, und nur du kannst sie lesen (Modus 0600).",
	},
	textHintVPNMoveImportFile: {
		"The file that the old hub wrote, unchanged. Copy it to this host first, for example with scp.",
		"Die Datei, die die alte Zentrale geschrieben hat, unverändert. Kopiere sie zuerst auf diesen Host, zum Beispiel mit scp.",
	},
	textFieldVPNMovePassword: {"Password of the package", "Passwort des Pakets"},
	textHintVPNMovePassword: {
		"At least 12 characters. It is not shown and not kept, and without it the package cannot be opened.",
		"Mindestens 12 Zeichen. Es wird nicht angezeigt und nicht gespeichert, und ohne es lässt sich das Paket nicht öffnen.",
	},
	textFieldVPNMoveRepeat: {"Repeat the password", "Passwort wiederholen"},
	textHintVPNMoveRepeat:  {"The same password again.", "Dasselbe Passwort noch einmal."},
	textFieldVPNMoveOpen:   {"Password of the package", "Passwort des Pakets"},
	textHintVPNMoveOpen: {
		"The password that was chosen when the package was made. It is not shown.",
		"Das Passwort, das beim Erzeugen des Pakets gewählt wurde. Es wird nicht angezeigt.",
	},
	textProblemVPNMoveShort: {
		"The password has fewer than %d characters: whoever has the file and a short password can run your hub.",
		"Das Passwort hat weniger als %d Zeichen: Wer die Datei und ein kurzes Passwort hat, kann deine Zentrale betreiben.",
	},
	textProblemVPNMoveNoFile: {"Name the file of the package.", "Nenne die Datei des Pakets."},
	textAskVPNMoveExport: {
		"Make the moving package of this hub and write it to the new file %s. Qatlas Host reads the private key of the hub from /etc/wireguard/qhost0.conf as root, " +
			"puts it with the DNS name, the network, the port and every host and device into a package that your password encrypts, and writes it to the file with mode 0600. " +
			"The key is not shown, journaled or logged. Nothing changes on this host.",
		"Das Umzugspaket dieser Zentrale erzeugen und in die neue Datei %s schreiben. Qatlas Host liest den privaten Schlüssel der Zentrale als root aus /etc/wireguard/qhost0.conf, " +
			"legt ihn mit DNS-Namen, Netz, Port und jedem Host und Gerät in ein Paket, das dein Passwort verschlüsselt, und schreibt es mit Modus 0600 in die Datei. " +
			"Der Schlüssel wird nicht angezeigt, nicht ins Journal und nicht ins Protokoll geschrieben. Auf diesem Host ändert sich nichts.",
	},
	textAskVPNMoveImport: {
		"Move the hub %s to this host from the package: network %s, port %s (UDP), %d hosts and %d devices, %d of them with internet. " +
			"Qatlas Host puts the private key of the old hub into /etc/wireguard/qhost0.conf (root only, never shown) with these members as peers, turns on forwarding, " +
			"adds a firewall rule inside the network, opens the port and starts the interface qhost0 now and at every boot. For devices with internet it also adds the forwarding to the outside and the NAT. " +
			"No host and no device changes. The old hub keeps running until you remove it.",
		"Die Zentrale %s aus dem Paket auf diesen Host umziehen: Netz %s, Port %s (UDP), %d Hosts und %d Geräte, davon %d mit Internet. " +
			"Qatlas Host legt den privaten Schlüssel der alten Zentrale mit diesen Teilnehmern als Gegenstellen in /etc/wireguard/qhost0.conf ab (nur für root, nie angezeigt), schaltet die Weiterleitung ein, " +
			"fügt eine Firewall-Regel im Netz hinzu, öffnet den Port und startet die Schnittstelle qhost0 jetzt und bei jedem Start. Für Geräte mit Internet kommen die Weiterleitung nach außen und die NAT dazu. " +
			"Kein Host und kein Gerät ändert sich. Die alte Zentrale läuft weiter, bis du sie entfernst.",
	},
	textAskVPNMoveImportWG: {
		"WireGuard is not installed. Install it (the package wireguard-tools), then move the hub %s to this host from the package: network %s, port %s (UDP), %d hosts and %d devices, %d of them with internet. " +
			"Qatlas Host puts the private key of the old hub into /etc/wireguard/qhost0.conf (root only, never shown) with these members as peers, turns on forwarding, " +
			"adds a firewall rule inside the network, opens the port and starts the interface qhost0. No host and no device changes. The old hub keeps running until you remove it.",
		"WireGuard ist nicht installiert. Es wird installiert (das Paket wireguard-tools), dann wird die Zentrale %s aus dem Paket auf diesen Host umgezogen: Netz %s, Port %s (UDP), %d Hosts und %d Geräte, davon %d mit Internet. " +
			"Qatlas Host legt den privaten Schlüssel der alten Zentrale mit diesen Teilnehmern als Gegenstellen in /etc/wireguard/qhost0.conf ab (nur für root, nie angezeigt), schaltet die Weiterleitung ein, " +
			"fügt eine Firewall-Regel im Netz hinzu, öffnet den Port und startet die Schnittstelle qhost0. Kein Host und kein Gerät ändert sich. Die alte Zentrale läuft weiter, bis du sie entfernst.",
	},
	textVPNMoveWritten: {"The moving package is written to %s", "Das Umzugspaket ist nach %s geschrieben"},
	textVPNMoveHolds: {
		"The file holds the private key of this hub, its network, port and DNS name and every host and device. Only your password opens it, and the password is not in the file.",
		"Die Datei enthält den privaten Schlüssel dieser Zentrale, ihr Netz, ihren Port und ihren DNS-Namen und jeden Host und jedes Gerät. Nur dein Passwort öffnet sie, und das Passwort steht nicht in der Datei.",
	},
	textVPNMoveKeepApart: {
		"Whoever has the file and the password can run this hub. Keep them apart, and delete the file once the move is done.",
		"Wer die Datei und das Passwort hat, kann diese Zentrale betreiben. Bewahre sie getrennt auf, und lösche die Datei, sobald der Umzug fertig ist.",
	},
	textVPNMoveNext: {
		"Next: take the file to the new host and import it there (Network, VPN). Then point the DNS name to the new host. This hub keeps running until you remove it, once the name points to the new host.",
		"Als Nächstes: bring die Datei auf den neuen Host und spiele sie dort ein (Netzwerk, VPN). Lass dann den DNS-Namen auf den neuen Host zeigen. Diese Zentrale läuft weiter, bis du sie entfernst, sobald der Name auf den neuen Host zeigt.",
	},
	textVPNMoveNotWritten: {"The moving package could not be written to %s", "Das Umzugspaket ließ sich nicht nach %s schreiben"},
	textVPNMoveNotWrittenWhy: {
		"%s. The package is gone and nothing changed on this host. Make it again with another file name.",
		"%s. Das Paket ist verworfen, und auf diesem Host hat sich nichts geändert. Erzeuge es noch einmal mit einem anderen Dateinamen.",
	},
	textVPNDNSUnchecked: {"DNS name not checked", "DNS-Name nicht geprüft"},
	textVPNDNSBusy:      {"checking the DNS name…", "der DNS-Name wird geprüft…"},
	textVPNDNSHere: {
		"%s points to this host. On the new hub this means the move can finish: hosts and devices find this host already, so remove the old hub now. On the old hub it means the name has not moved yet.",
		"%s zeigt auf diesen Host. Auf der neuen Zentrale heißt das, dass der Umzug fertig werden kann: Hosts und Geräte finden diesen Host schon, entferne also jetzt die alte Zentrale. Auf der alten Zentrale heißt es, dass der Name noch nicht umgezogen ist.",
	},
	textVPNDNSElsewhere: {
		"%s still points elsewhere: %s is no address of this host. As long as that is so, hosts and devices still reach the hub at that address. Point the name to the host that is to be the hub, wait until the change has arrived and check again.",
		"%s zeigt noch woandershin: %s ist keine Adresse dieses Hosts. Solange das so ist, erreichen Hosts und Geräte die Zentrale noch unter dieser Adresse. Lass den Namen auf den Host zeigen, der die Zentrale sein soll, warte, bis die Änderung angekommen ist, und prüfe noch einmal.",
	},
	textVPNDNSNone: {
		"%s has no A or AAAA record yet, so it points nowhere. Create the record at your DNS provider, wait until it has arrived and check again.",
		"%s hat noch keinen A- oder AAAA-Eintrag und zeigt deshalb nirgendwohin. Lege den Eintrag bei deinem DNS-Anbieter an, warte, bis er angekommen ist, und prüfe noch einmal.",
	},
	textVPNDNSFailed: {
		"The DNS lookup of %s failed, so it is not known where the name points. Check again in a moment.",
		"Die DNS-Abfrage von %s ist gescheitert, deshalb ist nicht bekannt, wohin der Name zeigt. Prüfe in einem Moment noch einmal.",
	},
	textVPNDNSErr: {"The DNS name could not be checked: %s", "Der DNS-Name ließ sich nicht prüfen: %s"},
	textVPNDNSHintFail: {
		"The public address of this host could not be asked (%s), so only the addresses of its interfaces were compared.",
		"Die öffentliche Adresse dieses Hosts ließ sich nicht abfragen (%s), deshalb wurden nur die Adressen seiner Schnittstellen verglichen.",
	},
	textVPNDNSHintNAT: {
		"The public address of this host is not asked for, so only the addresses of its interfaces were compared. Behind address translation (NAT) the public address is none of them: " +
			"turn the lookup on with '%s' (it tells an outside service the address of this host) and check again.",
		"Die öffentliche Adresse dieses Hosts wird nicht abgefragt, deshalb wurden nur die Adressen seiner Schnittstellen verglichen. Hinter einer Adressübersetzung (NAT) ist die öffentliche Adresse keine davon: " +
			"schalte die Abfrage mit '%s' ein (sie nennt einem fremden Dienst die Adresse dieses Hosts) und prüfe noch einmal.",
	},
}

func vpnMoveEnglish() map[kittui.TextID]string { return pickTexts(vpnMoveTexts, 0) }

func vpnMoveGerman() map[kittui.TextID]string { return pickTexts(vpnMoveTexts, 1) }
