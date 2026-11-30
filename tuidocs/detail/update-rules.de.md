---
title: Update-Regeln eines Stacks
keywords: [Update-Regeln, Modus, Obergrenze, Auslöser, Tag-Filter, Changelog, Beobachtung]
---
# Update-Regeln eines Stacks

Dieses Formular legt fest, wie der Stack aktualisiert wird. Das Speichern ändert nur die Update-Regeln und lässt Backup, Prüfung und Compose-Dateien, wie sie sind. {save} prüft die Werte und öffnet eine Frage. Ihr {yes} erzeugt im Stack-Ordner einen Commit mit den neuen Regeln und pusht ihn, wenn der Ordner einen Remote hat. Die Regeln wirken ab dem nächsten Update. {no} oder {enter} bricht ab.

- {next} und {prev} wechseln zwischen den Feldern. {enter} wählt in einem Auswahlfeld einen Wert.
- Modus: automatisch aktualisiert im Wartungsfenster, manuell nur auf Anforderung.
- Obergrenze: der größte Versionssprung, der von selbst erfolgt, patch, minor oder major.
- Major-Sprung: stepwise geht eine Major-Version nach der anderen, direct springt zur neuesten.
- Beobachtung (Minuten): Ein Ausfall nach einem Update setzt es zurück. 0 ist aus, höchstens 1440.
- Auslöser: Wartungsfenster, Abfrage oder Nur Webhook. Der Abstand von 30 bis 86400 Sekunden gilt nur bei Abfrage.
- Übernahme-Quelle: der Stack, dessen Versionen standardmäßig übernommen werden. Leer für keine.
- Tag-Filter und Changelog-Repositories sind Listen. {enter} im Feld öffnet ihren Editor.
- {back} verwirft das Formular und fragt zuerst, wenn sich etwas geändert hat.

Im Editor fügt {new} einen Eintrag hinzu, {edit} ändert den unter dem Cursor, {delete} entfernt ihn und {back} schließt den Editor und schreibt die Einträge ins Feld. Ein Eintrag nennt eine Variable des Stacks und einen regulären Ausdruck oder ein GitHub-Repository als owner/name. {save} übernimmt den Eintrag und {back} verwirft ihn. Gespeichert wird erst mit dem Formular selbst.

Für eine Variable ohne Eintrag zeigt der Editor einen Vorschlag, als solcher gekennzeichnet. Bei einem Tag-Filter sagt er, was der Filter zulässt, bei einem Changelog-Repository nennt er das Repository aus dem Image-Label der laufenden Version. {edit} auf einem Vorschlag öffnet ihn als neuen Eintrag. Ein Vorschlag ist keine Einstellung: Ohne Übernehmen und Speichern des Formulars hat die Variable wie bisher keinen Filter und kein Repository.

Beim Bearbeiten eines Tag-Filters zeigt eine Vorschau die passenden Tags, neueste zuerst, und die Version, die qhost wählen würde. Sie fragt die Registry nach einer kurzen Pause beim Tippen ab, nicht je Taste. Kann der Dienst nicht antworten, sagt die Vorschau es und das Formular bleibt bedienbar. Die Auswahl Vorlage füllt das Muster mit SemVer, CalVer, einem Präfix oder einer Endung. Danach lässt sich das Muster frei ändern.
