---
title: Netzwerk
keywords: [Netzwerk, Adressen, WireGuard, Zentrale, Teilnehmer, Einladung, Antwort, Beitritt, DNS-Name, Tailscale, NetBird, Headscale, VPN, Setup-Key, Verwaltungsserver, Anmeldung, Auth-Key, Freigabe, Adresse]
---
# Netzwerk

Die Seite VPN zeigt dein eigenes WireGuard-Netz und die VPN-Clients dieses Hosts: zuerst die Zentrale, dann je ein Feld für Tailscale und NetBird, wo sie da sind, dann das Feld der gefundenen VPNs, die Qatlas Host nicht führt (Hilfeseite Auf diesem Host gefundene VPNs). Die Seite Adressen zeigt die Schnittstellen, Adressen und Domains dieses Hosts und prüft sie. Der Bereich ist immer sichtbar, weil die Zentrale hier eingerichtet wird und die Adressen eines Hosts immer zu sehen sind. Lesen ändert nichts und braucht kein Root; die Seite liest alle paar Sekunden und mit {reload} neu.

## Dein eigenes VPN (WireGuard-Zentrale)

Eine Zentrale ist der Host, mit dem sich deine anderen Hosts und Geräte verbinden; über sie erreichen sie einander. Sie hat einen DNS-Namen, ein Umzug der Zentrale auf einen anderen Host berührt die Geräte also nicht. Auf einem Host ändert sich nichts, bis du die Zentrale einrichtest.

Ohne Zentrale steht im Feld **nicht eingerichtet** und was das Einrichten tut. {new} öffnet das Formular: den DNS-Namen der Zentrale (Pflicht, zum Beispiel `vpn.example.org`, er muss schon auf diesen Host zeigen: Qatlas Host setzt keinen DNS-Eintrag), das Netz (Standard `10.99.0.0/24`, ein privates Netz von /16 bis /29, das dieser Host noch nicht nutzt) und den Port (Standard 51820, UDP). Jede falsche Eingabe wird an ihrem Feld abgelehnt. Danach siehst du die Frage mit jedem Befehl, und erst `y` führt sie mit sudo aus. Fehlt WireGuard, deckt eine Frage beide Schritte ab: zuerst die Installation von `wireguard-tools`, dann das Einrichten der Zentrale.

Hinter der Frage erzeugt Qatlas Host den privaten Schlüssel der Zentrale auf diesem Host und legt ihn nur in `/etc/wireguard/qhost0.conf` ab, nur für root lesbar. Er wird nie angezeigt oder protokolliert und ist nicht Teil eines Vorschlags. Qatlas Host schaltet die Weiterleitung von IPv4 ein, fügt eine ufw-Regel oder die firewalld-Policy `qhost-vpn` hinzu, die Verkehr nur innerhalb des VPN-Netzes weiterleitet, öffnet den Port mit dem Grund WireGuard, startet die Schnittstelle `qhost0` jetzt und bei jedem Start und schreibt `/etc/qhost/vpn.json` ohne Schlüssel. Die Firewall ändert es nur, wo ufw oder firewalld sie führt, sonst lehnt es ab. Für die Policy lädt firewalld neu: Offene Verbindungen bleiben, und Docker schreibt seine Regeln neu. Das Journal kann das Einrichten zurücknehmen.

Mit Zentrale zeigt das Feld den DNS-Namen, das Netz, die Adresse der Zentrale, den Port und ob die Schnittstelle `qhost0` existiert. Ist die Schnittstelle nicht oben, sagt das Feld es: Host > Dienste zeigt das Protokoll des Dienstes `wg-quick@qhost0` und startet ihn neu. {delete} entfernt die Zentrale nach einer Frage: Es stoppt die Schnittstelle, löscht die Firewall-Regel, schließt den Port und löscht die Konfiguration mit dem privaten Schlüssel. Das lässt sich nicht zurücknehmen, und eine neue Zentrale erzeugt einen neuen Schlüssel, den jeder Teilnehmer neu lernen muss. Die Weiterleitung bleibt an und WireGuard bleibt installiert.

Um die Zentrale auf einen anderen Host umzuziehen, ohne einen Teilnehmer oder ein Gerät anzufassen, siehe die Hilfeseite Zentrale auf einen anderen Host umziehen: {vpnmove} (Zentrale umziehen) erzeugt ein Paket, das ein Passwort öffnet, und {vpnimport} (Umzugspaket einspielen) richtet daraus die neue Zentrale ein. Dasselbe auf der Kommandozeile: `qhost vpn hub setup|show|remove|export|import|dns`; siehe `qhost help vpn-hub`.

## Hosts, die deinem VPN beitreten

Ein Host tritt in drei Schritten bei. Zwischen den Hosts wandert nichts von selbst: du kopierst zwei kurze Texte von einem Bildschirm auf den anderen. Keiner enthält einen privaten Schlüssel; der private Schlüssel eines Hosts entsteht auf diesem Host und verlässt ihn nie.

Auf der Zentrale listet das Feld **Teilnehmer** die Teilnehmer und die offenen Einladungen. Zu einem Teilnehmer zeigt es Name, Adresse, den Tag des Beitritts und den letzten Kontakt. Der letzte Kontakt ist der jüngste Handshake von WireGuard, und nur root kann ihn lesen: ohne root steht im Feld **nicht verfügbar** und dass sudo ihn zeigt, starte Qatlas Host also mit `sudo`.

1. Auf der Zentrale fragt {new} (Host einladen) nach einem Namen für den neuen Host, zum Beispiel `web-1`. Nach der Frage reserviert Qatlas Host die nächste freie Adresse des Netzes und hält eine Einladung fest, die 24 Stunden gilt und nur einmal funktioniert. Das Feld zeigt die Einladung als eine Zeile Text, `qhost-vpn-invitation-v1:...`, mit der Adresse, dem öffentlichen Schlüssel der Zentrale und ihrem DNS-Namen mit Port. {copy} (Einladung kopieren) legt sie über das Terminal in die Zwischenablage; bei mehreren offenen Einladungen fragt es, welche. Bring sie zum neuen Host.
2. Auf dem neuen Host, der keine eigene Zentrale hat, fragt {vpnjoin} (Zentrale beitreten) nach der Einladung. Der Text wird an seinem Feld geprüft; ein Text, der keine Einladung von Qatlas Host ist, oder eine abgelaufene wird abgelehnt. In der Frage siehst du jeden Befehl. Dahinter installiert Qatlas Host `wireguard-tools`, falls es fehlt, erzeugt den privaten Schlüssel dieses Hosts und legt ihn nur in `/etc/wireguard/qhost0.conf` ab (nur root, nie angezeigt), schreibt die Schnittstelle `qhost0` mit der Zentrale als einziger Gegenstelle und startet sie jetzt und bei jedem Start. Danach zeigt das Feld **Teilnehmer eines WireGuard-Netzes** mit der Zentrale, der Adresse dieses Hosts und der Antwort, einer Zeile `qhost-vpn-answer-v1:...` mit dem öffentlichen Schlüssel dieses Hosts. {copy} (Antwort kopieren) legt sie in die Zwischenablage, und das Feld zeigt sie immer wieder, wenn du zurückkommst.
3. Auf der Zentrale nimmt {vpnaccept} (Antwort einfügen) die Antwort. Die Frage nennt den Host, der dazugehört, und zeigt die Befehle: der Host wird mit seinem öffentlichen Schlüssel als Gegenstelle zur Schnittstelle und zur Konfiguration hinzugefügt und als Teilnehmer festgehalten. Eine Antwort auf eine abgelaufene, benutzte oder entfernte Einladung wird abgelehnt. Danach erreichen die Hosts des Netzes einander über die Zentrale.

{vpnmemberremove} (Teilnehmer entfernen) fragt, welchen Teilnehmer oder welche offene Einladung es entfernen soll. Ein Teilnehmer wird von der Schnittstelle und aus der Liste genommen, erreicht also die Zentrale und die anderen nicht mehr; seine Konfiguration auf seinem eigenen Host bleibt. Eine offene Einladung wird zurückgezogen, ihre Antwort wird dann abgelehnt. Jede dieser Änderungen lässt sich mit dem Journal (Host, Änderungen) oder `sudo qhost host undo` zurücknehmen.

Ein Teilnehmer hat keine Taste zum Austreten: nimm seinen Beitritt im Journal oder mit `sudo qhost host undo` zurück und entferne den Host auch auf der Zentrale. Das Rezept `wireguard` bleibt installiert.

Dasselbe auf der Kommandozeile: `qhost vpn members invite|accept|list|remove`, `qhost vpn join` und `qhost vpn answer`; siehe `qhost help vpn-hub`. Deine eigenen Handys, Tablets und Notebooks treten als Geräte bei: siehe die Hilfeseite Geräte deines VPN.

## Tailscale

Das Feld sagt in einem Satz, was der Zustand bedeutet und was zu tun ist:

- **verbunden**: Der Host gehört zu seinem Netz. Name, Netz und Adressen werden gezeigt.
- **nicht angemeldet**: Der Client läuft, aber der Host ist keinem Netz beigetreten. Richte ihn unter Software > Rezepte mit einem Auth-Key vom Admin des Netzes ein, oder mit `sudo qhost software configure tailscale --secrets-stdin`. Der Schlüssel wird nie angezeigt oder protokolliert. Für einen eigenen Verwaltungsserver, etwa Headscale, setze zuerst dessen Adresse als Einstellung `login-server`.
- **wartet auf Freigabe**: Der Host hat sich angemeldet, aber der Admin des Netzes muss ihn freigeben.
- **läuft nicht**: Der Hintergrunddienst `tailscaled` läuft nicht.
- **ausgeschaltet**: Der Client wurde mit `tailscale down` ausgeschaltet.
- **startet**: Der Client ist noch nicht verbunden.
- **unbekannter Zustand**: Der Client meldet einen Zustand, den diese Version von Qatlas Host nicht kennt.

Der Auth-Key wird hier nie angezeigt.

## NetBird

Das Rezept `netbird` (`sudo qhost software install netbird`) betreibt den NetBird-Client als Container, als Stack des Deployments, im Netz des Hosts, damit andere Hosts und Geräte ihn direkt erreichen. Die Einstellung `management-url` ist die Adresse des Verwaltungsservers: standardmäßig NetBird Cloud oder dein eigener, nur https. Das Image des Clients ist auf eine Version und ihren Digest festgelegt. Zum Lesen braucht NetBird kein Root: Das Feld sieht die Netzwerkschnittstelle `wt0`, die der Client anlegt, und den Stand von Qatlas Host. Es zeigt:

- **verbunden**: Der Host hat Adressen im NetBird-Netz. Sie werden mit dem Verwaltungsserver gezeigt.
- **nicht verbunden**: Qatlas Host hat den Client eingerichtet, aber der Host hat noch keine Adresse. Vom Host aus sieht Qatlas Host nicht, warum. Meist fehlt der Setup-Key oder wurde abgelehnt, der Verwaltungsserver ist nicht erreichbar oder der Container läuft nicht. Gib den Schlüssel unter Software > Rezepte, oder mit `sudo qhost software configure netbird --secrets-stdin` und `{"setup-key":"..."}` über die Standardeingabe. Das Protokoll des Clients zeigt Deployment > Container.

Der Setup-Key liegt im Tresor und in `secrets.env` des Stacks, das Git nie enthält. Er wird nie angezeigt, protokolliert oder Teil eines Vorschlags.

Ein NetBird, das schon da war, wird so gezeigt, wie es ist, und bleibt unverändert. Das Rezept richtet neben einem verbundenen Client keinen zweiten ein.

Lässt sich ein Zustand einen Moment nicht lesen, behält die Seite die letzten Werte und sagt das.

{menu} und ein Name führen in einen anderen Bereich, {quit} beendet.

Einzelheiten: `qhost help software`.
