---
title: Nicht committete Änderungen
keywords: [Änderungen, nicht committet, committen, geändert, neu, gelöscht]
---
# Nicht committete Änderungen

Die Ansicht listet die Dateien eines Stack-Ordners, die von seinem letzten Commit abweichen, jede als geändert, neu oder gelöscht markiert, mit ihrem Stack, leer bei einer Datei außerhalb der Stacks.

- {enter} zeigt den Diff der markierten Datei. Ohne root wird er nach einer Frage über sudo gelesen. Nichts ändert sich.
- {delete} verwirft die Änderung der markierten Datei, nach einer Frage.
- {commit} committet alle Dateien der Liste, nach einer Frage.
- {search} filtert die Liste. {up} und {down} wählen eine Datei.
- {back} verlässt die Ansicht. {reload} liest die Liste neu.

Im Diff:

- {up}, {down}, {pageup} und {pagedown} blättern.
- {search} durchsucht den Diff. {log.next} und {log.prev} springen zwischen Treffern.
- {log.wrap} bricht lange Zeilen um. {text.numbers} zeigt Zeilennummern.
- {back} führt zur Liste zurück. In der Frage zum Diff liest {yes} ihn und {no} bricht ab.

Eine gekürzte Liste lässt sich hier nicht committen.

Details: `qhost help sources`, `man qhost-source-changes`.
