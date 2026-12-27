---
title: SSH
keywords: [SSH, härten, Schlüssel, Passwort, root, Anmeldung, bestätigen, Frist, Port, Firewall, Anbieter, VPN]
---
# SSH

Wie sich Menschen an diesem Host anmelden dürfen, der Knopf, der nur noch SSH-Schlüssel zulässt, und der Port, auf dem SSH lauscht.

Die Seite zeigt die vier Einstellungen, die der SSH-Server jetzt benutzt, so wie `sshd -T` sie meldet: Anmeldung mit Passwort, Anmeldung mit getippter Antwort (keyboard-interactive), Anmeldung als root und Anmeldung mit Schlüssel. Zum Lesen ist root nötig. Läuft die Oberfläche nicht als root, fragt {reload} nach dem sudo-Passwort und liest sie.

- {edit} härtet SSH: nur Schlüssel, kein Passwort, keine Anmeldung als root. Es fragt vorher und zeigt die genauen Befehle. {yes} übergibt das Terminal an `sudo qhost host apply --revert-after 10m`.
- {reload} liest die Einstellungen neu.

Qatlas Host schreibt eine Datei, `/etc/ssh/sshd_config.d/00-qhost-hardening.conf`, prüft die Konfiguration mit `sshd -t` und `sshd -T` und sagt SSH, sie neu zu lesen. Offene Sitzungen bleiben offen. Qatlas Host lehnt ab, wenn die Hauptkonfiguration von SSH diesen Ordner nicht einliest, und wenn du, der die Änderung ausführt, keinen SSH-Schlüssel hinterlegt hast: Niemand könnte sich dann noch mit Passwort anmelden.

Ein falsches Setup könnte alle aussperren, deshalb wird die Änderung nach 10 Minuten zurückgenommen, wenn du sie nicht bestätigst. Melde dich mit deinem Schlüssel aus einem anderen Terminal neu an, in einer Anmeldung, die nach der Änderung begann, und führe `sudo qhost host confirm <journal-id>` aus. Die Übersicht listet die Änderung unter „Wartet auf deine Bestätigung“ mit der Restzeit. Auch die Seite System > Änderungen kann sie jederzeit rückgängig machen.

## Port ändern

Ein anderer Port als 22 hält Bots fern, die nur den Standardport probieren. {new} öffnet das Formular mit einem zufälligen freien Port zwischen 10000 und 32767, der kein bekannter Port ist. Die Seite zeigt, wo SSH jetzt lauscht. Die Seite führt durch die Schritte, jeder wird vorher mit den genauen Befehlen erfragt:

1. {yes} im Formular lässt Qatlas Host den neuen Port in der Firewall freigeben (`firewall.open`, nur wo ufw die Firewall führt) und dann SSH auf dem alten und dem neuen Port lauschen lassen (`ssh.port`). Es schreibt `/etc/ssh/sshd_config.d/00-qhost-port.conf`, auf einem Host, auf dem `ssh.socket` SSH startet, auch `/etc/systemd/system/ssh.socket.d/qhost-port.conf`, prüft die Konfiguration mit `sshd -t` und lädt SSH neu. Offene Sitzungen bleiben offen. Die Änderung wird nach 10 Minuten zurückgenommen, wenn du sie nicht bestätigst.
2. Die Seite zeigt danach die Restzeit und den genauen Befehl. Öffne eine neue SSH-Verbindung über den neuen Port, zum Beispiel `ssh -p <Port> <Benutzer>@<Host>`, und bestätige dort mit `sudo qhost host confirm <Journal-ID>`, oder öffne dort Qatlas Host und drücke {new} („Portwechsel bestätigen“). Nur eine Anmeldung über den neuen Port bestätigt, und erst dann ist sicher, dass der Port erreichbar ist. Eine nicht abgeschlossene Änderung lässt sich nicht bestätigen: Die Seite zeigt dann, wann sie zurückgenommen wird, und {new} führt ins Journal unter Host > Änderungen.
3. Ist die Änderung bestätigt und läuft diese Instanz von Qatlas Host in einer Anmeldung über den neuen Port, bietet {new} „Portwechsel abschließen“ an: SSH lauscht danach nur noch auf dem neuen Port (`ssh.port-finish`), und wo ufw die Firewall führt, schließt Qatlas Host den alten Port (`firewall.close`). Qatlas Host bietet den Schritt nie früher an, und die Aktionen lehnen ihn ebenfalls ab.

Die beiden Firewall-Schritte liegen außerhalb der 10 Minuten, weil der Helfer, der eine Änderung zurücknimmt, ufw nicht ändern kann. Wird die Änderung zurückgenommen, bleibt die Regel für den neuen Port: Schließe sie auf der Seite Firewall.

Eine Firewall deines Anbieters, etwa in seinem Webpanel, liegt außerhalb dieses Hosts: Qatlas Host kann sie weder sehen noch ändern. Gib den neuen Port auch dort frei, bevor du dich darüber anmeldest, und schließe den alten Port dort danach. Wo Qatlas Host die Firewall nicht führt (es führt nur ufw), sagt die Seite es, und du öffnest und schließt die Ports in dieser Firewall selbst.

## SSH von außen schließen

SSH ist für alle offen, bis du es schließt, und nichts hier schließt es von selbst. Auf einem Host, der Zentrale oder Teilnehmer deines eigenen VPN ist, ufw oder firewalld die Firewall führt und SSH auf einem Port lauscht, zeigt die Seite den Abschnitt „SSH von außen“: offen für alle, nur über das VPN oder geschlossen und wartend auf Bestätigung. {sshvpn} („SSH nur über VPN“) fragt vorher und zeigt die genauen Befehle. Qatlas Host legt dann eine Firewall-Regel an, die nur dem Netz deines VPN den SSH-Port öffnet, und entfernt die Regel, die alle hineinlässt. Offene Anmeldungen bleiben offen.

Fällt das VPN aus, kann sich niemand mehr über das Netzwerk anmelden: Nur die Konsole deines Anbieters bringt dich dann wieder hinein. Deshalb wird die Änderung nach 10 Minuten zurückgenommen, wenn du sie nicht bestätigst. Öffne eine neue SSH-Anmeldung über das VPN, eine, die nach der Änderung begann, und führe dort `sudo qhost host confirm <Journal-ID>` aus, oder bestätige in der Übersicht dieser Anmeldung. Eine Anmeldung von außerhalb des VPN kann nicht bestätigen. Die Seite zeigt die Restzeit. Ein nicht abgeschlossenes Schließen lässt sich nicht bestätigen: Die Seite zeigt dann, wann es zurückgenommen wird, und im Journal unter Host > Änderungen geht das früher.

Ist SSH geschlossen, auch solange das Schließen noch wartet, öffnet {sshvpn} („SSH für alle öffnen“) SSH jederzeit wieder für alle, ohne Frist und ohne Bestätigung. Die Firewall deines Anbieters liegt außerhalb dieses Hosts: Blockiert sie SSH, ändert nichts hier daran etwas.

Details: `qhost help host-tui`, `qhost help host-admin`.
