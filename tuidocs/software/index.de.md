---
title: Software
keywords: [Software, Rezept, installieren, übernehmen, Einstellungen, entfernen, Paket, Tresor, Geheimnis]
---
# Software

Der Hauptpunkt für die Werkzeuge, die qhost aus einem Rezept installieren und einrichten kann. Ein Rezept ist Teil von qhost selbst und benutzt nur feste Schritte: Pakete installieren, Dateien aus einer Vorlage schreiben, einen Dienst starten, das Ergebnis prüfen. Es führt nie ein Skript aus.

Die Liste zeigt jedes Rezept dieser Version mit seinem Stand auf diesem Host, ohne sudo aus der Paketdatenbank und aus `/etc/qhost/recipes.json` gelesen:

- fehlt: Keines seiner Pakete ist installiert.
- vorhanden: Es ist installiert, aber nicht von qhost. qhost lässt es in Ruhe, bis du es übernimmst.
- teilweise vorhanden: Einige seiner Pakete sind da, etwa eine Bibliothek, die andere Werkzeuge teilen.
- installiert: qhost hat es installiert und führt es. übernommen: Es war vorher da, und qhost führt es jetzt.

{enter} öffnet die Ansicht eines Rezepts: seine Pakete, die installierten Versionen, die Dateien und Dienste, die es berührt, und seine Einstellungen. Eine geheime Einstellung wird nie angezeigt.

- {recipeinstall} installiert das Werkzeug, {recipetakeover} übergibt ein vorhandenes Werkzeug an qhost, {edit} ändert seine Einstellungen und {delete} entfernt es. Installieren, Übernehmen und Einstellungen öffnen zuerst das Formular der Einstellungen.
- Jede Aktion fragt mit den genauen Befehlen. {yes} übergibt das Terminal an `sudo qhost host apply`, die Änderung ist also ein Journaleintrag, den Host > Änderungen rückgängig machen kann. Mit einer geheimen Einstellung läuft stattdessen `sudo qhost software <verb> --secrets-stdin`: Das Geheimnis geht über die Standardeingabe in den Tresor des Host-Dienstes, nie in einen Befehl.
- Entfernen entfernt nur die Pakete, die qhost installiert hat. Konfigurationsdateien bleiben, und ein übernommenes Werkzeug behält alles.
- {reload} liest die Liste neu.

Details: `qhost help software-recipes`.
