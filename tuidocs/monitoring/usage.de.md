---
title: Auslastung
keywords: [Auslastung, Last, CPU, Speicher, Swap, Platte, GPU, Netz, Diagramm, Verlauf, live]
---
# Auslastung

Die Auslastung des Hosts in großen Diagrammen, ein Wert auf einmal: CPU, Last, Speicher, Swap, jedes Dateisystem, GPU und Netz. Ein Klick auf einen Wert in der Auslastungsleiste oben öffnet diese Seite mit diesem Wert.

- {left} und {right} zeigen den vorigen oder nächsten Wert. Ein Klick auf seinen Namen tut dasselbe.
- {statsperiod} wechselt den Zeitraum: live, 1 Stunde, 24 Stunden oder 7 Tage.
- {up} und {down} rollen, wenn die Diagramme nicht passen, etwa bei vielen Dateisystemen.

Live-Werte kommen im Takt der Auslastungsleiste. Die Seite behält davon die letzten 20 Minuten, solange die Oberfläche läuft.

Der Host-Dienst speichert CPU, Last, Speicher, Swap und Dateisysteme. Das wird unter Einstellungen > Allgemein eingestellt. GPU und Netz gibt es nur live. Ohne diesen Verlauf zeigt die Seite die Live-Werte und {enter} führt zur Einstellung.

Die Last misst nur der Host-Dienst. Ohne ihn zeigt die Seite keine Live-Last.

Details: `qhost host usage-history --help`.
