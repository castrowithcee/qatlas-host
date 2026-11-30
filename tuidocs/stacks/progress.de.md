---
title: Fortschritt eines Updates
keywords: [Update, Fortschritt, Schritt, Dauer, Warteschlange, Lauf, Log, Ergebnis]
---
# Fortschritt eines Updates

Nach der Bestätigung eines Updates zeigt diese Ansicht, wie es vorangeht. Der Stack, der gerade aktualisiert wird, steht oben mit seinen Läufen. Ein Update über mehrere Major-Versionen macht je Version einen Lauf, in ihrer Folge. Jeder Lauf listet seine Schritte, etwa pull, backup, up und check, mit ihrer Dauer. Beim laufenden Schritt steht läuft. Darunter folgen die übrigen Stacks mit ihrem Zustand: wartet, ok oder fehlgeschlagen. Unten folgt das Log des neuesten Laufs seinen neuen Zeilen. Das Log ist Text des Laufs und wird nur angezeigt.

Die Ansicht liest den Dienst jede Sekunde. Ist das Update beendet, sagt der Titel, wie viele Stacks gut ausgegangen sind, und die Zeilen jedes Stacks sagen, was geschah.

- {back} schließt die Ansicht. Das Update läuft weiter. {enter} auf der Zeile eines Stacks des Updates öffnet die Ansicht wieder.
- {enter} öffnet das Log des gezeigten Laufs in Läufe.
- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern im Log. {last} nimmt das Mitlaufen wieder auf.
- {search} durchsucht das Log. {log.next} und {log.prev} springen zwischen Treffern.
- {log.follow} schaltet das Mitlaufen mit der neuesten Zeile um. {log.wrap} bricht lange Zeilen um. {log.time} zeigt die Zeitspalte.

## Wenn die Ansicht geschlossen ist

Endet das Update bei geschlossener Ansicht, sagt eine Meldung mit dem Titel Update beendet, wie es ausging, mit einer Zeile je Stack.

- {no} schließt die Meldung.
- {showlog} öffnet den Lauf in Läufe, bei mehreren Läufen die Liste der Läufe.
