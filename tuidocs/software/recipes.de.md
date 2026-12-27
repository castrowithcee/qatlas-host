---
title: Rezepte
keywords: [Software, Rezept, installieren, übernehmen, Korrektur, Einstellungen, entfernen, Paket, Tresor, Geheimnis]
---
# Rezepte

Die Seite für die Werkzeuge, die Qatlas Host aus einem Rezept installieren und einrichten kann. Ein Rezept ist Teil von Qatlas Host selbst und benutzt nur feste Schritte: Pakete installieren, Dateien aus einer Vorlage schreiben, einen Dienst starten, das Ergebnis prüfen. Es führt nie ein Skript aus.

Die Liste zeigt jedes Rezept dieser Version mit seinem Stand auf diesem Host, ohne sudo aus der Paketdatenbank und aus `/etc/qhost/recipes.json` gelesen:

- fehlt: Keines seiner Pakete ist installiert.
- vorhanden: Es ist installiert, aber nicht von Qatlas Host. Qatlas Host lässt es in Ruhe, bis du es übernimmst.
- teilweise vorhanden: Einige seiner Pakete sind da, etwa eine Bibliothek, die andere Werkzeuge teilen.
- installiert: Qatlas Host hat es installiert und führt es. übernommen: Es war vorher da, und Qatlas Host führt es jetzt.
- Korrektur bereit: Qatlas Host führt es, und diese Version von Qatlas Host korrigiert etwas an dem, was eine ältere eingerichtet hat. als root prüfen: Das kann erst root feststellen, weil nur root eine Datei lesen darf, die es zeigt.

{enter} öffnet die Ansicht eines Rezepts: seine Pakete, die installierten Versionen, die Dateien und Dienste, die es berührt, und seine Einstellungen. Eine geheime Einstellung wird nie angezeigt. Eine Ansicht, die nicht auf den Bildschirm passt, scrollt mit {up}, {down}, {pageup}, {pagedown}, {first} und {last} und mit dem Mausrad, und die Fußzeile zeigt die Position.

- {recipeinstall} installiert das Werkzeug, {recipetakeover} übergibt ein vorhandenes Werkzeug an Qatlas Host, {edit} ändert seine Einstellungen und {delete} entfernt es. Installieren, Übernehmen und Einstellungen öffnen zuerst das Formular der Einstellungen.
- Ein Werkzeug aus einem eigenen signierten Release, etwa Qatlas Argus, ist ein Programm und kein Paket. Seine Ansicht nennt das Repository, den Benutzer und den Pfad des Programms. Installieren und Übernehmen bieten die Benutzer des Hosts an, und der erste Eintrag steht für den Administrator, der bestätigt. Es hat keine Einstellungen zum Ändern: Für einen anderen Benutzer entferne es und installiere es neu. Es aktualisiert sich selbst.
- {recipecorrect} wendet eine Korrektur an. Die Ansicht des Rezepts nennt, was sie ändert und welche Dienste oder welcher Stack neu starten, und die Rückfrage nennt es noch einmal. Die gespeicherten Einstellungen bleiben, nach keiner wird gefragt. Ein Update von Qatlas Host wendet eine Korrektur nie von selbst an, und macht Host > Änderungen sie rückgängig, wird sie wieder angeboten.
- Jede Aktion fragt mit den genauen Befehlen. {yes} übergibt das Terminal an `sudo qhost host apply`, die Änderung ist also ein Journaleintrag, den Host > Änderungen rückgängig machen kann. Mit einer geheimen Einstellung läuft stattdessen `sudo qhost software <verb> --secrets-stdin`: Das Geheimnis geht über die Standardeingabe in den Tresor des Host-Dienstes, nie in einen Befehl.
- Eine von Hand geänderte Datei eines Rezepts wird nie still überschrieben oder entfernt: Die Änderung zeigt den Unterschied und fragt, ob sie ersetzt werden soll.
- Entfernen entfernt nur die Pakete, die Qatlas Host installiert hat. Konfigurationsdateien bleiben, und ein übernommenes Werkzeug behält alles.
- Traefik und Caddy sind zwei Reverse-Proxys, die dieselben Ports 80 und 443 brauchen, es kann also nur einer installiert sein. Um von einem zum anderen zu wechseln und alle Routen zu behalten, führe in einem Terminal `sudo qhost software switch caddy` (oder `traefik`) aus: Es stoppt den alten Proxy, startet den neuen mit einer Datei für jede Route und lässt die Netze deiner Apps bestehen. Einige Sekunden lang werden keine Domains bedient. Den zweiten hier zu installieren, lehnt Qatlas Host mit diesem Hinweis ab.
- Traefik liest auch die Traefik-Labels in deinen Compose-Dateien, außer du schaltest **Stack-Labels lesen** in seinen Einstellungen aus. Ein neuer Traefik hat es an, einer aus einer früheren Version aus, bis du es einschaltest. Nach einer Änderung macht jeder Stack, der schon läuft, erst ab seinem nächsten Ausrollen mit.
- Web-Host ist eine Sammlung: Sie richtet Docker, einen Reverse-Proxy nach Wahl (Traefik oder Caddy) und fail2ban in dieser Reihenfolge ein. Sie steht in der Liste bei den Rezepten, {enter} öffnet sie und zeigt, was mit jedem Werkzeug geschähe, und {recipeinstall} fragt nach dem Proxy und seinen Einstellungen. Ein Werkzeug, das schon da ist, wird übernommen, nicht ersetzt, und eines, das Qatlas Host führt, bleibt, wie es ist. Jedes Werkzeug ist eine eigene Änderung mit eigenem Journaleintrag: Bricht eines ab, bleiben die davor bestehen, und der Bericht nennt das abgebrochene. Nach deiner Bestätigung übergibt {yes} das Terminal an `sudo qhost software install web-host proxy=<deine Wahl> --confirm`. Du kannst ihn auch selbst ohne `--confirm` ausführen: Er zeigt dann, was er täte, und fragt zuerst.
- {reload} liest die Liste neu.

Details: `qhost help software-recipes`.
