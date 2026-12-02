---
title: Fortschritt eines Updates
keywords: [Update, Fortschritt, Schritt, Dauer, Lauf, Log]
---
# Update-Fortschritt

Nachdem du ein Update bestätigt hast, zeigt diese Ansicht, wie es läuft. Der Stack, der aktualisiert wird, steht zuerst mit seinen Läufen und deren Schritten, etwa pull, backup, up und check, mit der Dauer jedes Schritts. Die anderen Stacks folgen mit ihrem Zustand, darunter das Log des neuesten Laufs, das nur gezeigt wird. Ein Update über mehrere Major-Versionen macht einen Lauf je Version.

- {back} schließt die Ansicht. Das Update läuft weiter. {enter} auf der Zeile eines Stacks des Updates öffnet die Ansicht wieder.
- {enter} öffnet das Log des gezeigten Laufs in Läufe.
- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern im Log. {last} nimmt das Folgen wieder auf.
- {search} durchsucht das Log. {log.next} und {log.prev} springen zwischen Treffern.
- {log.follow} schaltet das Folgen der neuesten Zeile um. {log.wrap} bricht lange Zeilen um. {log.time} zeigt die Zeitspalte.

Die Ansicht liest den Dienst jede Sekunde. Sobald das Update endet, sagt der Titel, wie viele Stacks gut endeten.
Endet das Update, während die Ansicht geschlossen ist, sagt eine Meldung mit dem Titel Update beendet, wie es endete, mit einer Zeile je Stack. {no} schließt sie. {showlog} öffnet den Lauf in Läufe oder die Liste der Läufe, wenn es mehrere waren.

Details: `qhost help runs`
