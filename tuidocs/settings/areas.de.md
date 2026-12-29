---
title: Bereiche
keywords: [Bereiche, Deployment, ausblenden, einblenden, Deploy-Dienst]
---
# Bereiche

Dieser Abschnitt sagt, ob Deployment eingeblendet ist: der Hauptpunkt Deployment mit Stacks, Änderungen, Läufe, Container, Vorschläge und den Seiten der Instanzen des Deploy-Dienstes.

- Wähle eingeblendet oder ausgeblendet, danach fragt {save}. {yes} bestätigt, {no} bricht ab. Eine Änderung braucht root und läuft mit sudo, wenn du nicht root bist.

Ausblenden nimmt nur die Bildschirme aus der Oberfläche. Ein eingerichteter Deploy-Dienst läuft weiter und deployt im Zeitplan, und nichts wird entfernt.
Einblenden auf einem Host ohne Deploy-Dienst führt in dessen Einrichtung.
Ohne Wahl ist Deployment eingeblendet, sobald ein Deploy-Dienst oder eine Instanz für eine rootless Engine eingerichtet ist. Eine Datei, die nicht nutzbar ist, wird als Problem gezeigt und bleibt, wie sie ist. Die Wahl wird dann nicht angeboten.

Details: `qhost help areas`, `man qhost-area`.
