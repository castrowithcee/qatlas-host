---
title: Überwachung
keywords: [Überwachung, Logs, Journal, Systemprotokoll, Fehler, Warnungen, Alarme, Platte, Speicher, Last, Vorhersage, Schwellen]
---
# Überwachung

Die Überwachung beobachtet den Host. Ihre Seite Auslastung zeigt die Auslastung des Hosts in großen Diagrammen, live und aus dem gespeicherten Verlauf. Ihre Seite Logs zeigt das Systemprotokoll des Hosts, das Journal, in einfachen Worten: die Fehler und Warnungen eines Zeitraums nach Dienst gruppiert, mit Erklärungen bekannter Muster, und alle Einträge mit Filtern. Ihre Seite Alarme stellt ein, wann der Host-Dienst warnt, dass Plattenplatz, Inodes, Speicher oder CPU-Last knapp werden.

- {up} und {down} bewegen die Markierung in der Seitenleiste, {enter} zeigt eine Seite, {next} oder noch einmal {enter} führt hinein.
- {reload} liest die Seite neu.

Logs liest nur. Alarme ändert Einstellungen des Host-Dienstes, und nur über `sudo`, nach einer Frage, die den Befehl zeigt.

Details: `qhost help host-tui`, `qhost logs --help`, `qhost host resource-alert-settings --help`.
