---
title: Backups
keywords: [Backups, Sicherung, restic, borg, Ziel, regelmäßiges Backup, Timer, Stände, Aufbewahrung, Wiederherstellen, Schlüssel]
---
# Backups

Der Hauptpunkt für die Backups des Hosts. Er hat zwei Seiten, als Reiter unter dem Hauptpunkt:

- **Ziele** listet, wohin die Backups gehen, je mit restic oder borg: ein Ordner, ein SFTP-Server, ein S3-Bucket oder ein restic-REST-Server. Siehe „Backup-Ziele“.
- **Regelmäßiges Backup** schaltet das Backup des Hosts auf ein Ziel ein und zeigt seinen letzten Lauf und seine Stände. Siehe „Regelmäßiges Backup“.

Das Werkzeug jedes Ziels muss installiert sein: `sudo qhost software install restic --confirm`, oder `borg` statt `restic`. Backups eines Stacks vor einem Update sind eine Einstellung von Deployment und gehören nicht zu diesen Seiten.

Details: `qhost help host-admin`, `qhost backup --help`.
