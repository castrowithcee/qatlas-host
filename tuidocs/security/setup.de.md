---
title: Ersteinrichtung
keywords: [Ersteinrichtung, Einrichtung, Administrator, SSH-Schlüssel, Passwort, root, sperren, härten, Port, Test, Anmeldung, sudo qhost setup]
---
# Ersteinrichtung

Sichert einen neuen Host direkt nach der Installation, Schritt für Schritt. `sudo qhost setup` öffnet die Oberfläche auf dieser Seite, an jeder anderen Stelle sagt die Seite nur, wie man sie startet. Die Seite listet die Schritte mit dem, was erledigt ist, und darunter den nächsten Schritt in wenigen Sätzen. Jeder Schritt liest den Host vorher neu, ein erledigter Schritt erscheint deshalb als erledigt, und angeboten wird nur, was fehlt. Auf einem schon eingerichteten Host erscheinen alle Schritte als erledigt, und nichts ändert sich.

{enter} führt den nächsten Schritt aus. Jede Änderung fragt vorher mit einem Satz und den genauen Befehlen, läuft als Aktion von `qhost host apply` und kommt ins Journal. Ein Passwort oder Schlüssel steht nie in einer Befehlszeile, einem Log oder dem Journal.

1. **Administrator:** Das Formular fragt nach Name, Passwort und SSH-Schlüsseln. Füge Schlüssel ein oder hake die Schlüssel an, die für root hinterlegt sind, oft vom Anbieter. Lässt du beide Passwortfelder leer, erzeugt qhost ein zufälliges Passwort, das die Rückfrage nur dieses eine Mal zeigt. qhost legt den Benutzer an (`user.create`), macht ihn zum Administrator mit sudo (`user.set-admin`) und hinterlegt die Schlüssel (`user.add-key`). Bei der ersten Anmeldung muss der Administrator ein neues Passwort wählen.
2. **Test:** Melde dich aus einem neuen Terminal mit deinem Schlüssel als Administrator an. qhost wartet auf diese Anmeldung und geht erst dann weiter. Der Rest läuft in dieser neuen Anmeldung: Führe dort `sudo qhost setup` aus. Die Sitzung von root wird nicht mehr gebraucht.
3. **Nur Schlüssel:** SSH lässt nur noch Anmeldungen mit Schlüssel zu, kein Passwort und keine Anmeldung als root (`ssh.harden`). Offene Sitzungen bleiben offen.
4. **root:** Das Passwort von root wird gesperrt (`user.lock root`). Nur das Passwort: Cron-Jobs von root und sudo funktionieren weiter. qhost lehnt ab, solange es keinen anderen Administrator mit Schlüssel und Passwort gibt.
5. **Port (optional):** Sind die Schritte oben erledigt, bietet {enter} an, SSH auf einen anderen Port zu legen, mit einem zufälligen freien Port als Vorschlag. qhost gibt ihn in ufw frei, wo es die Firewall führt, und lässt SSH 10 Minuten lang auf beiden Ports lauschen. Öffne eine neue SSH-Verbindung über den neuen Port und führe dort `sudo qhost setup` aus: {enter} bestätigt die Änderung aus dieser Anmeldung und lässt SSH danach nur noch auf dem neuen Port lauschen. Gib den neuen Port auch beim Anbieter frei.

Details: `qhost help host-admin`, `qhost setup --help`.
