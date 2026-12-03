---
title: Stack-Details
keywords: [Stack-Details, Versionen, Backups, Webhooks, Freigaben, Update-Regeln]
---
# Stack-Details

Die Details sind die Ansicht eines Stacks, kein Bereich. Sie zeigen den Stack, den du in Stacks mit {enter} oder in Container und Läufe mit {stackdetail} gewählt hast: seinen Modus, Zustand und seine Befunde, dann je ein Feld für Image-Versionen, Container, Changelog, Secrets, Webhooks, Freigaben, Backups, Größe, Letzte Läufe und Funktionen. Markierungen über den Feldern zeigen, solange sie zutreffen, einen gestoppten Stack, fehlende Datenordner, einen Ausfall, eine Reparatur, eine Beobachtung und übersprungene Versionen.

- {up}, {down}, {pageup}, {pagedown}, {first} und {last} blättern. {reload} liest alles neu. {back} führt zurück in den Bereich, aus dem du sie geöffnet hast.

Diese Tasten öffnen ein Formular, eine Liste oder eine Frage. Vor der Antwort ändert sich nichts:

- {edit} legt die Update-Regeln fest. {backupform} legt das Backup fest. {composeform} legt die Compose-Dateien fest. {checkform} legt die Prüfung fest.
- {updatemajor} aktualisiert einmalig auf die neueste Major-Version. Es geht nur, solange eine neuere Major-Version bekannt ist. Die Obergrenze bleibt.
- {removesettings} entfernt alle Einstellungen des Stacks.
- {datadirs} legt die fehlenden Datenordner an. Es wirkt nur, solange das Feld welche listet.
- {new} setzt ein Secret und {delete} löscht eines.
- {update} aktualisiert den Stack innerhalb seiner Obergrenze. Es wirkt nur, solange ein Update verfügbar ist.
- {check} fragt die Registries für diesen Stack ab. Es ändert nichts am Stack.
- {restore} stellt ein älteres Backup wieder her.
- {rollback} geht auf den Stand vor dem letzten Update zurück. Es braucht einen erfolgreichen Update-Lauf.
- {promote} übernimmt die Versionen eines anderen Stacks.
- {hookadd} und {hookremove} verwalten Webhooks. Sie wirken, sobald ein Webhook-Empfänger eingerichtet ist.
- {grantadd} und {grantremove} verwalten Freigaben.
- {containerlogs} öffnet das Log der Container und {files} die Dateien des Stack-Ordners.

Das Feld Größe warnt, wenn der freie Platz, an dem Backups liegen, unter dem erwarteten Backup liegt. Es erscheint, sobald der Dienst den Stack gemessen hat.

Details: `qhost help stack-settings`, `qhost help backups`
