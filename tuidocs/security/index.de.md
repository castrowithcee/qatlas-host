---
title: Sicherheit
keywords: [Sicherheit, Bewertung, Punktzahl, SSH, Firewall, Ports, härten, Anmeldung, Host]
---
# Sicherheit

Der Hauptpunkt für das, was den Host nach außen schützt. Er hat drei Seiten, als Reiter unter dem Hauptpunkt:

- **Bewertung:** was am Host Aufmerksamkeit braucht, das Dringendste zuerst, mit einer Punktzahl über der Liste. Befunde lassen sich beheben, wo qhost es kann, oder mit einem Grund akzeptieren.
- **SSH:** wie sich Menschen an diesem Host anmelden dürfen, und der Knopf, der nur noch SSH-Schlüssel zulässt.
- **Firewall:** welche Firewall den Host führt und welche Ports von außen erreichbar sind. Ports zu öffnen und zu schließen braucht einen Grund und eine Bestätigung.

SSH braucht zum Lesen root. Die Seite Firewall liest ohne root, was jeder Benutzer sehen kann, und braucht root nur für die Regeln der Firewall. Läuft die Oberfläche nicht als root, fragt {reload} vorher und zeigt den genauen `sudo`-Befehl. Vor deiner Bestätigung läuft nichts.

Details: `qhost help host-tui`, `qhost help host-admin`.
