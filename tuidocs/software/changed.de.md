---
title: Von Hand geändert
keywords: [Software, Rezept, geändert, von Hand, überschreiben, ersetzen, Unterschied]
---
# Von Hand geändert

Eine Änderung, die eine Datei eines Rezepts überschreiben oder entfernen würde, die nicht mehr so ist, wie Qatlas Host sie geschrieben hat, hält an, bevor etwas läuft. Die Rückfrage nennt jede solche Datei und zeigt den Unterschied: Zeilen mit - sind deine und gingen verloren, Zeilen mit + schreibt Qatlas Host. Mögliche Geheimnisse sind maskiert. Eine gehobene Image-Version eines Container-Rezepts ist keine Änderung von Hand und wird nie gesenkt.

- {no} bricht ab und behält deine Dateien. Das ist die Vorgabe.
- {yes} ersetzt genau den gezeigten Inhalt und führt die Änderung erneut aus. Hat sich eine Datei inzwischen wieder geändert, wirst du erneut gefragt. Ein Rückgängigmachen der Änderung holt deine Fassung zurück. Gehört sie zu einem Stack und war nicht committet, bleibt sie uncommittet, und der Stack wird erst wieder ausgerollt, wenn du sie committest oder verwirfst.
- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern im Unterschied.

Eine Datei, die entfernt würde und eine nicht committete Änderung hat, lässt sich nicht ersetzen: Committe oder verwirf sie zuerst im Bereich Änderungen.

Details: `qhost help software-recipes`
