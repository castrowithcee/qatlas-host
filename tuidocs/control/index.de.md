---
title: Leitstelle
keywords: [Leitstelle, Hosts, gekoppelt, erreichbar, nicht erreichbar, Host-Key, Fingerabdruck, Auslastung, Alarme]
---
# Leitstelle

Der Hauptpunkt für die Hosts, mit denen dieser Host gekoppelt ist. Er erscheint nur, solange der Zweckbereich control eingeschaltet ist (`sudo qhost area on control`). Der Bereich liest nur: Er ändert nichts auf den Hosts und schickt ihnen keine Befehle.

Die Liste hat eine Zeile je Host: seinen Namen (die Adresse, mit Port, wenn er nicht 22 ist), seinen Zustand, die Version von qhost, die Auslastung als Anteil von CPU, Speicher und Platte `/` und die Zeit der letzten Abfrage. Alarme, letztes Backup und offene Updates zeigen "nicht verfügbar": Die Hosts haben dafür noch keine Frage.

- **erreichbar**: Die letzte Abfrage wurde beantwortet.
- **noch nicht abgefragt**: Seit dem Start des Host-Dienstes ist keine Abfrage fertig geworden.
- **nicht erreichbar**, mit Ursache: keine Verbindung, Host-Key geändert, Zugang abgewiesen, ungültige Antwort oder keine Antwort.

Der Host-Dienst fragt jeden Host alle 5 Minuten per SSH ab, mit dem Schlüssel dieses Hosts, und stellt nur feste Lesefragen: Version und Auslastung. Bevor er sich anmeldet, vergleicht er den Host-Key mit dem, der beim Koppeln gespeichert wurde. Weicht er ab, wird nichts gesendet.

- {enter} öffnet die Ansicht des markierten Hosts: den Zustand mit Ursache und nächstem Schritt, die Messwerte (Kerne, Last, Speicher, Swap, Dateisysteme) und die Kopplung mit Adresse, Port, Typ und Fingerabdruck des Host-Keys, der Kennung dieser Leitstelle auf dem Host, der Rolle und der Zeit der Kopplung.
- {reload} fragt die Hosts sofort ab und wartet auf ihre Antworten. Die Liste bleibt dabei bedienbar.
- {search} filtert die Liste, {back} schließt die Ansicht oder löscht den Filter.

Eine leere Liste heißt, dass noch kein Host gekoppelt ist. Koppele einen unter Host > Leitstellen mit "mit Host koppeln": Den Einladungstext gibt dir der Host, du fügst ihn dort ein.

{menu} wechselt den Bereich, {quit} beendet.

Einzelheiten: `qhost help areas`, `qhost control hosts --help`.
