---
title: Wartungsfenster
keywords: [Wartungsfenster, Host-Fenster, eigenes Fenster, Instanz]
---
# Wartungsfenster

Diese Seite zeigt für jeden Deploy-Dienst das Fenster, das für ihn gilt, und ob es das Host-Fenster oder ein eigenes ist, mit nächster Öffnung, letzter Arbeit und Warnung. Ein Dienst, dessen Fenster nicht gelesen werden kann, nennt den Grund.

Das Host-Fenster folgt dem Platz Deployment des Zeitplans und wird unter Einstellungen > Zeitplan geändert. Diese Seite setzt ein eigenes Fenster für eine Instanz und lässt sie wieder dem Host-Fenster folgen.

- {new} öffnet Eigenes Fenster der gewählten Instanz mit Tage (daily oder Wochentage wie mon,thu), Beginn (HH:MM), Dauer (1m bis 12h) und Zeitzone (local oder ein IANA-Name). {save} fragt mit altem und neuem Wert nach, {back} verwirft die Änderungen.
- {delete} fragt, ob die Instanz wieder dem Host-Fenster folgen soll.
- {instance} wählt die Instanz, wo mehrere Dienste existieren.
- {reload} liest die Fenster neu.

Solange ein Fenster offen ist, steht bei den Zuständen die Marke Wartung aktiv (schmal: Wartung). Ein geschlossenes Fenster zeigt keine Marke.

Ein Stack, dessen Registry Anfragen begrenzt oder nicht erreichbar ist, wird im offenen Fenster nach den übrigen erneut gefragt, mit wachsendem Abstand bis 15 Minuten.

Nur geänderte Werte werden gesendet. Ein Formular ohne Änderung wird abgewiesen.
Eine Instanz ohne eigenes Fenster bekommt bei {delete} nur den Hinweis darauf.

Details: `qhost help maintenance-window`, `man qhost-window`.
