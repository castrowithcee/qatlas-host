---
title: Backups
keywords: [Backups, Sicherung, restic, Ziel, regelmäßiges Backup, Timer, Stände, Aufbewahrung, Wiederherstellen, Schlüssel]
---
# Backups

Der Hauptpunkt für die Backups des Hosts. Er hat zwei Seiten, als Reiter unter dem Hauptpunkt:

- **Ziele** listet, wohin die Backups mit restic gehen: ein Ordner, ein SFTP-Server, ein S3-Bucket oder ein restic-REST-Server. Siehe „Backup-Ziele“.
- **Regelmäßiges Backup** schaltet das Backup des Hosts auf ein Ziel ein und zeigt seinen letzten Lauf und seine Stände. Siehe „Regelmäßiges Backup“.

restic muss installiert sein: `sudo qhost software install restic --confirm`. Backups eines Stacks vor einem Update sind eine Einstellung von Deployment und gehören nicht zu diesen Seiten.

Details: `qhost help host-admin`, `qhost backup --help`.
