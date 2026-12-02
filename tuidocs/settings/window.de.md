---
title: Wartungsfenster
keywords: [Wartungsfenster, Tage, Beginn, Dauer, Zeitzone, Host-Fenster, eigenes Fenster]
---
# Wartungsfenster

Dieser Reiter zeigt für jeden Deploy-Dienst das geltende Fenster, ob es jetzt offen ist, die nächste Öffnung und die letzte Arbeit. Eine Beschriftung nennt, ob es das Host-Fenster oder ein eigenes Fenster ist.

- {edit} öffnet Host-Fenster ändern. {new} öffnet Eigenes Fenster der gewählten Instanz. Beide haben die Felder Tage (daily oder Wochentage wie mon,thu), Beginn (HH:MM), Dauer (1m bis 12h) und Zeitzone (local oder ein IANA-Name).
- In den Formularen wechseln {next} und {prev} zwischen den Feldern, {save} prüft das Formular und fragt nach, {back} verwirft es. {yes} bestätigt, {no} bricht ab.
- {delete} fragt, ob die Instanz wieder dem Host-Fenster folgen soll.
- {instance} wählt die Instanz für das eigene Fenster, wo mehrere Dienste existieren.
- {reload} liest die Fenster neu.

Nur geänderte Werte werden gesendet. Ein Host-Fenster-Formular ohne Änderung wird abgewiesen.
Eine Instanz ohne eigenes Fenster bekommt bei {delete} nur den Hinweis darauf.

Details: `qhost help maintenance-window`, `man qhost-window`.
