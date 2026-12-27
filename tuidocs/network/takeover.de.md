---
title: Auf diesem Host gefundene VPNs
keywords: [Netzwerk, VPN, WireGuard, übernehmen, gefunden, erkennen, Zentrale, Teilnehmer, Gegenstelle, letzter Kontakt, Headscale, NetBird, Tailscale, sudo, privater Schlüssel]
---
# Auf diesem Host gefundene VPNs

Der Reiter VPN sucht VPNs, die Qatlas Host nicht führt, und listet sie im Feld **Auf diesem Host gefunden**. Das Ansehen ändert nichts, und ein privater Schlüssel wird nie gelesen, angezeigt oder protokolliert. NetBird und Tailscale haben eigene Felder; das Feld hier ergänzt Headscale, das Qatlas Host nur anzeigt.

Zu jedem WireGuard zeigt es die Schnittstelle, ob sie oben ist, ihre Rolle (Zentrale, Teilnehmer oder anderes), den Port, die Adressen und jede Gegenstelle mit öffentlichem Schlüssel, erlaubten Adressen, Endpunkt und letztem Kontakt. Die Konfigurationen in `/etc/wireguard/` und die Gegenstellen kann nur root lesen: Ohne root zeigt das Feld die Schnittstellen mit ihren Adressen und sagt, dass sudo mehr zeigt. Starte Qatlas Host dann mit `sudo`.

Unter jedem WireGuard steht, ob Qatlas Host es übernehmen kann, oder warum nicht. Es passt ins Modell von Qatlas Host, wenn es eine Zentrale auf der ersten Adresse eines privaten IPv4-Netzes mit Gegenstellen aus Einzeladressen ist, oder ein Teilnehmer, dessen einzige Gegenstelle die Zentrale unter einem DNS-Namen ist. Ein Host mit einer Zentrale oder Mitgliedschaft von Qatlas Host übernimmt nichts.

{vpntakeover} (WireGuard übernehmen) fragt danach. Ein Teilnehmer wird sofort abgefragt. Bei einer Zentrale und wo mehrere passen, fragt ein Formular, welches es ist und unter welchem DNS-Namen die Teilnehmer die Zentrale erreichen (für eine Zentrale Pflicht, er muss auf diesen Host zeigen, ein Teilnehmer braucht keinen); jede falsche Eingabe wird an ihrem Feld abgelehnt. Die Rückfrage zeigt jeden Befehl, und erst `y` führt ihn mit sudo aus.

Die Konfiguration behält Schlüssel, Adresse, Port und Gegenstellen und zieht nach `/etc/wireguard/qhost0.conf` um. Der alte Dienst stoppt und `wg-quick@qhost0` startet, das VPN ist also kurz unterbrochen. Eine Zentrale bekommt Weiterleitung, die Firewall-Regel im Netz und den offenen Port wie eine neue Zentrale, und ihre Gegenstellen werden Teilnehmer, benannt nach ihrer Adresse. Ein Teilnehmer zeigt danach **Teilnehmer eines WireGuard-Netzes** ohne Antwort: Er hat keine Einladung, und die Zentrale kennt ihn schon. Das Journal (Host, Änderungen) oder `sudo qhost host undo` bringt den alten Namen und Dienst zurück.

Dasselbe auf der Kommandozeile: `qhost vpn detect` und `sudo qhost vpn take-over`; siehe `qhost help vpn-hub`.
