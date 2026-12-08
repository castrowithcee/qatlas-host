---
title: Übersicht
keywords: [Übersicht, Auslastung, CPU, Arbeitsspeicher, Swap, Festplatte, Karten, Dienste, Hinweise, Läufe]
---
# Übersicht

Der erste Bereich und der Startbildschirm der Oberfläche. Er zeigt, wie es dem Host geht, und startet selbst nichts: Jede Karte und Zeile führt nur dorthin, wohin sie gehört.

Von oben nach unten:

- **Auslastung** zeigt CPU, Last, Arbeitsspeicher, Swap und jedes Dateisystem als Zahl mit Live-Linie. Solange der Bereich sichtbar ist, kommen die Werte live alle paar Sekunden über eine offene Verbindung zum Host-Dienst, und die Verbindung wird geschlossen, sobald du den Bereich verlässt. Ein älterer Host-Dienst ohne diese Verbindung oder einer, dessen Live-Verbindungen alle belegt sind, wird stattdessen bei jedem Auffrischen einmal gelesen, und der Bildschirm sagt das. Ein Wert, den der Host nicht liefert, etwa Swap auf einem Host ohne Swap, bleibt leer. Neben jeder Zahl zeigt eine einzeilige Braille-Linie die letzten Messungen, ein Punkt je Messung. Sie füllt sich nach dem Öffnen des Bereichs von links nach rechts und rückt dann mit jedem neuen Wert weiter. Die Höhe trägt die Bedeutung, sie ist also ohne Farbe lesbar, und die Zahl färbt sich als Warnung und dann als Fehler, je höher der Wert steigt. Anteile laufen von 0 bis 100 %, die Last von 0 bis zur Zahl der Kerne, Arbeitsspeicher, Swap und Dateisysteme von 0 bis zu ihrer Größe. Bei weniger Platz zeigt die Linie die letzten Messungen, und in einem kleinen Terminal fällt sie weg und lässt Beschriftung und Zahl stehen. Ist der Host-Dienst nicht erreichbar, sagt der Abschnitt das und behält die letzten Werte.
- **Karten** zählen die Stacks, die laufen, gestoppt oder pausiert sind und Befunde oder Warnungen haben, die Stacks mit verfügbarem Update, die Container, die nicht gesund sind oder neu starten, und die offenen Vorschläge beider Dienste. Ein Stack mit Fehler oder Warnung zählt einmal und zusätzlich in seinem Zustand. Ein Strich heißt: Die Zahl konnte nicht gelesen werden.
- **Dienste** sagen, ob der Host-Dienst und jeder Deploy-Dienst antwortet: erreichbar, unerreichbar oder, bei einem noch nicht eingerichteten Deploy-Dienst, fehlt.
- **Hinweise** listen die Stacks, die einen Blick brauchen, je mit dem Grund in einem Wort: letzter Lauf fehlgeschlagen, nach einem Rollback pausiert, fehlende Datenordner, ein unlesbarer Stack, ein ausgefallener Container, eine angehaltene Reparatur oder Befunde. Danach folgen, mit dem Warnzeichen markiert, die Stacks, die nur eine Warnung tragen: Prüfwarnungen, nicht committete Änderungen oder ein letzter Lauf, der nicht bereit wurde. Auch auf einem Host ohne Deployment nennen sie die Systemdienste im Zustand fehlgeschlagen, mit der Zeit, seit der sie ausgefallen sind, und die Prozesse, die der Kernel in den letzten 24 Stunden beendet hat, weil der Speicher voll war, mit Programm, Dienst und Zeit. Ein fehlgeschlagener Dienst bleibt stehen, bis er wieder läuft, ein beendeter Prozess, bis die 24 Stunden vorbei sind. Ein fehlender oder stummer Deploy-Dienst steht hier ebenfalls, und die übrigen Teile zeigen, was sich noch lesen lässt.
- **Letzte Läufe** zeigen die neuesten Läufe mit Stack, Start und Ergebnis, laufende zuerst.

Ein kleines Terminal gibt Teile in fester Reihenfolge auf: zuerst die letzten Läufe, dann die Dienste, dann die Karten. Auslastung und Hinweise bleiben am längsten.

- {enter} auf einer Karte öffnet ihren Bereich. Auf einem Stack oder Lauf öffnet es die Stack-Details. {back} führt von dort zurück in die Übersicht, auf dieselbe Zeile, und in einem Bereich, den du aus einer Karte geöffnet hast, an der Stelle, an der es sonst zur Reiterzeile führt. Wer den Bereich anders wechselt, vergisst, woher er kam.
- {up}, {down}, {left}, {right}, {first} und {last} bewegen die Auswahl, die mit ">" und einem Rahmen markiert ist. {up} auf der ersten Zeile führt zur Reiterzeile, {down} oder {enter} von dort in den Inhalt. Ein Klick wählt eine Karte oder Zeile, ein Klick auf die gewählte öffnet sie.
- {reload} liest den Dienst neu, {area} wechselt den Bereich.
