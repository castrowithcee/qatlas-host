---
title: Übergabe eines Stacks, Quellhost
keywords: [Übergabe, Umzug, Stack, Export, Entfernen, Quelle, Host A, Fingerabdruck, Schlüssel, Leitstelle]
---
# Übergabe eines Stacks, Quellhost

Eine Leitstelle kann den Umzug eines Stacks von diesem Host auf einen anderen führen. Auf dem Host, der den Stack abgibt, gibt ein Administrator zwei Schritte frei, jeden als eigenen Vorschlag. Die Leitstelle liest das Archiv nie.

**Export.** Die Freigabe führt zwei Befehle über sudo aus. Der erste ändert nichts: Er gibt die ganze Wirkung aus, die du hier mit {up} und {down} liest und scrollst, und einen Fingerabdruck von ihr. Oben steht der Fingerabdruck des Schlüssels des anderen Hosts. Vergleiche ihn mit dem, den der andere Host zeigt: Deployment > Proposals dort oder `qhost stack handover list`. Weichen sie ab, lehne den Vorschlag ab, denn das Archiv mit allen Secrets und allen Daten des Stacks wäre für einen anderen Host. {yes} geht weiter, {no} bricht ab. Der zweite Befehl wiederholt den Fingerabdruck der Wirkung, stoppt den Stack, exportiert ihn und hält das Archiv für die Leitstelle bereit. Der Stack bleibt gestoppt, bis er auf dem anderen Host läuft oder die Übergabe endet. Hat sich die Wirkung inzwischen geändert, geschieht nichts.

**Entfernen.** Es kommt erst, nachdem der andere Host den ersten Lauf gemeldet hat. Sieh dir den Stack vorher dort an. Das Blatt zeigt den Plan von Stack entfernen. Danach tippst du den Namen des Stacks und entscheidest je offenem Port, ob er geschlossen wird. Das Entfernen lässt sich nicht zurücknehmen. Ohne diese Freigabe bleibt der Stack hier gestoppt und lässt sich wieder starten.

Scheitert ein Schritt oder läuft ein Vorschlag ab, startet der Stack hier wieder, wenn er vorher lief. Eine Übergabe, die auf einen Administrator wartet, zeigt in Deployment > Proposals den weiteren Weg.

Details: `qhost help stack-move`, `qhost stack handover list`.
