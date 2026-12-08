---
title: Sicherheit
keywords: [Sicherheit, SSH, härten, Schlüssel, Passwort, root, Anmeldung, bestätigen, Frist]
---
# Sicherheit

Der Hauptpunkt für das, was den Host nach außen schützt. Seine erste Seite ist SSH: wie sich Menschen an diesem Host anmelden dürfen, und der Knopf, der nur noch SSH-Schlüssel zulässt.

Die Seite zeigt die vier Einstellungen, die der SSH-Server jetzt benutzt, so wie `sshd -T` sie meldet: Anmeldung mit Passwort, Anmeldung mit getippter Antwort (keyboard-interactive), Anmeldung als root und Anmeldung mit Schlüssel. Zum Lesen ist root nötig. Läuft die Oberfläche nicht als root, fragt {reload} nach dem sudo-Passwort und liest sie.

- {edit} härtet SSH: nur Schlüssel, kein Passwort, keine Anmeldung als root. Es fragt vorher und zeigt die genauen Befehle. {yes} übergibt das Terminal an `sudo qhost host apply --revert-after 10m`.
- {reload} liest die Einstellungen neu.

qhost schreibt eine Datei, `/etc/ssh/sshd_config.d/00-qhost-hardening.conf`, prüft die Konfiguration mit `sshd -t` und `sshd -T` und sagt SSH, sie neu zu lesen. Offene Sitzungen bleiben offen. qhost lehnt ab, wenn die Hauptkonfiguration von SSH diesen Ordner nicht einliest, und wenn du, der die Änderung ausführt, keinen SSH-Schlüssel hinterlegt hast: Niemand könnte sich dann noch mit Passwort anmelden.

Ein falsches Setup könnte alle aussperren, deshalb wird die Änderung nach 10 Minuten zurückgenommen, wenn du sie nicht bestätigst. Melde dich mit deinem Schlüssel aus einem anderen Terminal neu an, in einer Anmeldung, die nach der Änderung begann, und führe `sudo qhost host confirm <journal-id>` aus. Die Übersicht listet die Änderung unter „Wartet auf deine Bestätigung“ mit der Restzeit. Auch die Seite System > Änderungen kann sie jederzeit rückgängig machen.

Details: `qhost help host-tui`, `qhost help host-admin`.
