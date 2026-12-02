---
title: Verlauf eines Stack-Ordners
keywords: [Commits, Autor]
---
# Historie eines Stack-Ordners

Die Ansicht listet die neuesten Commits eines Stack-Ordners, neueste zuerst, mit Datum, Autor und Betreff. Eine gekürzte Liste sagt das.

- {enter} zeigt die Dateien des markierten Commits, jede als neu, geändert oder gelöscht markiert.
- {showcommit} zeigt den Diff des Commits gegen seinen ersten Elternteil, aus der Liste oder aus seinen Dateien. Ohne root wird er nach einer Frage über sudo gelesen. Nichts ändert sich.
- {search} filtert die Liste. {up} und {down} wählen einen Commit oder eine Datei.
- {back} geht einen Schritt zurück: vom Diff zu den Dateien, von den Dateien zur Liste, von der Liste zur Ordnerzeile oder zum Dateibrowser. {reload} liest die Historie neu.

Im Diff:

- {up}, {down}, {pageup} und {pagedown} blättern.
- {search} durchsucht den Diff. {log.next} und {log.prev} springen zwischen Treffern.
- {log.wrap} bricht lange Zeilen um. {text.numbers} zeigt Zeilennummern.

In der Frage zum Diff liest {yes} ihn und {no} bricht ab.

Details: `qhost help sources`, `man qhost-source-log`.
