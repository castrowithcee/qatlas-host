---
title: Leitstelle
keywords: [Leitstelle, Hosts, gekoppelt, erreichbar, nicht erreichbar, Host-Key, Fingerabdruck, Auslastung, Alarme]
---
# Leitstelle

Der Hauptpunkt für die Hosts, mit denen dieser Host gekoppelt ist. Er erscheint nur, solange der Zweckbereich control eingeschaltet ist (`sudo qhost area on control`). Die Liste liest nur. Außer Lesefragen sendet der Host-Dienst nur den neuen Schlüssel eines offenen Schlüsseltauschs (siehe unten) und die Vorschläge, die du in der Ansicht eines Hosts sendest (siehe Vorschläge).

Die Liste hat eine Zeile je Host: seinen Namen (die Adresse, mit Port, wenn er nicht 22 ist), seinen Zustand, die Version von qhost, die Auslastung als Anteil von CPU, Speicher und Platte `/` und die Zeit der letzten Abfrage. Alarme zeigt, wie viele Prozesse der Host in den letzten 24 Stunden wegen vollen Speichers beendet hat, oder "nicht verfügbar" bei einem Host älterer Version, der die Frage nicht beantwortet. Letztes Backup und offene Updates zeigen "nicht verfügbar": Die Hosts haben dafür noch keine Frage.

- **erreichbar**: Die letzte Abfrage wurde beantwortet.
- **noch nicht abgefragt**: Seit dem Start des Host-Dienstes ist keine Abfrage fertig geworden.
- **nicht erreichbar**, mit Ursache: keine Verbindung, Host-Key geändert, Zugang abgewiesen, ungültige Antwort oder keine Antwort.

Der Host-Dienst fragt jeden Host alle 5 Minuten per SSH ab, mit dem Schlüssel dieses Hosts, und stellt nur feste Lesefragen: Version, Auslastung und Alarme. Die Antwort zu den Alarmen enthält je Eintrag nur Zeit, Programm und Dienst, nichts weiter. Bevor er sich anmeldet, vergleicht er den Host-Key mit dem, der beim Koppeln gespeichert wurde. Weicht er ab, wird nichts gesendet.

Die Spalte Schlüsseltausch ist leer, solange jeder Host den aktuellen Schlüssel dieser Leitstelle hat, und zeigt "offen" für einen Host, der noch nur einen älteren annimmt, weil ihn ein Tausch des Schlüssels nicht erreicht hat. Die Liste sagt das dann über sich, und die Ansicht des Hosts wiederholt es im Feld Kopplung. Der Host-Dienst zieht einen solchen Host beim nächsten Kontakt nach, solange der Zweckbereich control an ist, und sendet dabei nur den öffentlichen Teil des neuen Schlüssels über den festen Befehl der Kopplung. Auch der nächste Tausch des Schlüssels unter Host > Leitstellen ({rekeystation}) zieht ihn nach. Beide Seiten halten jeden Tausch mit der Kennung der Leitstelle im Aktionslog fest, nie einen Schlüssel.

Bei Verlust des Schlüssels oder Verdacht auf fremde Hände hilft der Tausch nicht, denn wer den alten Schlüssel hat, könnte ihn ebenfalls tauschen. Entferne auf jedem Host diese Leitstelle unter Host > Leitstellen und koppele mit einem neuen Token neu.

- {enter} öffnet die Ansicht des markierten Hosts: den Zustand mit Ursache und nächstem Schritt, die Messwerte (Kerne, Last, Speicher, Swap, Dateisysteme), die Alarme mit Zeit, Programm und Dienst und die Kopplung mit Adresse, Port, Typ und Fingerabdruck des Host-Keys, der Kennung dieser Leitstelle auf dem Host, der Rolle, der Gruppe und der Zeit der Kopplung.
- {reload} fragt die Hosts sofort ab und wartet auf ihre Antworten. Die Liste bleibt dabei bedienbar. In der Ansicht eines Hosts liest es auch die Vorschläge neu.
- {search} filtert die Liste nach Host und Gruppenname, {back} schließt die Ansicht oder löscht den Filter.
- {ctlgroup} setzt den Host in eine Gruppe. Mit Gruppen steht die Liste in Abschnitten, siehe Gruppen.

Eine leere Liste heißt, dass noch kein Host gekoppelt ist. Koppele einen unter Host > Leitstellen mit "mit Host koppeln": Den Einladungstext gibt dir der Host, du fügst ihn dort ein.

{menu} wechselt den Bereich, {quit} beendet.

Einzelheiten: `qhost help areas`, `qhost control hosts --help`.
