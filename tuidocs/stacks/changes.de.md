---
title: Nicht committete Änderungen
keywords: [Änderungen, nicht committet, committen, geändert, neu, gelöscht]
---
# Nicht committete Änderungen

Die Ansicht listet die Dateien eines Stack-Ordners, die von seinem letzten Commit abweichen, jede als geändert, neu, gelöscht oder, bei einem offenen Konflikt, ! Konflikt markiert, mit ihrem Stack, leer bei einer Datei außerhalb der Stacks.

- {enter} zeigt den Diff der markierten Datei. Ohne root wird er nach einer Frage über sudo gelesen. Nichts ändert sich.
- {delete} verwirft die Änderung der markierten Datei, nach einer Frage.
- {commit} committet alle Dateien der Liste, nach einer Frage.
- {abortconflict} bricht einen offenen Merge oder anderen Konflikt des Ordners ab, nach einer Frage. Sie erscheint nur dann.
- {takemine}, {taketheirs}, {editconflict} und {commitmerge} lösen einen offenen Merge und committen ihn, siehe „Merge-Konflikt lösen“. Sie werden nur dann angeboten.
- {search} filtert die Liste. {up} und {down} wählen eine Datei.
- {back} verlässt die Ansicht. {reload} liest die Liste neu.

Im Diff:

- {up}, {down}, {pageup} und {pagedown} blättern.
- {search} durchsucht den Diff. {log.next} und {log.prev} springen zwischen Treffern.
- {log.wrap} bricht lange Zeilen um. {text.numbers} zeigt Zeilennummern.
- {back} führt zur Liste zurück. In der Frage zum Diff liest {yes} ihn und {no} bricht ab.

Eine gekürzte Liste lässt sich hier nicht committen.

Die Ansicht öffnet sich mit {changes} von einer Ordnerzeile, von einer Stack-Zeile des Ordners und aus dem Dateibrowser des Ordners, auf einer Stack-Zeile mit den Dateien dieses Stacks markiert. {commit} öffnet dort die Ansicht und fragt den Commit aller Dateien. Ein Deploy, ein Update, eine Änderung der Einstellungen oder ein Vorschlag, den der Dienst wegen nicht committeter Änderungen ablehnt, endet mit der Antwort „Änderungen zeigen“, die die Ansicht öffnet. Im Ergebnis eines Updates tut {changes} dasselbe.

Details: `qhost help sources`, `man qhost-source-changes`.
