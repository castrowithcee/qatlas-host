---
title: Remote hinzufügen
keywords: [Remote, Push, Vergleich, Historie]
---
# Remote hinzufügen

Ein lokaler Stack-Ordner kann gegen ein Remote laufen. Das Formular fragt nach der Adresse des Repositorys. Host-Schlüssel und Deploy-Schlüssel des Ordners werden wie beim Hinzufügen eines Klons geprüft, und der Ordner wird danach mit dem Repository verglichen, bevor sich etwas ändert.

- {save} im Formular übernimmt die Adresse. {back} verwirft es, nach einer Frage.
- {yes} beantwortet die Frage zum Vergleich. {no} bricht ab, und {enter} nimmt die markierte Antwort, nämlich Abbrechen.
- {up} und {down} blättern in der Frage.

Der Deploy-Schlüssel braucht Schreibzugriff auf das Repository. Fehlt ein Deploy-Schlüssel, öffnet sich stattdessen die Schlüsselansicht, und nichts ändert sich.
Die Historie des Remotes wird nie überschrieben. Liegen geheimnisartige Dateien in den zu pushenden Commits, wird nichts gepusht, und du entfernst die Dateien selbst aus der Historie.

Details: `qhost help sources`, `man qhost-source-remote`.
