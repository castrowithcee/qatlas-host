---
title: Benutzer löschen
keywords: [Benutzer löschen, Home, Mail-Spool]
---
# Benutzer löschen

Das Formular fragt, was mit dem Home des markierten Benutzers geschieht.

- Home und Dateien behalten: die Vorgabe.
- Home und Mail-Spool löschen: entfernt das Home und alle seine Dateien. Die Frage nennt, was das Home sonst berührt, etwa einen Systempfad oder das Home eines anderen Benutzers.
- {left} und {right} wechseln die Auswahl.
- {save} führt zur roten Frage mit den Befehlen. {yes} führt sie mit sudo aus, {no} verwirft sie.
- {back} verwirft das Formular.

Nur das Löschen, das das Home behält, lässt sich später auf dem Reiter Änderungen rückgängig machen. Ein Benutzer mit laufenden Prozessen wird zuerst gesperrt und seine Prozesse werden beendet, was sich nicht rückgängig machen lässt: Die rote Frage listet die Prozesse und die drei Befehle, und jeder Schritt ist ein eigener Eintrag auf dem Reiter Änderungen. Ein Benutzer mit Deploy-Instanz, linger oder eigener Container-Engine wird abgelehnt.

Details: `qhost help host-tui`, `man qhost-host-user`.
