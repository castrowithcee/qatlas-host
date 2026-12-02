---
title: Protokoll
keywords: [Protokoll, Aktionsprotokoll, Audit, Dienst]
---
# Protokoll

Die Seite zeigt das Aktionsprotokoll des Host-Dienstes, das neueste zuerst: Zeit, Benutzer, Aktion, Ergebnis und die zugehörige Änderung. Über der Liste sagt die Prüfung seiner Hash-Kette, ob das Protokoll intakt ist oder wo es bricht.

- {up} und {down} markieren einen Eintrag, {search} filtert die Liste. {back} hebt den Filter auf.
- {instance} wechselt zwischen dem Host-Dienst und den Deploy-Diensten, wo es mehr als einen gibt. Ein Deploy-Dienst zeigt stattdessen Funktion, Stack und Herkunft.
- {savelog} speichert die gezeigten Zeilen als Datei.
- {reload} liest das Protokoll neu.

Das Protokoll wird beim Öffnen der Seite gelesen, nach einer hier gemachten Änderung und bei {reload}, nie nach einem Takt.
Läuft der Host-Dienst nicht oder erreicht die Oberfläche ihn nicht, sagt die Seite das statt der Liste.

Details: `qhost help host-tui`, `man qhost-audit`.
