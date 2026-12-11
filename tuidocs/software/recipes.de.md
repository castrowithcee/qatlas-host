---
title: Rezepte
keywords: [Software, Rezept, installieren, übernehmen, Einstellungen, entfernen, Paket, Tresor, Geheimnis]
---
# Rezepte

Die Seite für die Werkzeuge, die qhost aus einem Rezept installieren und einrichten kann. Ein Rezept ist Teil von qhost selbst und benutzt nur feste Schritte: Pakete installieren, Dateien aus einer Vorlage schreiben, einen Dienst starten, das Ergebnis prüfen. Es führt nie ein Skript aus.

Die Liste zeigt jedes Rezept dieser Version mit seinem Stand auf diesem Host, ohne sudo aus der Paketdatenbank und aus `/etc/qhost/recipes.json` gelesen:

- fehlt: Keines seiner Pakete ist installiert.
- vorhanden: Es ist installiert, aber nicht von qhost. qhost lässt es in Ruhe, bis du es übernimmst.
- teilweise vorhanden: Einige seiner Pakete sind da, etwa eine Bibliothek, die andere Werkzeuge teilen.
- installiert: qhost hat es installiert und führt es. übernommen: Es war vorher da, und qhost führt es jetzt.

{enter} öffnet die Ansicht eines Rezepts: seine Pakete, die installierten Versionen, die Dateien und Dienste, die es berührt, und seine Einstellungen. Eine geheime Einstellung wird nie angezeigt.

- {recipeinstall} installiert das Werkzeug, {recipetakeover} übergibt ein vorhandenes Werkzeug an qhost, {edit} ändert seine Einstellungen und {delete} entfernt es. Installieren, Übernehmen und Einstellungen öffnen zuerst das Formular der Einstellungen.
- Jede Aktion fragt mit den genauen Befehlen. {yes} übergibt das Terminal an `sudo qhost host apply`, die Änderung ist also ein Journaleintrag, den Host > Änderungen rückgängig machen kann. Mit einer geheimen Einstellung läuft stattdessen `sudo qhost software <verb> --secrets-stdin`: Das Geheimnis geht über die Standardeingabe in den Tresor des Host-Dienstes, nie in einen Befehl.
- Entfernen entfernt nur die Pakete, die qhost installiert hat. Konfigurationsdateien bleiben, und ein übernommenes Werkzeug behält alles.
- Traefik und Caddy sind zwei Reverse-Proxys, die dieselben Ports 80 und 443 brauchen, es kann also nur einer installiert sein. Um von einem zum anderen zu wechseln und alle Routen zu behalten, führe in einem Terminal `sudo qhost software switch caddy` (oder `traefik`) aus: Es stoppt den alten Proxy, startet den neuen mit einer Datei für jede Route und lässt die Netze deiner Apps bestehen. Einige Sekunden lang werden keine Domains bedient. Den zweiten hier zu installieren, lehnt qhost mit diesem Hinweis ab.
- Die Sammlung Web-Host richtet Docker, einen Reverse-Proxy nach Wahl (Traefik oder Caddy) und fail2ban in dieser Reihenfolge ein. Vorhandene Werkzeuge werden übernommen, nicht ausgetauscht. Jedes Werkzeug ist eine eigene Änderung: Bricht eines ab, bleiben die davor bestehen, und der Bericht nennt das abgebrochene. Führe in einem Terminal `sudo qhost software install web-host proxy=caddy` (oder `traefik`) aus. Ohne `--confirm` zeigt es nur, was es täte.
- {reload} liest die Liste neu.

Details: `qhost help software-recipes`.
