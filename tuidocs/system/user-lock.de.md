---
title: Benutzer sperren
keywords: [Benutzer sperren, Sitzungen, Prozesse]
---
# Benutzer sperren

Das Formular erscheint, wenn der markierte Benutzer laufende Prozesse hat. Es fragt, was mit ihnen geschieht.

- Offen lassen: die Vorgabe. Das Sperren verhindert neue Logins, laufende Sitzungen bleiben offen, bis sie enden.
- Beenden: Nach dem Sperren werden alle Prozesse des Benutzers beendet, zuerst per Abmeldung, dann mit SIGTERM. Das lässt sich nicht rückgängig machen. Ein Benutzer mit Deploy-Instanz, linger oder eigener Container-Engine wird abgelehnt.
- {left} und {right} wechseln die Auswahl.
- {save} führt zur Frage mit den Befehlen. {yes} führt sie mit sudo aus, {no} verwirft sie.
- {back} verwirft das Formular.

Das Beenden der Prozesse ist ein eigener Eintrag auf dem Reiter Änderungen, das Sperren bleibt rückgängig zu machen.

Details: `qhost help host-tui`, `man qhost-host-user`.
