---
title: "5. Paketquellen und Pakete"
keywords: [Pakete, Paketquellen, apt, dnf]
---
# 5. Paketquellen und Pakete

Jede fremde Paketquelle kommt mit ihrem eigenen Signaturschlüssel, dann werden die Pakete, die du gewählt hattest, aus den Quellen installiert. Ein Paket, das keine Quelle anbietet, wird genannt, die anderen werden installiert. Quellen einer anderen Distribution oder Version sind nicht angehakt. Kernel, Treiber und Pakete des Anbieters kommen nie.

Kein Paket wird entfernt, und nichts Vorhandenes wird ersetzt. Auf der Kommandozeile: `sudo qhost backup restore-packages`.
