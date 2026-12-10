---
title: Backup-Ziele
keywords: [Backups, Sicherung, restic, borg, Ziel, Schlüssel, SFTP, S3, REST-Server, Storage Box, Ordner, prüfen, entfernen]
---
# Backup-Ziele

Die erste Seite von Backups. Sie listet die Ziele, an die die Backups gehen, je mit restic oder borg: ein Ordner auf diesem Host oder einer zusätzlichen Platte, ein SFTP-Server wie eine Storage Box, ein S3-Bucket oder ein restic-REST-Server. Jede Zeile zeigt Name, Art, Werkzeug, das Repository ohne Zugangsdaten und wie sich dieser Host anmeldet.

Die Liste ist die Datei `/etc/qhost/backup.json` und enthält kein Geheimnis. Der Schlüssel der Backups und der Zugang zu einem Ziel liegen auf diesem Host mit systemd-creds verschlüsselt unter `/etc/credstore.encrypted` und nie im Klartext. Lesen darf root oder die Gruppe qhost, jede Änderung läuft mit sudo. Das Werkzeug jedes Ziels muss installiert sein: `sudo qhost software install restic --confirm`, oder `borg` statt `restic`.

- {new} richtet ein Ziel in drei Schritten ein, der Schlüssel erscheint einmal. Siehe „Backup-Ziel einrichten“.
- {bkcheck} prüft das markierte Ziel als root: den freien Platz eines Ordners oder SFTP-Servers und ob sich das Repository mit seinem Schlüssel öffnen lässt. Die Ausgabe erscheint während des Laufs, ihre letzten Zeilen im Ergebnis.
- {bkshowkey} zeigt den Schlüssel des markierten Ziels erneut. sudo fragt nach deinem Passwort, dann bleibt der Schlüssel auf dem Bildschirm, bis du die Meldung schließt. Journal und Aktionsprotokoll halten nur fest, dass er angezeigt wurde.
- {delete} entfernt das markierte Ziel von diesem Host: Sein verschlüsselter Schlüssel und Zugang werden gelöscht. Das Repository am Ziel bleibt mit seinen Backups erhalten, öffnen lässt es sich danach nur mit dem Schlüssel, den du gesichert hast.
- {reload} liest die Liste neu.

Backups eines Stacks vor einem Update sind eine Einstellung von Deployment und kein Ziel hier.

Details: `qhost help host-admin`, `qhost backup target --help`.
