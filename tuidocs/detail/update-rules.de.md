---
title: Update-Regeln eines Stacks
keywords: [Update-Regeln, Höchstdauer, Modus, Obergrenze, Auslöser, Tag-Filter, Changelog, Release-Linie, Beobachtung]
---
# Update-Regeln eines Stacks

Dieses Formular legt fest, wie der Stack aktualisiert wird: Modus, Obergrenze, Major-Sprung, Beobachtung, Höchstdauer eines Laufs, Auslöser, Übernahme-Quelle und je Image-Versionsvariable ein Tag-Filter, ein Changelog-Repository und eine Release-Linie. Das Speichern ändert nur die Update-Regeln. Die Regeln wirken ab dem nächsten Update.

- Das Formular ist eine Seite der Stack-Details und liest die Einstellungen bei jedem Öffnen neu. Seine Felder stehen sofort da, {down} oder ein Klick führt hinein, und {edit} öffnet es mit dem Fokus darin.
- {next} und {prev} wechseln zwischen den Feldern. {enter} wählt in einem Auswahlfeld einen Wert.
- Höchstdauer eines Laufs: 5m bis 6h, Standard 30m. Die Wartezeit auf Bereitschaft der HTTP-Prüfung kommt dazu. Ein Lauf über der Grenze vor oder in der Container-Prüfung wird mit dem Grund timeout zurückgerollt.
- Tag-Filter, Changelog-Repositories und Release-Linien sind Listen. {enter} oder ein Klick im Feld öffnet ihren Editor.
- {save} prüft die Werte und öffnet eine Frage, die nur die geänderten Felder mit altem und neuem Wert nennt. Ein Speichern ohne Änderung wird abgewiesen.
- {yes} committet die neuen Regeln im Stack-Ordner und pusht, wo der Ordner ein Remote hat. Währenddessen zeigt das Formular, was es tut, mit den bisherigen Sekunden, und nimmt außer Strg+C keine Eingabe an. {no} oder {enter} bricht ab.
- {back} verwirft die Änderungen und führt zur Unterreiter-Zeile. Bei Änderungen fragt es zuerst, ebenso ein Wechsel der Seite oder des Bereichs.

Im Editor:

- {new} fügt einen Eintrag hinzu, {edit} ändert den unter dem Cursor, {delete} entfernt ihn und {back} schließt den Editor und schreibt die Einträge ins Feld.
- Ein Eintrag nennt eine Variable des Stacks und einen regulären Ausdruck, ein GitHub-Repository als owner/name oder die Release-Linie major oder minor. {save} übernimmt den Eintrag und {back} verwirft ihn.
- Für eine Variable ohne Eintrag zeigt der Editor einen Vorschlag, als solcher gekennzeichnet. {edit} darauf öffnet ihn als neuen Eintrag.
- Ein Tag-Filter zeigt eine Vorschau der passenden Tags, neueste zuerst, und die Version, die Qatlas Host wählen würde. Sie fragt die Registry nach einer kurzen Pause beim Tippen ab. Die Auswahl Vorlage füllt das Muster, das du frei bearbeiten kannst.

Release-Linie: je Variable lässt minor jedes Update eine Release-Linie nach der anderen gehen, der Stack überspringt also keine Linie, und major (der Standard) nimmt die neueste Version, die die Obergrenze erlaubt. Die Obergrenze bleibt unverändert, die Linie bestimmt nur die Schrittweite. Eine leere Liste schreibt keine Linie in die Einstellungsdatei, so bleibt sie für ältere Versionen von Qatlas Host lesbar.
Obergrenze major heißt immer aktuell, auch über Major-Grenzen, und der Major-Sprung legt den Weg fest. Für einen einzelnen Sprung lass die Obergrenze und nimm {updatemajor} in der Stack-Ansicht, das einmalig auf die neueste Version aktualisiert, auch über die Release-Linie hinaus.
Die Frage hebt eine Änderung auf Modus automatic, Obergrenze major, Major-Sprung direct oder Beobachtung aus hervor.
Ein Ausfall in der Beobachtungszeit setzt das Update mit seinem Backup zurück, Daten seit dem Update gehen dabei verloren. Wähle sie so, dass sie die Migration nach einem Major-Update abdeckt, und setze auch die HTTP-Prüfung im Formular Prüfung, denn ein Healthcheck, der schon grün ist, erkennt deren Fehler nicht.
Gespeichert wird erst mit dem Formular selbst. Ein Vorschlag ist keine Einstellung, bis du ihn übernimmst und das Formular speicherst.

Details: `qhost help stack-settings`, `man qhost-stack-updates`.
