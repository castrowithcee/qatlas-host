---
title: Deploy-Schlüssel setzen
keywords: [Deploy-Schlüssel, hinterlegen, erzeugen, ersetzen, privater Schlüssel, Schlüsseldatei]
---
# Deploy-Schlüssel setzen

Die Seite Deploy-Schlüssel ist das Formular: Seine Felder sind sofort sichtbar, und der Fokus beginnt auf der Tab-Zeile. {down} oder ein Klick geht ins Formular, {edit} ebenso. Das Formular fragt, ob du einen vorhandenen Schlüssel hinterlegst oder den Dienst einen neuen erzeugen lässt. Das Hinterlegen nimmt den OpenSSH-Privatschlüssel ohne Passphrase entweder eingefügt oder aus einer Schlüsseldatei, nicht beides. Der Schlüssel darf 16 KiB nicht überschreiten und wird nie angezeigt. Das Speichern fragt nach einer Bestätigung, mit dem alten Fingerabdruck und dem neuen Schlüssel. Ein Speichern ohne Änderung wird abgewiesen. Danach zeigt die Seite den öffentlichen Teil.

Hat der Ordner schon einen Schlüssel, fragt die Frage, ob er ersetzt werden soll. Der alte Schlüssel wirkt sofort nicht mehr, und die Git-Plattform weist diesen Host ab, bis der neue öffentliche Schlüssel dort eingetragen ist. Das lässt sich nicht rückgängig machen.

Derselbe Dialog sagt dir auch, dass ein Ordner, den du hinzufügen wolltest, noch keinen Deploy-Schlüssel hat.

Im Formular:

- {left} und {right} gehen durch die Auswahl, {enter} öffnet die Liste. {up} im ersten Feld führt zurück zur Tab-Zeile, bei ungespeicherten Änderungen nach einer Frage.
- Im Schlüsselfeld beginnt {enter} eine neue Zeile.
- {save} nimmt das Formular. {back} verwirft es, nach einer Frage.
- {next} und {prev} wechseln zwischen den Feldern.

In einer Frage:

- {yes} führt es aus. Ohne root fragt es zuerst nach dem sudo-Passwort.
- {no} bricht ab. {enter} nimmt die markierte Antwort, das ist Abbrechen.
