---
title: Netzwerk
keywords: [Netzwerk, Adressen, WireGuard, Zentrale, DNS-Name, Tailscale, NetBird, Headscale, VPN, Setup-Key, Verwaltungsserver, Anmeldung, Auth-Key, Freigabe, Adresse]
---
# Netzwerk

Der Reiter VPN zeigt dein eigenes WireGuard-Netz und die VPN-Clients dieses Hosts: zuerst die Zentrale, dann je ein Feld für Tailscale und NetBird, wo sie da sind. Der Reiter Adressen zeigt die Schnittstellen, Adressen und Domains dieses Hosts und prüft sie. Der Bereich ist immer sichtbar, weil die Zentrale hier eingerichtet wird und die Adressen eines Hosts immer zu sehen sind. Lesen ändert nichts und braucht kein Root; die Seite liest alle paar Sekunden und mit {reload} neu.

## Dein eigenes VPN (WireGuard-Zentrale)

Eine Zentrale ist der Host, mit dem sich deine anderen Hosts und Geräte verbinden; über sie erreichen sie einander. Sie hat einen DNS-Namen, ein Umzug der Zentrale auf einen anderen Host berührt die Geräte also nicht. Auf einem Host ändert sich nichts, bis du die Zentrale einrichtest.

Ohne Zentrale steht im Feld **nicht eingerichtet** und was das Einrichten tut. {new} öffnet das Formular: den DNS-Namen der Zentrale (Pflicht, zum Beispiel `vpn.example.org`, er muss schon auf diesen Host zeigen: qhost setzt keinen DNS-Eintrag), das Netz (Standard `10.99.0.0/24`, ein privates Netz von /16 bis /29, das dieser Host noch nicht nutzt) und den Port (Standard 51820, UDP). Jede falsche Eingabe wird an ihrem Feld abgelehnt. Danach siehst du die Frage mit jedem Befehl, und erst `y` führt sie mit sudo aus. Fehlt WireGuard, deckt eine Frage beide Schritte ab: zuerst die Installation von `wireguard-tools`, dann das Einrichten der Zentrale.

Hinter der Frage erzeugt qhost den privaten Schlüssel der Zentrale auf diesem Host und legt ihn nur in `/etc/wireguard/qhost0.conf` ab, nur für root lesbar. Er wird nie angezeigt oder protokolliert und ist nicht Teil eines Vorschlags. qhost schaltet die Weiterleitung von IPv4 ein, fügt eine ufw-Regel hinzu, die Verkehr nur innerhalb des VPN-Netzes weiterleitet, öffnet den Port in ufw mit dem Grund WireGuard, startet die Schnittstelle `qhost0` jetzt und bei jedem Start und schreibt `/etc/qhost/vpn.json` ohne Schlüssel. Die Firewall ändert es nur, wo ufw sie führt, sonst lehnt es ab. Das Journal kann das Einrichten zurücknehmen.

Mit Zentrale zeigt das Feld **läuft** oder **läuft nicht**, den DNS-Namen, das Netz, die Adresse der Zentrale, den Port und ob die Schnittstelle `qhost0` existiert. **läuft nicht** heißt, die Schnittstelle ist nicht oben: sieh dir `sudo systemctl status wg-quick@qhost0` an. {delete} entfernt die Zentrale nach einer Frage: Es stoppt die Schnittstelle, löscht die ufw-Regel, schließt den Port und löscht die Konfiguration mit dem privaten Schlüssel. Das lässt sich nicht zurücknehmen, und eine neue Zentrale erzeugt einen neuen Schlüssel, den jeder Teilnehmer neu lernen muss. Die Weiterleitung bleibt an und WireGuard bleibt installiert.

Dasselbe auf der Kommandozeile: `qhost vpn hub setup|show|remove`; siehe `qhost help vpn-hub`.

## Tailscale

Das Feld nennt den Zustand und sagt in einem Satz, was er bedeutet und was zu tun ist:

- **verbunden**: Der Host gehört zu seinem Netz. Name, Netz und Adressen werden gezeigt.
- **nicht angemeldet**: Der Client läuft, aber der Host ist keinem Netz beigetreten. Melde ihn mit `sudo qhost software configure tailscale --secrets-stdin` und einem Auth-Key vom Admin des Netzes an. Für einen eigenen Verwaltungsserver, etwa Headscale, setze zuerst dessen Adresse als Einstellung `login-server`.
- **wartet auf Freigabe**: Der Host hat sich angemeldet, aber der Admin des Netzes muss ihn freigeben.
- **läuft nicht**: Der Hintergrunddienst `tailscaled` läuft nicht.
- **ausgeschaltet**: Der Client wurde mit `tailscale down` ausgeschaltet.
- **startet**: Der Client ist noch nicht verbunden.
- **unbekannter Zustand**: Der Client meldet einen Zustand, den diese qhost-Version nicht kennt.

Der Auth-Key wird hier nie angezeigt.

## NetBird

Das Rezept `netbird` (`sudo qhost software install netbird`) betreibt den NetBird-Client als Container, als Stack des Deployments, im Netz des Hosts, damit andere Hosts und Geräte ihn direkt erreichen. Die Einstellung `management-url` ist die Adresse des Verwaltungsservers: standardmäßig NetBird Cloud oder dein eigener, nur https. Das Image des Clients ist auf eine Version und ihren Digest festgelegt. Zum Lesen braucht NetBird kein Root: Das Feld sieht die Netzwerkschnittstelle `wt0`, die der Client anlegt, und den Stand von qhost. Es zeigt:

- **verbunden**: Der Host hat Adressen im NetBird-Netz. Sie werden mit dem Verwaltungsserver gezeigt.
- **nicht verbunden**: qhost hat den Client eingerichtet, aber der Host hat noch keine Adresse. Vom Host aus sieht qhost nicht, warum. Meist fehlt der Setup-Key oder wurde abgelehnt, der Verwaltungsserver ist nicht erreichbar oder der Container läuft nicht. Gib den Schlüssel mit `sudo qhost software configure netbird --secrets-stdin` und `{"setup-key":"..."}` über die Standardeingabe, und lies das Protokoll des Clients mit `sudo docker logs netbird-netbird-1`.

Der Setup-Key liegt im Tresor und in `secrets.env` des Stacks, das Git nie enthält. Er wird nie angezeigt, protokolliert oder Teil eines Vorschlags.

Ein NetBird, das schon da war, wird so gezeigt, wie es ist, und bleibt unverändert. Das Rezept richtet neben einem verbundenen Client keinen zweiten ein.

Lässt sich ein Zustand einen Moment nicht lesen, behält die Seite die letzten Werte und sagt das.

{menu} wechselt den Bereich, {quit} beendet.

Einzelheiten: `qhost help software`.
