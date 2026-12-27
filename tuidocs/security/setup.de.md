---
title: Ersteinrichtung
keywords: [Ersteinrichtung, Einrichtung, Administrator, SSH-Schlüssel, Passwort, root, sperren, härten, Port, Test, Anmeldung, sudo qhost setup, Firewall, ufw, Updates, fail2ban, Bereiche, überspringen]
---
# Ersteinrichtung

Sichert einen neuen Host direkt nach der Installation, Schritt für Schritt. `sudo qhost setup` öffnet die Oberfläche auf dieser Seite, an jeder anderen Stelle sagt die Seite nur, wie man sie startet. Die Seite listet die Schritte mit dem, was erledigt ist, und darunter den nächsten Schritt in wenigen Sätzen. Jeder Schritt liest den Host vorher neu, ein erledigter Schritt erscheint deshalb als erledigt, und angeboten wird nur, was fehlt. Auf einem schon eingerichteten Host erscheinen alle Schritte als erledigt, und nichts ändert sich.

{enter} führt den nächsten Schritt aus, {skip} lässt einen optionalen für später aus, {fsfile} nimmt stattdessen eine Einrichtungsdatei (siehe Einrichtung aus einer Datei). Jede Änderung fragt vorher mit einem Satz und den genauen Befehlen, läuft als Aktion von `qhost host apply` und kommt ins Journal. Ein Passwort oder Schlüssel steht nie in einer Befehlszeile, einem Log oder dem Journal.

1. **Administrator:** Das Formular fragt nach Name, Passwort und SSH-Schlüsseln. Füge Schlüssel ein oder hake die Schlüssel an, die für root hinterlegt sind, oft vom Anbieter. Lässt du beide Passwortfelder leer, erzeugt Qatlas Host ein zufälliges Passwort, das die Rückfrage nur dieses eine Mal zeigt. Qatlas Host legt den Benutzer an (`user.create`), macht ihn zum Administrator mit sudo (`user.set-admin`) und hinterlegt die Schlüssel (`user.add-key`). Bei der ersten Anmeldung muss der Administrator ein neues Passwort wählen.
2. **Test:** Melde dich aus einem neuen Terminal mit deinem Schlüssel als Administrator an. Qatlas Host wartet auf diese Anmeldung und geht erst dann weiter. Der Rest läuft in dieser neuen Anmeldung: Führe dort `sudo qhost setup` aus. Die Sitzung von root wird nicht mehr gebraucht.
3. **Nur Schlüssel:** SSH lässt nur noch Anmeldungen mit Schlüssel zu, kein Passwort und keine Anmeldung als root (`ssh.harden`). Offene Sitzungen bleiben offen.
4. **root:** Das Passwort von root wird gesperrt (`user.lock root`). Nur das Passwort: Cron-Jobs von root und sudo funktionieren weiter. Qatlas Host lehnt ab, solange es keinen anderen Administrator mit Schlüssel und Passwort gibt.
5. **Port (optional):** Sind die Schritte oben erledigt, bietet {enter} an, SSH auf einen anderen Port zu legen, mit einem zufälligen freien Port als Vorschlag. Qatlas Host gibt ihn in ufw frei, wo es die Firewall führt, und lässt SSH 10 Minuten lang auf beiden Ports lauschen. Öffne eine neue SSH-Verbindung über den neuen Port und führe dort `sudo qhost setup` aus: {enter} bestätigt die Änderung aus dieser Anmeldung und lässt SSH danach nur noch auf dem neuen Port lauschen. Gib den neuen Port auch beim Anbieter frei.

## Die Grundlagen danach

Sind die Schritte oben erledigt, geht die Einrichtung mit weiteren Grundlagen weiter, ein Schritt je Bildschirm. Jeder zeigt, was Qatlas Host empfiehlt und warum, läuft erst nach deiner Antwort und lässt sich mit {skip} für später auslassen. Ein Schritt, der schon erledigt ist oder auf diesem Host nicht zutrifft, erscheint so und wird nicht angeboten. Was du auslässt, bleibt auf der Liste am Ende.

6. **Firewall:** ufw wird eingeschaltet (`firewall.enable`), der Port von SSH zuerst geöffnet, jede andere eingehende Verbindung blockiert und ufw beim Hochfahren gestartet. Wo Docker läuft, bietet die Einrichtung danach die Firewall für Container an (`firewall.containers`). Sie öffnet die Ports, die Docker jetzt veröffentlicht, in ufw, damit nichts ausfällt. Ein Host ohne Docker, mit einem anderen Firewall-Backend von Docker oder ohne den Deploy-Dienst hat nichts einzuschalten, der Schritt entfällt. Die Änderung wird nach 10 Minuten zurückgenommen, wenn du sie nicht bestätigst: Öffne eine neue SSH-Verbindung, führe dort `sudo qhost setup` aus und bestätige. Führt eine andere Firewall (nftables, iptables, firewalld, Plesk), übernimmt Qatlas Host sie nicht: Die Zeile nennt sie, und Sicherheit > Firewall zeigt, was sie durchlässt. Auf einem Host ohne apt trifft der Schritt nicht zu.
7. **Aus einem Backup wiederherstellen:** nur auf einem Server ohne verbundenes Backup-Ziel angeboten. {enter} führt zu Backups > Host wiederherstellen, das einen alten Server auf diesen zurückholt. Auf einem neuen Server lass es mit {skip} aus.
8. **Automatische Sicherheitsupdates:** nur Sicherheitsupdates, kein Neustart, zur Zeit des Zeitplans (`updates.auto-setup`). Qatlas Host installiert dafür das Systempaket, falls es fehlt. Unter Host > Updates änderst du das später.
9. **fail2ban:** sperrt Adressen, die immer wieder falsche Anmeldungen versuchen (`recipe.install fail2ban`, Standardwerte des Rezepts). Der Schritt entfällt, wo fail2ban oder CrowdSec schon läuft, und ohne apt. Die Einstellungen stehen unter Software.
10. **Bereiche von Qatlas Host:** Hake die Bereiche an, die dieser Host nutzt, Deployment und Leitstelle. Ausblenden entfernt und stoppt nichts. Deployment auf einem Host ohne Deploy-Dienst einzublenden führt mit dessen Einrichtung weiter. Die Wahl ist die von `qhost area`.

Eine nicht abgeschlossene Änderung am Port oder an der Firewall lässt sich nicht bestätigen. Die Seite zeigt dann, wann der Host sie zurücknimmt, und dass es unter Host > Änderungen früher geht.

Die Einrichtung endet mit der Liste dessen, was noch offen ist und wo du es erledigst, und verweist auf regelmäßige Backups (Backups) und das VPN (Netzwerk > VPN), die nicht Teil davon sind.

Details: `qhost help host-admin`, `qhost setup --help`.
