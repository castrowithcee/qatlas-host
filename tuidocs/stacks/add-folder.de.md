---
title: Stack-Ordner hinzufügen
keywords: [hinzufügen, Ordner, übernehmen, Git, Engine]
---
# Stack-Ordner hinzufügen

Das Formular fragt nach dem absoluten Pfad eines Ordners und prüft ihn nur. Was die Prüfung findet, bestimmt die folgenden Fragen, und vor der letzten ändert sich nichts.

Tasten des Formulars:

- {save} prüft den Ordner. {back} verwirft das Formular, nach einer Frage.
- {next} und {prev} wechseln zwischen den Feldern.
- Bei einer zweiten Engine kommt zuerst das Formular Engine. {left} und {right} wechseln die Engine, {enter} öffnet die Liste, und {save} übernimmt die Wahl.

Tasten einer Frage:

- {yes} macht die darunter aufgelisteten Änderungen. Die letzte Frage zeigt den Befehl, den sie ausführt, und fragt ohne root zuerst nach dem sudo-Passwort.
- {no} bricht ab. {enter} nimmt die markierte Antwort, nämlich Abbrechen.
- {withremote} nimmt einen Ordner mit Dateien zusammen mit einem Remote auf und fragt nach dessen Adresse. Bei einem fehlenden oder leeren Ordner klont es stattdessen ein Repository und fragt nach dessen Adresse.
- {choose} wählt unklare Dateien und Dateien, auf die kein Stack verweist, für den ersten Commit.
- {up} und {down} blättern in der Frage.

Vergleiche den Fingerabdruck des Host-Schlüssels vor {yes} mit der Git-Plattform.
Fehlt ein Deploy-Schlüssel für den Ordner, öffnet sich stattdessen die Schlüsselansicht, und nichts wird hinzugefügt.
Ein fehlender oder leerer Ordner bietet zwei Wege: {yes} legt ihn als leeren Stack-Ordner ohne Remote an, und {withremote} klont ein Repository hinein. Gib einem leeren Stack-Ordner später auf seiner Zeile ein Remote.
Ein Ordner, der sich nicht übernehmen lässt, nennt nur den Grund. Schließe ihn mit {no}.

Details: `qhost help sources`, `man qhost-source-add`.
