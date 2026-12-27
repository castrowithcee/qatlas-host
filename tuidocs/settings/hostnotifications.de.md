---
title: Host-Kanäle
keywords: [Host, Kanäle, Tresor, Passphrase, Wiederherstellungsschlüssel, gesperrt, Benachrichtigungen, Webhook, Slack, Telegram, SMTP, Ereignisse, Test]
---
# Host-Kanäle

Dieser Reiter listet die Benachrichtigungskanäle des Hosts selbst. Sie gehören dem Host-Dienst und funktionieren auf einem Host ohne Deploy-Dienst. Die Kanäle eines Deploy-Dienstes stehen unter Benachrichtigungen.

- {up} und {down} wählen einen Kanal.
- {new} legt einen Kanal an, {edit} ändert den gewählten, {test} sendet eine Testnachricht darüber und {delete} entfernt ihn mit seinen gespeicherten Geheimnissen. Formulare und Fragen sind die von Benachrichtigungen, ebenso die Regel, wann eine Nachricht geht: Wichtiges sofort, der Rest 5 Minuten gesammelt in einer Tabelle, ein Webhook eine Nachricht je Ereignis.
- Ein Kanal des Hosts kann außer den Ereignissen von Benachrichtigungen auch reboot-required, change-taken-back, oom-killed, service-failed, service-recovered, resource-warning, resource-critical, resource-resolved und station-action wählen. reboot-required: Der Host braucht einen Neustart, um bereits eingespielte Updates zu nutzen. Es wird einmal für jeden Anlass gesendet, mit den Paketen, die ihn verlangen. Neu gestartet wird unter Host > Updates. change-taken-back: Eine Änderung mit Frist wurde nicht rechtzeitig aus einer neuen Anmeldung bestätigt und zurückgenommen. Es geht sofort, ebenso die Meldung, dass die Rücknahme scheiterte. oom-killed: Der Kernel hat ein Programm beendet, weil der Speicher voll war, mit Zeit, Programm und dem Dienst, in dem es lief. service-failed: Ein Systemdienst ist fehlgeschlagen. service-recovered: Er ist nicht mehr fehlgeschlagen. Diese drei gehen sofort raus, auch an einen Kanal, der sonst sammelt, und die Übersicht zeigt sie, bis sie vorbei sind. resource-warning: Platz oder Inodes eines Dateisystems, Speicher mit Swap oder die CPU-Last blieben für die eingestellte Dauer über ihrer Warnschwelle, oder eine Platte wird voraussichtlich innerhalb des Horizonts voll. Es gibt eine Meldung je Lage, mit Wert, Schwelle und Zeit. resource-critical: dasselbe für die kritische Schwelle, es geht sofort raus. resource-resolved: Die Lage ist vorbei, und eine Warnung, die noch auf das Senden wartete, wird aus der Sammelstelle genommen. Die Schwellen stellst du unter Überwachung > Alarme ein. station-action: Eine Control station hat auf diesem Host eine Aktion ohne Freigabe ausgeführt, wie du es ihr erlaubt hast. Die Nachricht nennt die Control station, die Aktion, den Dienst und den Ausgang, sie wird gesammelt. break-in-reaction: was Qatlas Host bei einem Einbruchsverdacht selbst getan hat, mit dem Ende einer Sperre und wie man sie aufhebt. Es kommt nur, solange die automatische Reaktion unter Sicherheit > Auffälligkeiten an ist, und geht sofort raus. Ein Kanal des Hosts, der bisher break-in-suspicion gewählt hat, bekommt es ebenfalls. Ein Kanal, der bisher alle Ereignisse bekam, bekommt diese weiterhin, aber nicht proposal-submitted, das ein Kanal nur bekommt, wenn er es wählt.
- Ohne root zeigt die Frage den Befehl `sudo qhost notify`, der läuft. Ein Vorschlag eines Agenten für einen Kanal des Hosts wird unter Host > Vorschläge freigegeben.
- {reload} liest die Liste neu.

Die geheimen Teile eines Kanals sind verborgen und werden nie wieder angezeigt.

## Tresor

Die Zeile über der Liste zeigt den Tresor, der die Zugangsdaten des Host-Dienstes verschlüsselt, etwa die geheimen Teile dieser Kanäle.

- Ohne Tresor und mit unverschlüsselt gespeicherten Zugangsdaten sagt das eine Karte, wie bei einem gesperrten Tresor. {vault} richtet den Tresor ein: Du wählst zweimal eine Passphrase und ob der Host-Dienst den Tresor nach einem Neustart selbst öffnet, mit einem Maschinenschlüssel, den nur root liest, oder nur ein Mensch (streng). Der Wiederherstellungsschlüssel erscheint einmal im Ergebnis. Bewahre ihn dort auf, wo der Server ihn nicht hat.
- Ein gesperrter Tresor heißt: Die Kanäle des Hosts können nicht senden. {vault} öffnet ihn mit Passphrase oder Wiederherstellungsschlüssel, in ein verdecktes Feld eingefügt und direkt weitergereicht, nie auf dem Server gespeichert.
- Bei offenem Tresor wechselt {vault} zwischen Maschinenschlüssel und strengem Weg, ändert die Passphrase oder ersetzt den Wiederherstellungsschlüssel. Jedes fragt die Passphrase ab.
- Solange der Tresor noch einen X25519-Schlüssel hält, sagt das ein Hinweis, und {vault} bietet Schlüssel erneuern an: Es fragt die Passphrase ab, ersetzt den Wiederherstellungsschlüssel, der einmal erscheint, und, außer im strengen Modus, den Maschinenschlüssel. Danach verschwindet der Hinweis.
- Ohne root zeigt die Frage den Befehl `sudo qhost vault`, der läuft.

Details: `qhost help host-vault`, `man qhost-vault`.

Details: `qhost help notifications`, `man qhost-notify`.
