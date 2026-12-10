---
title: Geräte deines VPN
keywords: [Netzwerk, VPN, WireGuard, Gerät, Handy, QR-Code, Schlüssel, öffentlicher Schlüssel, Internet, DNS, NAT, Konfiguration]
---
# Geräte deines VPN

Ein Gerät ist dein eigenes Handy, Tablet oder Notebook. Es tritt dem Netz über die WireGuard-App des Geräts bei und erreicht die Hosts des Netzes über die Zentrale. Es ist ein Teilnehmer der Zentrale: Das Feld **Teilnehmer** listet es als Gerät mit seinem Netz (nur das VPN oder mit Internet) und seinem letzten Kontakt, und {vpnmemberremove} (Teilnehmer entfernen) entfernt es wie jeden Teilnehmer.

{vpndevice} (Gerät hinzufügen) öffnet das Formular. Es fragt nach einem Namen wie `phone-anna`, dem Weg des Schlüssels und dem Netz des Geräts. Jede falsche Eingabe wird an ihrem Feld abgelehnt.

- **Schlüssel.** Standardmäßig erzeugt qhost das Schlüsselpaar des Geräts. Nach der Rückfrage erzeugt `wg genkey` als root den privaten Schlüssel, und qhost trägt den öffentlichen Schlüssel als Gegenstelle in der Zentrale ein. Danach zeigt eine Ansicht die Konfiguration des Geräts einmal als QR-Code zum Scannen mit der WireGuard-App und als Text zum Importieren. qhost vergisst den privaten Schlüssel, wenn du die Ansicht schließt: Er steht in keiner Datei, keinem Journal, keinem Log und keinem Zustand von qhost, und die Ansicht sagt das. {yes} (als Datei speichern) fragt nach einem Pfad und schreibt die Konfiguration in eine neue Datei, die nur du lesen kannst. qhost schreibt nie über eine bestehende Datei oder einen Link, und ein falscher Pfad bringt dich zur Konfiguration zurück. Lösche die Datei, sobald das Gerät die Konfiguration hat. Geht die Konfiguration verloren, entferne das Gerät und füge es neu hinzu. Oder wähle, dass die App den Schlüssel erzeugt hat, und füge ihren öffentlichen Schlüssel ein (44 Zeichen, die auf `=` enden): Die Ansicht zeigt dann die Konfiguration ohne privaten Schlüssel, die du in den Tunnel der App einträgst.
- **Netz.** Standardmäßig schickt das Gerät nur den Verkehr für das VPN-Netz über die Zentrale. Mit Internet schickt es seinen gesamten Verkehr über die Zentrale, und du gibst die IP-Adresse des DNS-Servers an, den das Gerät fragt. Die Rückfrage sagt dann, dass dieser Host den Internetverkehr des Geräts weiterleitet und seine Adressen übersetzt (NAT), sodass es mit der Adresse dieses Hosts im Internet erscheint. Das erste solche Gerät fügt eine ufw-Routenregel und NAT-Zeilen zu `/etc/wireguard/qhost0.conf` hinzu, das letzte entfernte nimmt sie wieder weg.

Jede Änderung lässt sich mit dem Journal (Host, Änderungen) oder `sudo qhost host undo` zurücknehmen, nur der private Schlüssel eines Geräts steht nie im Journal. Dasselbe auf der Kommandozeile: `qhost vpn devices add|remove`, siehe `qhost help vpn-hub`.
