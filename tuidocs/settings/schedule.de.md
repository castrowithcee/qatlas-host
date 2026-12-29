---
title: Zeitplan
keywords: [Zeitplan, Anker, Abstand, Tage, Dauer, Zeitzone, Backup, Deployment, Updates des Hosts, Host-Fenster]
---
# Zeitplan

Dieser Abschnitt ist der Zeitplan des Hosts, mit oder ohne Deployment. Er hat drei Plätze im Abstand: Backup am Anker, Deployment und Updates des Hosts. Ein Platz ohne Aufgabe zeigt noch nicht eingerichtet. Ist der Zeitplan nicht lesbar, etwa ohne die Gruppe `qhost`, nennt der Abschnitt den Grund und bietet kein Feld an.

Die Felder sind:

- Anker (HH:MM, Beginn des Backups) und Abstand (15m bis 8h zwischen zwei Plätzen).
- Tage (daily oder Wochentage wie mon,thu) für jeden Platz.
- Dauer (1m bis 12h) des Platzes Deployment und Zeitzone (local oder ein IANA-Name).

Darunter stehen die drei Plätze mit Beginn, Tagen und Zustand. {save} fragt mit altem und neuem Wert nach. Nur geänderte Werte werden gesendet. Das Wartungsfenster des Hosts folgt dem Platz Deployment innerhalb von Sekunden.

Details: `qhost schedule --help`.
