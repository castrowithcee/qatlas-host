---
title: Einstellungen eines Stacks entfernen
keywords: [Einstellungen, entfernen]
---
# Einstellungen eines Stacks entfernen

Diese Frage klärt, ob alle Einstellungen des Stacks entfernt werden: Update-Regeln, Backup, Compose-Dateien und Prüfung. Danach wird der Stack ausgerollt, aber nie aktualisiert. Von hier lässt sich das nicht rückgängig machen.

- {yes} entfernt die Einstellungen mit einem Commit, der die Einstellungsdatei im Stack-Ordner löscht und pusht, wo der Ordner ein Remote hat.
- {no} bricht ab und ändert nichts. {enter} tut dasselbe, weil Abbrechen die Vorgabe ist.

Ein Stack ohne Einstellungen bekommt stattdessen eine Meldung. Er ist schon nur ausgerollt, und nichts wird entfernt.

Details: `qhost help stack-settings`, `man qhost-stack-settings`.
