---
title: Gruppen
keywords: [Gruppen, Mitglieder, sudo, docker, umbenennen, löschen]
---
# Gruppen

Die Liste zeigt die lokalen Gruppen mit GID und Mitgliedern.

- {up} und {down} markieren eine Gruppe, {search} filtert die Liste nach Name.
- {new} öffnet das Formular für eine neue Gruppe.
- {enter} oder {edit} öffnet die Mitglieder der markierten Gruppe.
- {rename} öffnet das Formular, das sie umbenennt.
- {delete} fragt, ob sie gelöscht wird. Die Frage kommt mit den Befehlen, und {yes} führt sie mit sudo aus.
- {reload} liest die Gruppen neu.

Eine Gruppe, die Primärgruppe eines Benutzers ist, lässt sich nicht löschen, und die Meldung nennt die Benutzer.
Mitglieder der Admin-Gruppe (sudo, unter RHEL wheel) erhalten Zugang zu Qatlas Host, und Mitglieder von docker nutzen Docker, praktisch gleichbedeutend mit root.

Details: `qhost help host-tui`, `man qhost-host-groups`.
