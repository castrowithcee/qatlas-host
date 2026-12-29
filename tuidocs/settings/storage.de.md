---
title: Speicher
keywords: [Speicher, gespeicherte Daten, Größe, ältester Eintrag, Aufbewahrung, aufräumen, Platz]
---
# Speicher

Dieser Abschnitt der Einstellungen listet jeden Speicher des Host-Dienstes und jedes Deploy-Dienstes, nach Dienst gruppiert, mit Namen, Größe, ältestem Eintrag und Aufbewahrung, also wie lange er seine Daten behält. Ein Speicher mit der Aufbewahrung keine behält alles, was er hat. Rohdaten zeigt der Abschnitt nicht.

- {enter} oder ein Klick auf die markierte Zeile zeigt alle Werte dieses Speichers, je einen pro Zeile. Eine Aufbewahrung nach eigener Regel, etwa nach den Regeln jedes Stacks, steht dort ausgeschrieben.
- {storageclean} oder die Schaltfläche über der Liste fragt nach und löscht dann in jedem Speicher, was älter ist als seine Aufbewahrung, und gibt den Platz zurück. {yes} bestätigt, {no} bricht ab. Es braucht root, deshalb folgt eine weitere Frage mit dem Befehl, wenn du nicht root bist. Ein Ergebnis listet, was jeder Speicher zurückgegeben hat.
- {reload} liest die Speicher neu.
- {up} und {down} bewegen sich durch die Liste, und {enter} auf der Zeile eines Dienstes klappt seine Speicher zu und auf. {left} führt zurück zu den Abschnitten.
- {search} durchsucht das ganze Fenster der Einstellungen, nicht diese Liste.

Ein Dienst, der nicht gelesen werden kann, etwa weil er nicht läuft, steht über der Liste, und die anderen werden weiter gezeigt.
Es geht nur Abgelaufenes. Eine Datei, die mangels freien Platzes nicht verdichtet werden kann, wird trotzdem aufgeräumt und als nicht verdichtet vermerkt. Backups eines Stacks folgen weiter den Regeln ihres Stacks.

Details: `qhost help stored-data`, `man qhost-storage`.
