---
title: Fragen zum Editor
keywords: [Editor, bearbeiten, Prüfung, Auslagerung, ersetzen, binär]
---
# Fragen zum Editor

Eine Datei im Dateibrowser zu bearbeiten übergibt das Terminal an einen externen Editor auf einer Kopie des Textes. Drei Fragen können dabei auftauchen.

- Unbekannter Editor: qhost kann dessen mögliche Sicherungs- oder Auslagerungsdateien nicht entfernen. {yes} öffnet ihn trotzdem, {no} bricht ab, und nichts wird geöffnet.
- Prüfung fehlgeschlagen: Der Text passt nicht zu seinem Format. Die Frage nennt die Datei, das Format und, wo bekannt, die Zeile. Es wurde nichts geschrieben. {yes} öffnet den Editor erneut, {no} verwirft die Änderung.
- Durch Datei ersetzen: Die Datei ist binär oder größer als 1 MiB, deshalb öffnet der Editor sie nicht. {yes} lässt dich im Browser eine andere Datei des Hosts wählen, {enter} nimmt die markierte Datei, und eine Frage mit dem genauen sudo-Befehl folgt. Bis 10 MiB behält das Journal den alten Inhalt für das Rückgängigmachen, eine größere Datei wird nach einer roten Frage endgültig ersetzt. {no} bricht ab.

Besteht die Prüfung, geht die Änderung als Frage mit dem genauen sudo-Befehl weiter.

Ein Speichern im Dateibrowser eines Stack-Ordners committet nichts: Die Meldungszeile sagt, dass es noch nicht committet ist, und nennt {commit}, das den Ordner nach einer Frage committet.
