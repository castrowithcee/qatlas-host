---
title: Wartungsfenster
keywords: [Wartungsfenster, Zeitplan, Anker, Abstand, Tage, Beginn, Dauer, Zeitzone, Host-Fenster, eigenes Fenster]
---
# Wartungsfenster

Dieser Reiter ist das Formular des Host-Fensters, dem jeder Dienst ohne eigenes Fenster folgt. Darüber stehen der Zeitplan des Hosts, die nächste Öffnung, die letzte Arbeit und eine Warnung, dazu jeder Dienst mit eigenem Fenster oder einer, der nicht gelesen werden kann.

Der Zeitplan hat drei Plätze im Abstand: Backup am Anker, Deployment (das Host-Fenster) und Updates des Hosts. Ein Platz ohne Aufgabe zeigt noch nicht eingerichtet. Ist der Zeitplan nicht lesbar, etwa ohne die Gruppe qhost, nennt der Reiter den Grund und zeigt das Host-Fenster wie bisher.

- Die Felder sind Tage (daily oder Wochentage wie mon,thu), Beginn (HH:MM, das Deployment), Dauer (1m bis 12h), Zeitzone (local oder ein IANA-Name) und bei lesbarem Zeitplan Anker (HH:MM, das Backup) und Abstand (15m bis 8h). Die Eingabe beginnt nach ↓ oder einem Klick ins Formular, oder mit {edit}.
- Der Beginn verschiebt den Anker, daher geht eine Änderung des Beginns nicht zugleich mit einer des Ankers oder Abstands.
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
