---
title: Alarme
keywords: [Alarme, Ressourcen, Plattenplatz, Inodes, Speicher, Swap, CPU-Last, Vorhersage, Schwelle, Warnung, kritisch, Dauer, Benachrichtigung, sudo]
---
# Alarme

Der Host-Dienst misst Plattenplatz, Inodes, Speicher mit Swap und CPU-Last alle 10 Sekunden und warnt, bevor etwas ausgeht. Diese Seite zeigt die Schwellen und ändert sie. Sie liest sie ohne root vom Host-Dienst, und eine Änderung führt `sudo qhost host resource-alert-settings set` aus: Eine Frage zeigt den Befehl, und sudo fragt im Terminal nach deinem Passwort. Der Host-Dienst folgt sofort.

Was im Hintergrund geschieht:

- Jede Zeile hat eine Warn- und eine kritische Schwelle und eine Dauer. Eine Stufe gilt, sobald der Wert die ganze Dauer an der Schwelle oder darüber blieb, und sie endet, sobald er ebenso lange darunter blieb. Eine kurze Spitze löst darum nichts aus, und ein Wert, der um eine Schwelle pendelt, flattert nicht.
- Kritisch geht sofort an jeden Kanal des Hosts (Ereignis resource-critical). Eine Warnung geht über die Sammelstelle der Kanäle (resource-warning) und kann einige Minuten warten. Endet eine Lage, sagt es resource-resolved und nimmt eine Meldung heraus, die noch wartete. Ein Neustart des Host-Dienstes sendet eine bestehende Lage nicht erneut. Kanäle und Ereignisse stellst du unter Einstellungen > Host-Kanäle ein.
- Die Übersicht nennt die Lagen, die gerade gelten, mit Stufe, Gegenstand, Wert gegen Schwelle und seit wann.

Die Standards sind 85 Prozent Warnung und 95 Prozent kritisch für Plattenplatz und Inodes, mit 5 Minuten Dauer, 90 und 95 Prozent für Speicher mit Swap, mit 10 Minuten, und das 1,5- und 2-fache der Kernzahl für die CPU-Last, mit 15 Minuten. Schwellen in Prozent gehen bis 100, die Warnung bleibt unter der kritischen, und eine Dauer reicht von 0 Sekunden bis 24 Stunden, geschrieben als Dauer wie 10m oder 1h30m.

Plattenplatz und Inodes werden je Dateisystem für sich gemessen. Die Last ist die der letzten Minute geteilt durch die Zahl der Kerne: 1 heißt, jeder Kern ist ausgelastet.

Die Plattenvorhersage liest den Stundenverlauf jedes Dateisystems (Einstellungen > Allgemein hält ihn), schätzt aus dem Trend der letzten zwei Wochen, in wie vielen Tagen die Platte voll ist, und warnt, wenn das weniger Tage sind als der Horizont, standardmäßig 7, einstellbar von 1 bis 90. Kurze Spitzen verschieben den Trend nicht. Sie braucht mindestens zwei Tage Verlauf und ruht, solange der Verlauf aus ist.

- {up} und {down} markieren eine Zeile, {enter} oder {edit} ändert sie.
- {reload} liest die Einstellungen neu.

Ist die Einstellungsdatei des Host-Dienstes unbrauchbar, nennt die Seite sie. Bis sie repariert oder entfernt ist, läuft die Überwachung nicht.

Details: `qhost host resource-alert-settings --help`.
