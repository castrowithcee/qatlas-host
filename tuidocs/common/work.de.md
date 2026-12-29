---
title: Laufende Arbeit
keywords: [läuft, beschäftigt, Arbeit, Lauf, Update, Wartungsfenster, Fortschritt, Ergebnis, Statusleiste]
---
# Laufende Arbeit

Solange etwas läuft, zeigt die Statusleiste, oder der Kopf, wenn die Statusangaben oben stehen, es rechts mit einer drehenden Wartemarke: eine Aktion dieser Oberfläche mit ihrem Stack, eine Änderung einer Einstellung, einen Lauf oder eine andere Arbeit an einem Stack (etwa ein Backup) des Deploy-Dienstes, gleich wer sie gestartet hat, und die Arbeit des Wartungsfensters, die nennt, worauf sie wartet, solange eine andere aufwendige Aufgabe des Hosts läuft: ein anderes Fenster, ein Backup, ein Host-Update oder eine andere aufwendige Aufgabe. Jede zeigt ihre Laufzeit. Bei mehreren steht die erste da und die übrigen werden als +n gezählt. In Ruhe ist davon nichts zu sehen.

- {work} oder ein Klick auf die Marke öffnet diese Liste aller laufenden Arbeiten mit ihrer Laufzeit und den Enden, die noch angezeigt werden.
- {showlog} führt zur Fortschrittsansicht eines Updates oder eines Commits von Stacks, das diese Oberfläche gestartet hat, wo eines läuft.
- {no} und {enter} schließen die Liste.

Endet eine Arbeit, steht dort einige Sekunden, wie sie endete: erfolgreich, nicht bereit, gescheitert oder beendet, wo das Ergebnis nicht bekannt ist. Danach ist wieder Ruhe.

Solange Arbeit läuft, liest die Oberfläche den Zustand des Dienstes alle fünf Sekunden, sonst in ihrem üblichen Takt.
