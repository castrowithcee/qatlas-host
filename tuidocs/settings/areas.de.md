---
title: Bereiche
keywords: [Bereiche, Deployment, ausblenden, einblenden, Deploy-Dienst]
---
# Bereiche

Dieser Reiter zeigt, ob Deployment eingeblendet ist: die Bereiche Stacks, Läufe und Container und die Reiter der Instanzen des Deploy-Dienstes in den Einstellungen.

- {edit} fragt, ob Deployment ausgeblendet werden soll, oder wieder eingeblendet, wenn es ausgeblendet ist. {yes} bestätigt, {no} bricht ab. Eine Änderung braucht root, deshalb folgt eine weitere Frage, wenn du nicht root bist.
- {reload} liest die Wahl neu.

Ausblenden nimmt nur die Bildschirme aus der Oberfläche. Ein eingerichteter Deploy-Dienst läuft weiter und deployt im Zeitplan, und nichts wird entfernt.
Einblenden auf einem Host ohne Deploy-Dienst führt in dessen Einrichtung.
Ohne Wahl ist Deployment eingeblendet, sobald ein Deploy-Dienst oder eine Instanz für eine rootless Engine eingerichtet ist. Eine Datei, die nicht nutzbar ist, wird als Problem gezeigt und bleibt, wie sie ist. {edit} wird dann nicht angeboten.

Details: `qhost help areas`, `man qhost-area`.
