---
title: Backups
keywords: [Backups, Host, ausschalten, einschalten, Rollback, automatisch]
---
# Backups

Dieser Reiter zeigt den Schalter des Hosts für die automatischen Backups: an, aus oder Datei nicht nutzbar. An heißt: Vor einem Lauf, der einen Stack ändert, werden seine Daten gesichert. Aus stoppt das für alle Stacks auf diesem Host. Dann sichert kein Lauf vorher Daten, und ein Rollback stellt nur den Commit wieder her. Ein selbst erstelltes Backup und eine Wiederherstellung gehen weiter. Ein Stack kann seine Backups auch im Formular Backup selbst ausschalten.

- {edit} fragt, ob die Backups des Hosts ausgeschaltet werden sollen, oder wieder eingeschaltet, wenn sie aus sind. Die Frage nennt, was dann nicht mehr geschieht. {yes} bestätigt, {no} bricht ab. Eine Änderung braucht root, deshalb folgt eine weitere Frage, wenn du nicht root bist.
- Eine Änderung gilt ohne Neustart der Deploy-Dienste, die den Schalter jedes Mal frisch lesen.
- Eine Datei, die nicht nutzbar ist, wird als Problem gezeigt und bleibt, wie sie ist. Die Taste wird dann nicht angeboten. Behebe die Datei oder lege sie beiseite.

{reload} liest den Schalter neu.
