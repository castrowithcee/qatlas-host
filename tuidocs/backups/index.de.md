---
title: Backups
keywords: [Backups, Sicherung, restic, borg, Ziel, regelmäßiges Backup, Timer, Stände, Aufbewahrung, Wiederherstellen, verlorener Server, Schlüssel]
---
# Backups

Der Hauptpunkt für die Backups des Hosts. Er hat drei Seiten, als Reiter unter dem Hauptpunkt:

- **Ziele** listet, wohin die Backups gehen, je mit restic oder borg: ein Ordner, ein SFTP-Server, ein S3-Bucket oder ein restic-REST-Server. Siehe „Backup-Ziele“.
- **Regelmäßiges Backup** schaltet das Backup des Hosts auf ein Ziel ein und zeigt seinen letzten Lauf und seine Stände. Siehe „Regelmäßiges Backup“.
- **Host wiederherstellen** holt Schritt für Schritt alles, was passt, von einem alten Server auf diesen zurück. Siehe „Host wiederherstellen“.

Das Werkzeug jedes Ziels muss installiert sein: `sudo qhost software install restic --confirm`, oder `borg` statt `restic`. Backups eines Stacks vor einem Update sind eine Einstellung von Deployment und gehören nicht zu diesen Seiten.

Details: `qhost help host-admin`, `qhost backup --help`.
