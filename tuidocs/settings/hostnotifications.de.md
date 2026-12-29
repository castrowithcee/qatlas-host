---
title: Host-Kanäle
keywords: [Host, Kanäle, Tresor, Passphrase, Wiederherstellungsschlüssel, gesperrt, Benachrichtigungen, Webhook, Slack, Telegram, SMTP, Ereignisse, Test]
---
# Host-Kanäle

Dieser Abschnitt der Einstellungen listet die Benachrichtigungskanäle des Hosts selbst. Sie gehören dem Host-Dienst und funktionieren auf einem Host ohne Deploy-Dienst. Die Kanäle eines Deploy-Dienstes stehen unter Deployment > Benachrichtigungen.

- {up} und {down} wählen einen Kanal. {left} führt zurück zu den Abschnitten. Die Schaltflächen über der Liste führen ihre Aktionen mit einem Klick aus, egal wo der Fokus ist. Ihre Tasten wirken, solange die Liste den Fokus hat. Das Kontextmenü eines Kanals enthält die Aktionen, die auf ihn wirken.
- {new} legt einen Kanal an, {edit} ändert den gewählten, {test} sendet eine Testnachricht darüber und {delete} entfernt ihn mit seinen gespeicherten Geheimnissen. Formulare und Fragen sind die von Benachrichtigungen, ebenso die Regel, wann eine Nachricht geht: Wichtiges sofort, der Rest 5 Minuten gesammelt in einer Tabelle, ein Webhook eine Nachricht je Ereignis.
- Ein Kanal des Hosts kann außer den Ereignissen von Benachrichtigungen auch die Ereignisse des Hosts selbst wählen. Sie stehen unter Ereignisse des Hosts.
- Ohne root zeigt die Frage den Befehl `sudo qhost notify`, der läuft. Ein Vorschlag eines Agenten für einen Kanal des Hosts wird unter Host > Vorschläge freigegeben.
- {reload} liest die Liste neu. {search} durchsucht das ganze Fenster der Einstellungen, nicht diese Liste.

Die geheimen Teile eines Kanals sind verborgen und werden nie wieder angezeigt.

## Ereignisse des Hosts

Nur ein Kanal des Hosts kann diese Ereignisse wählen. Die mit „sofort“ gehen sofort raus, auch an einen Kanal, der sonst sammelt. Die anderen werden wie der Rest gesammelt.

- **reboot-required**: Der Host braucht einen Neustart, um bereits eingespielte Updates zu nutzen. Es wird einmal für jeden Anlass gesendet, mit den Paketen, die ihn verlangen. Neu gestartet wird unter Host > Updates.
- **change-taken-back** (sofort): Eine Änderung mit Frist wurde nicht rechtzeitig aus einer neuen Anmeldung bestätigt und zurückgenommen. Auch die Meldung, dass die Rücknahme scheiterte, geht sofort raus.
- **station-action**: Eine Control station hat auf diesem Host eine Aktion ohne Freigabe ausgeführt, wie du es ihr erlaubt hast. Die Nachricht nennt die Control station, die Aktion, den Dienst und den Ausgang.
- **oom-killed** (sofort): Der Kernel hat ein Programm beendet, weil der Speicher voll war, mit Zeit, Programm und dem Dienst, in dem es lief.
- **service-failed** (sofort): Ein Systemdienst ist fehlgeschlagen. **service-recovered** (sofort): Dieser Dienst ist nicht mehr fehlgeschlagen. Die Übersicht zeigt beide und oom-killed, bis sie vorbei sind.
- **resource-warning**: Platz oder Inodes eines Dateisystems, Speicher mit Swap oder die CPU-Last blieben für die eingestellte Dauer über ihrer Warnschwelle, oder eine Platte wird voraussichtlich innerhalb des Horizonts voll. Es gibt eine Meldung je Lage, mit Wert, Schwelle und Zeit. Die Schwellen stellst du unter Überwachung > Alarme ein. **resource-critical** (sofort): dasselbe für die kritische Schwelle. **resource-resolved**: Die Lage ist vorbei. Eine Warnung, die noch auf das Senden wartete, wird aus der Sammelstelle genommen.
- **login-new-origin** (sofort): Jemand hat sich über SSH von einer Adresse angemeldet, von der noch nie eine Anmeldung kam.
- **login-root** (sofort): Jemand hat sich als root oder mit einem anderen Konto mit Root-Rechten angemeldet.
- **login-failures**: Von einer Adresse sind innerhalb von 10 Minuten 10 Anmeldungen über SSH fehlgeschlagen.
- **admin-added** (sofort): Ein Konto gehört neu zu den Administratoren. **ssh-key-added** (sofort): Ein Konto hat einen neuen SSH-Schlüssel, mit dem man sich anmelden kann. Die Nachricht nennt den Fingerabdruck, nie den Schlüssel.
- **root-access-added** (sofort): Es gibt ein neues Konto mit Root-Rechten oder eine neue Bibliothek, die jedes Programm lädt.
- **break-in-suspicion** (sofort): Jemand hat sich über SSH angemeldet, nachdem es viele Fehlversuche gab oder seine Adresse gesperrt war. Was du tun kannst, steht unter Sicherheit > Auffälligkeiten.
- **break-in-reaction** (sofort): was Qatlas Host bei einem Einbruchsverdacht selbst getan hat, mit dem Ende einer Sperre und wie man sie aufhebt. Es kommt nur, solange die automatische Reaktion unter Sicherheit > Auffälligkeiten an ist. Ein Kanal des Hosts, der bisher break-in-suspicion gewählt hat, bekommt es ebenfalls.
- **autostart-added**: Ein Dienst, Timer oder Cronjob ist neu oder geändert, und weder ein Paket noch Qatlas Host hat ihn eingerichtet. Solange ein Einbruchsverdacht offen ist, geht es sofort raus.
- **program-changed** (sofort): Der tägliche Vergleich hat Programmdateien gefunden, die nicht mehr zu ihrem Paket passen.
- **system-files-changed** (sofort): Die tägliche Prüfung hat neue, geänderte oder gelöschte Systemdateien gefunden, und weder ein Update noch Qatlas Host war es. Es kommt nur, wenn das Rezept `aide` installiert ist.
- **port-opened**: Ein Programm lauscht auf einem neuen Port, den andere erreichen können.
- **security-alert** (sofort): Die Sicherheitsprüfung des Hosts hat einen neuen kritischen Befund, etwa eine fehlende Firewall. **security-finding**: Die Sicherheitsprüfung hat einen neuen wichtigen Befund oder Hinweis.
- **backup-failed** (sofort): Das regelmäßige Backup des Hosts ist nicht gut ausgegangen. Die Nachricht nennt das Ziel und den gescheiterten Schritt. **backup-done**: Das regelmäßige Backup ist gut ausgegangen, mit Dauer und Größe.
- **backup-check-failed** (sofort): Die wöchentliche Prüfung der Backups hat einen Fehler gefunden, eine Wiederherstellung könnte also scheitern.

Ein Kanal, der bisher alle Ereignisse bekam, bekommt diese weiterhin, aber nicht proposal-submitted, das ein Kanal nur bekommt, wenn er es wählt.

## Tresor

Die Zeile über der Liste zeigt den Tresor, der die Zugangsdaten des Host-Dienstes verschlüsselt, etwa die geheimen Teile dieser Kanäle.

- Ohne Tresor und mit unverschlüsselt gespeicherten Zugangsdaten sagt das eine Karte, wie bei einem gesperrten Tresor. {vault} richtet den Tresor ein: Du wählst zweimal eine Passphrase und ob der Host-Dienst den Tresor nach einem Neustart selbst öffnet, mit einem Maschinenschlüssel, den nur root liest, oder nur ein Mensch (streng). Der Wiederherstellungsschlüssel erscheint einmal im Ergebnis. Bewahre ihn dort auf, wo der Server ihn nicht hat.
- Ein gesperrter Tresor heißt: Die Kanäle des Hosts können nicht senden. {vault} öffnet ihn mit Passphrase oder Wiederherstellungsschlüssel, in ein verdecktes Feld eingefügt und direkt weitergereicht, nie auf dem Server gespeichert.
- Bei offenem Tresor wechselt {vault} zwischen Maschinenschlüssel und strengem Weg, ändert die Passphrase oder ersetzt den Wiederherstellungsschlüssel. Jedes fragt die Passphrase ab.
- Solange der Tresor noch einen X25519-Schlüssel hält, sagt das ein Hinweis, und {vault} bietet Schlüssel erneuern an: Es fragt die Passphrase ab, ersetzt den Wiederherstellungsschlüssel, der einmal erscheint, und, außer im strengen Modus, den Maschinenschlüssel. Danach verschwindet der Hinweis.
- Ohne root zeigt die Frage den Befehl `sudo qhost vault`, der läuft.

Details: `qhost help host-vault`, `man qhost-vault`.

Details: `qhost help notifications`, `man qhost-notify`.
