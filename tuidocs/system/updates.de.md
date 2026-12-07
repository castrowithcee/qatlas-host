---
title: Updates
keywords: [Updates, Sicherheit, Pakete, apt, Neustart, zurückgehalten]
---
# Updates

Die Seite zeigt die Software-Updates, die dieser Host anbietet: jedes Paket mit der installierten und der neuen Version. Sicherheitsupdates stehen zuerst und sind markiert. Ein Paket, das die Paketverwaltung zurückhält, steht zuletzt als zurückgehalten mit Grund, weil es noch nicht eingespielt werden kann.

- {up} und {down} markieren ein Paket, {search} filtert die Liste. {back} löscht den Filter.
- {reload} liest die Updates neu.

Über der Liste steht, wann die Paketliste aufgefrischt wurde. Sie kennt nur Updates bis zu diesem Zeitpunkt.
Braucht der Host einen Neustart für bereits installierte Software, sagt die Seite es. Sie teilt es nur mit: Von hier wird nichts eingespielt oder neu gestartet.
Auf einem System ohne apt sagt die Seite, dass Updates dort noch nicht unterstützt werden.

Details: `qhost help host-tui`, `qhost help host-admin`.
