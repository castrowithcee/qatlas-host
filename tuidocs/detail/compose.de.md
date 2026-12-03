---
title: Compose-Dateien eines Stacks
keywords: [Compose, Dateien, Reihenfolge]
---
# Compose-Dateien eines Stacks

Dieses Formular legt die Compose-Dateien des Stacks fest. Compose führt sie in der Reihenfolge der Liste zusammen, und eine spätere Datei überschreibt eine frühere. Eine leere Liste nimmt die Dateien, die Compose selbst findet. Das Speichern ändert nur die Compose-Dateien. Die Dateien wirken ab dem nächsten Deploy.

- Das Formular ist eine Seite der Stack-Details und liest die Einstellungen bei jedem Öffnen neu. Seine Felder stehen sofort da, {down} oder ein Klick führt hinein, und {composeform} öffnet es mit dem Fokus darin.
- {enter} im Feld öffnet den Editor der Liste. Ein Eintrag ist ein Dateiname relativ zum Stack-Ordner, zum Beispiel compose.yaml. Er darf nicht mit einem Bindestrich beginnen, und ein Stack hat höchstens 16 Dateien.
- {new} fügt eine Datei hinzu, {edit} ändert die unter dem Cursor und {delete} entfernt sie.
- {moveup} und {movedown} verschieben den Eintrag, denn die Reihenfolge entscheidet, welche Datei gewinnt.
- {back} schließt den Editor und schreibt die Einträge ins Feld.
- Im Formular eines Eintrags übernimmt {save} ihn und {back} verwirft ihn.
- {save} im Hauptformular prüft die Einträge und öffnet eine Frage, die nur die geänderten Felder mit altem und neuem Wert nennt. Ein Speichern ohne Änderung wird abgewiesen. {yes} committet die neuen Einstellungen im Stack-Ordner und pusht, wo der Ordner ein Remote hat. {no} oder {enter} bricht ab.
- Im Hauptformular: {back} verwirft die Änderungen und führt zur Unterreiter-Zeile. Bei Änderungen fragt es zuerst, ebenso ein Wechsel der Seite oder des Bereichs.

Details: `qhost help stack-settings`
