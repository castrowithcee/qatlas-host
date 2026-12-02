---
title: Stack-Details
keywords: [Stack-Details, Versionen, Backups, Geheimnisse, Webhooks, Freigaben, Update-Regeln]
---
# Stack-Details

Die Details sind die Ansicht eines Stacks, kein Bereich. Sie zeigen den Stack, den du in Stacks mit {enter} oder in Container und Läufe mit {stackdetail} gewählt hast: Modus, Zustand und Befunde, dann je ein Feld für Image-Versionen, Container, Changelog, Geheimnisse, Webhooks, Freigaben, Backups, Größe, Letzte Läufe und Funktionen. Markierungen für einen gestoppten Stack, fehlende Datenordner, einen Ausfall, eine Reparatur, eine Beobachtung (Restzeit, Ende, Versionen von und auf und was ein Ausfall bewirkt) und übersprungene Versionen stehen über den Feldern, solange sie zutreffen.

Blättere mit {up}, {down}, {pageup}, {pagedown}, {first} und {last}. Das Feld Größe zeigt die letzte Messung der Datenordner, Volumes und Images, das erwartete Backup, den freien Platz am Ablageort der Backups und die Zeit der Messung und warnt, wenn dieser Platz unter dem erwarteten Backup liegt. Es erscheint, sobald der Dienst den Stack gemessen hat. {reload} liest alles neu. {back} führt zurück in den Bereich, aus dem du sie geöffnet hast.

Diese Tasten öffnen ein Formular, eine Liste oder eine Frage. Vor ihrer Antwort ändert sich nichts:

- {edit} setzt die Update-Regeln.
- {backupform} setzt das Backup.
- {composeform} setzt die Compose-Dateien.
- {checkform} setzt die Prüfung.
- {removesettings} entfernt alle Einstellungen des Stacks.
- {datadirs} legt die fehlenden Datenordner an. Es wirkt nur, solange das Feld welche nennt.
- {new} setzt ein Geheimnis und {delete} löscht eines.
- {restore} spielt ein älteres Backup ein.
- {rollback} geht auf den Stand vor dem letzten Update zurück. Es braucht einen erfolgreichen Update-Lauf.
- {promote} übernimmt die Versionen eines anderen Stacks.
- {hookadd} und {hookremove} verwalten Webhooks. Sie wirken, sobald ein Webhook-Empfänger eingerichtet ist.
- {grantadd} und {grantremove} verwalten Freigaben.
- {containerlogs} öffnet das Log der Container und {files} die Dateien des Stack-Ordners.
