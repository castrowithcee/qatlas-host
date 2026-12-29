---
title: Sicherheit
keywords: [Sicherheit, Bewertung, Punktzahl, SSH, Firewall, Auffälligkeiten, Ports, härten, Anmeldung, Host]
---
# Sicherheit

Der Hauptpunkt für das, was den Host nach außen schützt. Er hat fünf Seiten, unter dem Hauptpunkt in der Seitenleiste:

- **Bewertung:** was am Host Aufmerksamkeit braucht, das Dringendste zuerst, mit einer Punktzahl über der Liste. Befunde lassen sich beheben, wo Qatlas Host es kann, oder mit einem Grund akzeptieren.
- **SSH:** wie sich Menschen an diesem Host anmelden dürfen, und der Knopf, der nur noch SSH-Schlüssel zulässt.
- **Firewall:** zwei Abschnitte. Regeln und Ports zeigt, welche Firewall den Host führt und welche Ports von außen erreichbar sind. Ports zu öffnen und zu schließen braucht einen Grund und eine Bestätigung. Gesperrte Adressen listet, was fail2ban und CrowdSec sperren, und hebt eine Sperre nach einer Bestätigung auf.
- **Auffälligkeiten:** was der Sicherheitswächter gefunden hat: Anmeldungen von neuen Orten, viele fehlgeschlagene Anmeldungen, Anmeldungen als root, neue Administratoren, neue SSH-Schlüssel und neu geöffnete Ports. Ein Administrator kann einen Ort als bekannt markieren und die automatische Reaktion einschalten, die auf einen Einbruchsverdacht selbst reagiert. Sie ist am Anfang aus.
- **Ersteinrichtung:** sichert einen neuen Host Schritt für Schritt: ein Administrator mit SSH-Schlüssel, ein Test der Anmeldung, danach keine Anmeldung mit Passwort oder als root, dann Firewall, automatische Updates, fail2ban und die Bereiche von Qatlas Host, jeweils überspringbar. Sie läuft mit `sudo qhost setup`.

SSH braucht zum Lesen root. Die Seite Firewall liest ohne root, was jeder Benutzer sehen kann, und braucht root nur für die Regeln der Firewall. Auffälligkeiten liest ebenfalls ohne root, das Markieren eines Orts als bekannt führt `sudo qhost host security known` aus. Läuft die Oberfläche nicht als root, fragt {reload} vorher und zeigt den genauen `sudo`-Befehl. Vor deiner Bestätigung läuft nichts.

Details: `qhost help host-tui`, `qhost help host-admin`.
