---
title: Verlauf der Auslastung
keywords: [Verlauf, Auslastung, Aufbewahrung, Last, Einstellungen, Allgemein, sudo]
---
# Verlauf der Auslastung

Die Frage gehört zu den Feldern Verlauf der Auslastung unter Einstellungen, Allgemein. Sie schalten den Verlauf der Host-Last an oder aus und legen fest, wie lange Rohwerte, Minuten und Stunden behalten werden. Jede gröbere Stufe hält mindestens so lange wie die feinere.

- Ausgeschaltet misst und schreibt der Host-Dienst sofort nicht mehr. Vorhandene Daten bleiben, bis sie älter als ihre Aufbewahrung sind, dann werden sie gelöscht.
- Eine kürzere Aufbewahrung löscht das Überzählige innerhalb der Stunde.
- Ja führt den gezeigten sudo-Befehl aus, und der Host-Dienst folgt sofort. Lehnt er einen Wert ab, erscheint seine Meldung.
- {yes} führt es aus. {no} bricht ab.
