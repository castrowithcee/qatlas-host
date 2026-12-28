---
title: Änderung mit sudo
keywords: [sudo, Änderung, Befehl, Bestätigung, Journal, rückgängig]
---
# Änderung mit sudo

Diese Frage kommt vor jeder Änderung am Host, die du startest. Die einzige Ausnahme ist die automatische Reaktion unter Sicherheit > Auffälligkeiten, die ohne Rückfrage handelt, solange du sie eingeschaltet hast. Sie zeigt einen Satz dazu, was sich ändert, ob die Änderung ins Journal geht und sich rückgängig machen lässt, und die genauen Befehle, die mit root-Rechten laufen. Nichts läuft ohne deine Bestätigung.

- {yes} übergibt das Terminal an sudo, das selbst nach deinem Passwort fragt. Der Befehl prüft dann jede Regel erneut.
- {no} bricht ab. Alles, was die Änderung gebraucht hätte, etwa ein getipptes Passwort, wird gelöscht.
- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern in einer langen Frage, die den Arbeitsbereich statt eines Dialogs füllt.

Rot markiert ein Risiko für root, ein Systemkonto oder eine Systemgruppe und ein Löschen.

Mehrere Befehle laufen nacheinander. Sind es mehr, als hineinpassen, sagt die Frage, wie viele noch folgen. Das Ergebnis folgt in einem eigenen Dialog.

Details: `qhost help host-tui`
