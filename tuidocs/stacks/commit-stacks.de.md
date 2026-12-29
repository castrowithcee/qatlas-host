---
title: Stack für Stack committen
keywords: [Änderungen, committen, anhaken, nicht committet, ausrollen, bereit, mehrere Stacks, zurückgerollt, nicht begonnen]
---
# Stack für Stack committen

Deployment > Änderungen listet, was in jedem Stack-Ordner jeder Engine noch nicht committet ist. Jeder Stack ist eine Zeile mit seinem Ordner, der Zahl der geänderten Dateien und seinem Zustand. Stacks mit einer gemeinsamen geänderten Datei sind eine Zeile, und die Dateien eines Ordners ohne Stack stehen als „Andere Dateien“ da.

- {enter} zeigt oder verbirgt die Dateien einer Zeile und auf einer Datei ihren Diff.
- {toggle} hakt eine Zeile an. Eine Zeile, die nicht bereit ist, lässt sich nicht anhaken. {tickready} hakt jede bereite Zeile an.
- {commit} fragt, ob die angehakten Zeilen committet werden, ohne Häkchen die markierte.
- {changes} öffnet die Änderungen des Ordners. Dort lässt sich eine Änderung verwerfen, ein Konflikt lösen und ein Stack, der nicht lädt, trotzdem committen. {back} führt hierher zurück.
- {search} filtert die Liste, {reload} liest sie neu.

Der Zustand ist bereit oder der Grund dagegen: Ein Konflikt ist offen, ein Lauf ist im Gang, der Stack lädt nicht, ein Pfad ist keine normale Datei, eine Datei sieht in einem Ordner mit Remote nach einem Secret aus oder es sind zu viele Dateien. Das Feld darunter erklärt ihn für die markierte Zeile. Ein Häkchen bleibt, solange die Dateien der Zeile gleich sind. Ändern sie sich, geht es verloren, und ein Hinweis sagt es.

Die Frage nennt jede Zeile mit ihren Dateien und den einen Befehl, der alles über sudo erledigt, auch wenn die Oberfläche als root läuft. {yes} startet ihn, {no} bricht ab.

Danach wird jede Zeile der Reihe nach geprüft, für sich committet, bei einem Ordner mit Remote gepusht und ausgerollt, bevor die nächste beginnt. Die Ansicht zeigt den Zustand jedes Stacks und das Log des laufenden Laufs:

- Ein gescheiterter Stack wird wie immer zurückgenommen, die übrigen laufen weiter.
- Nach einem gescheiterten Push beginnt der Rest dieses Ordners nicht. Andere Ordner laufen weiter.
- Eine Zeile, die sich seit dem Anhaken geändert hat, beginnt nicht.
- {enter} öffnet das Log des markierten Stacks in Läufe. {back} schließt die Ansicht, die Arbeit läuft weiter. {commit} auf der Seite oder die Marke bei den Zuständen führt zu ihr zurück.

Am Ende steht bei jedem Stack erfolgreich, zurückgerollt, nicht bereit, fehlgeschlagen, ohne Lauf committet oder nicht begonnen, mit dem Grund. Was nicht begonnen hat und noch bereit ist, bleibt angehakt. Ist die Ansicht dann geschlossen, sagt eine Meldung, wie es endete, und {showlog} öffnet das Ergebnis.

Die Seite öffnet sich auch über die Marke „nicht committet“ bei den Zuständen, mit {changes} auf der Zeile eines Stacks, der dann angehakt ist, und mit der Antwort {showchanges} nach einer Ablehnung.

Details: `qhost help sources`, `man qhost-source-rollout`.
