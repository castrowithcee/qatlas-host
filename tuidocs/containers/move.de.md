---
title: Projekt in eine Quelle verschieben
keywords: [Umzug, Vorschau, Quelle, Sperren, Warnungen]
---
# Projekt in eine Quelle verschieben

Das verschiebt ein fremdes Projekt in eine bestehende Quelle, gewählt im Formular zum Übernehmen. Die Vorschau zeigt den Ordner, das Ziel, die Dateien des ersten Commits, Sperren und Warnungen und ändert nichts.

- {yes} verschiebt das Projekt. Die letzte Frage zeigt den Befehl, der über sudo oder direkt als Root läuft.
- {no} bricht ab, {up} und {down} scrollen.

Eine Sperre heißt, dass der Umzug so nicht geht, und die Seite schließt dann nur mit {no}, {enter} oder {back}.
Eine Warnung wie Ausfallzeit wird gezeigt, hält den Umzug aber nicht auf.

Details: `qhost help sources`, `man qhost-source-move`.
