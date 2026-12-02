---
title: Backup einspielen
keywords: [Backup, Daten]
---
# Backup wiederherstellen

{restore} öffnet eine Liste der Backups des Stacks mit ihrer Erstellzeit und Größe. Das neueste Backup und unvollständige werden nicht angeboten. Die Wahl eines Backups öffnet die Frage dazu.

- {yes} stoppt den Stack, überschreibt seine aktuellen Daten mit dem Backup und startet den Stack wieder. Das lässt sich nicht rückgängig machen.
- {no} oder {enter} bricht ab und ändert nichts.
- In der Liste wählt {enter}, {back} verlässt sie ohne Änderung.

Ohne ein älteres Backup sagt eine Meldung das.

Details: `qhost help backups`, `man qhost-stack-backup-restore`.
