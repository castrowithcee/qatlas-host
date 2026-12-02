---
title: Update-Regeln eines Stacks
keywords: [Update-Regeln, Höchstdauer, Modus, Obergrenze, Auslöser, Tag-Filter, Changelog, Beobachtung]
---
# Update-Regeln eines Stacks

Dieses Formular legt fest, wie der Stack aktualisiert wird. Das Speichern ändert nur die Update-Regeln und lässt Backup, Prüfung und Compose-Dateien, wie sie sind. {save} prüft die Werte und öffnet eine Frage, die nur die geänderten Felder mit altem und neuem Wert nennt. Ein Speichern ohne Änderung wird abgewiesen. Eine Änderung auf Modus automatic, Obergrenze major, Major-Sprung direct oder Beobachtung aus ist hervorgehoben. Ihr {yes} erzeugt im Stack-Ordner einen Commit mit den neuen Regeln und pusht ihn, wenn der Ordner einen Remote hat. Die Regeln wirken ab dem nächsten Update. {no} oder {enter} bricht ab.

- {next} und {prev} wechseln zwischen den Feldern. {enter} wählt in einem Auswahlfeld einen Wert.
- Modus: automatisch aktualisiert im Wartungsfenster, manuell nur auf Anforderung.
- Obergrenze: der größte Versionssprung, der von selbst erfolgt, patch, minor oder major.
- Major-Sprung: stepwise geht eine Major-Version nach der anderen, direct springt zur neuesten.
- Beobachtung (Minuten): Ein Ausfall in dieser Zeit nach einem Update bekommt zuerst einen Neustart und setzt das Update dann mit seinem Backup zurück, Daten seit dem Update gehen dabei verloren. Wähle sie so, dass sie die Migration nach einem Major-Update abdeckt. Ein Healthcheck, der schon während der Migration grün ist, erkennt deren Fehler nicht, setze daher auch die HTTP-Prüfung im Formular Prüfung. 0 ist aus, höchstens 1440.
- Höchstdauer eines Laufs: die längste Dauer eines Laufs, zum Beispiel 30m oder 2h, von 5m bis 6h. Die Wartezeit auf Bereitschaft der HTTP-Prüfung kommt dazu. Ein Lauf, der die Grenze vor oder in der Container-Prüfung überschreitet, wird mit dem Grund timeout zurückgerollt und mit ihm gemeldet.
- Auslöser: Wartungsfenster, Abfrage oder Nur Webhook. Der Abstand von 30 bis 86400 Sekunden gilt nur bei Abfrage.
- Übernahme-Quelle: der Stack, dessen Versionen standardmäßig übernommen werden. Leer für keine.
- Tag-Filter und Changelog-Repositories sind Listen. {enter} oder ein Klick im Feld öffnet ihren Editor.
- Tag-Filter sind optional. Ohne Filter nimmt qhost nur vollständige Versionen MAJOR.MINOR.PATCH, nie eine Vorabversion und nie einen gleitenden Tag wie latest oder 2, und nur Tags mit demselben Präfix (der Text vor der Version, etwa v, version-v oder keiner), derselben Variante (der Text nach der Version, etwa -alpine) und demselben Build-Kennzeichen (-ls<n>, -r<n> oder keines) wie die laufende Version. Ein höherer Build derselben Version gilt als Update. Ein Filter schränkt das weiter ein und ist nicht verankert: Er passt an jeder Stelle des Tags, setze ^ und $ also selbst.
- Changelog-Repositories sind optional. Ohne Eintrag nimmt qhost das Repository aus dem Image-Label org.opencontainers.image.source.
- {back} verwirft das Formular und fragt zuerst, wenn sich etwas geändert hat.

Im Editor fügt {new} einen Eintrag hinzu, {edit} ändert den unter dem Cursor, {delete} entfernt ihn und {back} schließt den Editor und schreibt die Einträge ins Feld. Ein Eintrag nennt eine Variable des Stacks und einen regulären Ausdruck oder ein GitHub-Repository als owner/name. {save} übernimmt den Eintrag und {back} verwirft ihn. Gespeichert wird erst mit dem Formular selbst.

Für eine Variable ohne Eintrag zeigt der Editor einen Vorschlag, als solcher gekennzeichnet. Bei einem Tag-Filter sagt er, was der Filter zulässt, bei einem Changelog-Repository nennt er das Repository aus dem Image-Label der laufenden Version. {edit} auf einem Vorschlag öffnet ihn als neuen Eintrag. Ein Vorschlag ist keine Einstellung: Ohne Übernehmen und Speichern des Formulars hat die Variable wie bisher keinen Filter und kein Repository.

Beim Bearbeiten eines Tag-Filters zeigt eine Vorschau die passenden Tags, neueste zuerst, und die Version, die qhost wählen würde. Sie fragt die Registry nach einer kurzen Pause beim Tippen ab, nicht je Taste. Kann der Dienst nicht antworten, sagt die Vorschau es und das Formular bleibt bedienbar. Die Auswahl Vorlage füllt das Muster mit SemVer, CalVer, einem Präfix oder einer Endung. Danach lässt sich das Muster frei ändern.
