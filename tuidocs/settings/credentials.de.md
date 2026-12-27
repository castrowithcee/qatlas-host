---
title: Zugangsdaten
keywords: [Zugangsdaten, Registry, Login, Token, GitHub, Instanz]
---
# Zugangsdaten

Dieser Reiter listet die gespeicherten Zugangsdaten mit Name und Speicherzeit: Registry-Logins und das GitHub-Token für Changelogs. Ihr Wert wird nie wieder angezeigt.

- {up} und {down} wählen einen Eintrag.
- {new} öffnet das Formular Zugangsdaten setzen: Art der Zugangsdaten, dann Registry-Host und Registry-Benutzer bei einem Registry-Login und das verborgene Token. {next} und {prev} wechseln zwischen den Feldern, {enter} öffnet die Liste der Arten, {save} prüft das Formular und fragt nach, {back} verwirft es. Zugangsdaten gleichen Namens werden ersetzt.
- {delete} fragt, ob die gewählten Zugangsdaten gelöscht werden. {yes} löscht, {no} bricht ab.
- {instance} wählt den Deploy-Dienst, dessen Zugangsdaten der Reiter zeigt.
- {reload} liest die Liste neu.

{instance} erscheint nur, wo mehrere Dienste existieren. Gibt es keinen Standard, wähle zuerst, denn die Tasten wirken auf die gezeigte Instanz.
Gelöschte Zugangsdaten sind nicht wiederherstellbar, und Qatlas Host arbeitet für diesen Dienst danach anonym.

Details: `qhost help credentials`, `man qhost-credential`.
