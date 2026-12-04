---
title: Wartungsfenster
keywords: [Wartungsfenster, Tage, Beginn, Dauer, Zeitzone, Host-Fenster, eigenes Fenster]
---
# Wartungsfenster

Dieser Reiter ist das Formular des Host-Fensters, dem jeder Dienst ohne eigenes Fenster folgt. Darüber stehen die nächste Öffnung, die letzte Arbeit und eine Warnung, dazu jeder Dienst mit eigenem Fenster oder einer, der nicht gelesen werden kann.

- Die Felder sind Tage (daily oder Wochentage wie mon,thu), Beginn (HH:MM), Dauer (1m bis 12h) und Zeitzone (local oder ein IANA-Name). Die Eingabe beginnt nach ↓ oder einem Klick ins Formular, oder mit {edit}.
- {next} und {prev} wechseln zwischen den Feldern, {save} prüft das Formular und fragt mit altem und neuem Wert nach, {back} verwirft die Änderungen und kehrt zur Reiterzeile zurück. Mit ungespeicherten Änderungen fragt es zuerst. {yes} bestätigt, {no} bricht ab.
- {new} öffnet Eigenes Fenster der gewählten Instanz mit denselben Feldern. Es fragt zuerst, wenn das Host-Fenster-Formular ungespeicherte Änderungen hält.
- {delete} fragt, ob die Instanz wieder dem Host-Fenster folgen soll.
- {instance} wählt die Instanz für das eigene Fenster, wo mehrere Dienste existieren.
- {reload} liest die Fenster neu.

Solange ein Fenster offen ist, zeigt der Kopf die Marke Wartung aktiv (schmal: Wartung). Ein geschlossenes Fenster zeigt keine Marke.

Ein Stack, dessen Registry Anfragen begrenzt oder nicht erreichbar ist, wird im offenen Fenster nach den übrigen erneut gefragt, mit wachsendem Abstand bis 15 Minuten.

Nur geänderte Werte werden gesendet. Ein Formular ohne Änderung wird abgewiesen.
Eine Instanz ohne eigenes Fenster bekommt bei {delete} nur den Hinweis darauf.

Details: `qhost help maintenance-window`, `man qhost-window`.
