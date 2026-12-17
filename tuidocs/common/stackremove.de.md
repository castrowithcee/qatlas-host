---
title: Einen Stack entfernen
keywords: [Entfernen, Löschen, Stack, Volume, Daten, Port, Firewall, Bestätigen]
---
# Einen Stack entfernen

Das entfernt einen Stack endgültig, mit seinen Daten. Es lässt sich nicht rückgängig machen: Die Daten, die Volumes und die Backups vor Updates werden gelöscht, und nichts bringt sie zurück. Es wird in Stacks und in den Stack-Details mit {stackremove} angeboten, auch für einen Stack, dessen Ordner das Repository schon verlassen hat. Ein Stack einer rootless Engine wird abgelehnt: Unterstützt wird nur die System-Engine.

Es geht in Schritten, und jeder lässt sich abbrechen:

- Eine Frage liest zuerst den Plan mit `qhost stack remove --plan`. Das ändert nichts.
- Ein Blatt zeigt, was entfernt wird, welche nicht committeten Änderungen verloren gehen, was bleibt und welche Ports offen sind. Hält etwas den Stack vom Entfernen ab, nennt das Blatt es, und das Entfernen wird nicht angeboten.
- {yes} auf dem Blatt führt zum Formular. Tippe dort den Namen des Stacks. Nur der genaue Name gibt das Formular frei. Jeder Port, den kein anderer Stack veröffentlicht, hat eine eigene Auswahl, voreingestellt auf offen bleiben.
- Die letzte Frage zeigt den genauen Befehl, `sudo qhost stack remove` mit dem Namen, dem Fingerabdruck des Plans und jedem Port, der geschlossen wird. {yes} führt ihn aus.

Was entfernt wird: die Container, die Volumes und Netzwerke des Stacks, sein Ordner mit den Daten und secrets.env, seine Einstellungsdatei in einem Commit, der gepusht wird, seine Routen, Webhooks, Freigaben, Dumps und Backups vor Updates. Was bleibt: die Läufe mit ihren Logs, die Git-Historie, die Stände auf Backup-Zielen, Images und Volumes oder Pfade, die andere nutzen.

Bricht das Entfernen auf halbem Weg ab, nennt eine Frage die Teile, die nicht erledigt sind, und bietet denselben Befehl noch einmal an. Er plant nur, was übrig ist.

Details: `qhost help stack-removal`, `man qhost-stack-remove`.
