---
title: Logs
keywords: [Logs, Journal, Systemprotokoll, journalctl, Fehler, Warnungen, Dienst fehlgeschlagen, Speicher voll, Platte voll, Absturz, Filter, sudo]
---
# Logs

Das Systemprotokoll (das Journal) hält die Meldungen des Hosts und seiner Dienste. Alles darin darf nur root lesen, darum liest die Seite nichts von selbst: {reload} startet `sudo qhost logs`, und sudo fragt im Terminal nach deinem Passwort. Qatlas Host liest das Journal mit `journalctl`, höchstens die neuesten 5000 Einträge, und nie über seinen Host-Dienst. Als root gestartet, liest die Oberfläche sofort.

Die Oberfläche lässt sudo das Passwort nach der Zeit ohne Eingabe vergessen, die unter Einstellungen > Allgemein eingestellt ist. Dann verwirft die Seite, was sie gelesen hat, und zeigt nichts aus dem Journal, bis {reload} neu liest.

Die Zusammenfassung zeigt die Fehler und Warnungen der letzten 24 Stunden, eine Zeile je Dienst: wie viele, wann zuletzt und was es bedeutet. Unter der Liste zeigt der markierte Dienst seine erste und letzte Zeit, eine Beispielmeldung und die Erklärung jedes bekannten Musters, etwa voller Speicher, volle Platte, eine Platte mit Fehlern, ein fehlgeschlagener Dienst oder ein abgestürztes Programm.

- {up} und {down} markieren einen Dienst, {search} filtert die Liste.
- {enter} zeigt alle Einträge des markierten Dienstes.
- {filter} öffnet den Filter der vollen Ansicht: Dienst, Schwere, Zeitraum und Text.

Die volle Ansicht listet die Einträge, die neuesten zuerst, 100 je Seite, und unter der Liste die ganze Meldung des markierten Eintrags. Die Zeilen über der Liste nennen den Filter und den genauen Befehl, mit dem gelesen wurde.

- {logsnext} liest die nächste Seite mit älteren Einträgen, {logsprev} die Seite davor.
- {back} führt zurück zur Zusammenfassung.

Gibt es mehr Einträge, als gelesen wurden, sagt die Seite es: Die Zahlen sind dann eine Untergrenze, und ein kürzerer Zeitraum zeigt alle.

Details: `qhost logs --help`.
