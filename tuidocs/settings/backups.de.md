---
title: Backups
keywords: [Backups, Host, einschalten, Rollback, automatisch]
---
# Backups

Dieser Reiter zeigt den Schalter des Hosts für die automatischen Backups: an, aus oder Datei nicht nutzbar.

- {edit} fragt, ob die Backups des Hosts ausgeschaltet werden sollen, oder wieder eingeschaltet, wenn sie aus sind. Die Frage nennt, was dann nicht mehr geschieht. {yes} bestätigt, {no} bricht ab. Eine Änderung braucht root, deshalb folgt eine weitere Frage, wenn du nicht root bist.
- {reload} liest den Schalter neu.

Sind die Backups des Hosts an, kann ein Stack seine eigenen im Formular Backup ausschalten.
Aus stoppt das Backup vor einem Lauf für alle Stacks auf diesem Host, und ein Rollback stellt dann nur den Commit wieder her. Ein selbst erstelltes Backup und eine Wiederherstellung gehen weiter.
Eine Datei, die nicht nutzbar ist, wird als Problem gezeigt und bleibt, wie sie ist. {edit} wird dann nicht angeboten. Behebe die Datei oder lege sie beiseite.

Details: `qhost help backups`, `man qhost-stack-backup-host`.
