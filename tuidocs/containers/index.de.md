---
title: Container
keywords: [Container, Docker, Start, Stopp, Neustart, Engine, fremdes Projekt]
---
# Container

Die Liste zeigt jeden Container des Hosts, gruppiert als eigener Stack, fremdes Projekt oder einzelne Container, mit Name, Zustand, Image, Laufzeit und Neustarts. Sie liest die Container-Engine alle paar Sekunden neu.

- {enter} öffnet die Details des markierten Containers oder klappt die markierte Gruppe ein.
- {left} und {right} klappen Gruppen ein und aus, {search} filtert die Liste.
- {containerlogs} öffnet das Log des markierten Containers.
- {stackstart}, {stackstop} und {stackrestart} starten, stoppen oder starten den markierten Container neu, nach einer Frage, bei der Abbrechen die Standardantwort ist. Ohne Root zeigt die Frage den Befehl, der über sudo läuft.
- {new} übernimmt das fremde Projekt der markierten Zeile, siehe die Seite zum Übernehmen eines Projekts.
- {stackdetail} öffnet die Details des eigenen Stacks des markierten Containers oder der Gruppe.
- {reload} liest die Liste sofort neu, {area} wechselt den Bereich.

Eine Gruppe mit der Markierung Konflikt trägt den Namen eines Stacks, liegt aber in einem anderen Ordner.
Eine Engine ohne Deploy-Dienst ist nur lesbar: Keine Taste wirkt auf ihre Container, und ohne Root wird sie nicht aufgelistet.
Lässt sich die Engine nicht lesen, nennt der Bildschirm den Grund und behält die letzte Liste.

Details: `qhost help containers`, `man qhost-container`.
