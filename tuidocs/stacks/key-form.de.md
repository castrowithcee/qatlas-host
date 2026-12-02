---
title: Deploy-Schlüssel setzen
keywords: [Deploy-Schlüssel, hinterlegen, erzeugen, ersetzen, Schlüsseldatei]
---
# Deploy-Schlüssel setzen

Das Formular hinterlegt einen vorhandenen Deploy-Schlüssel oder lässt den Dienst einen neuen erzeugen. Seine Felder sind sofort sichtbar, und der Fokus beginnt auf der Tab-Zeile.

- {down} oder ein Klick führt ins Formular, {edit} ebenfalls. {up} im ersten Feld führt zur Tab-Zeile zurück, nach einer Frage, wenn es ungespeicherte Änderungen gibt.
- {left} und {right} wechseln die Auswahl, {enter} öffnet die Liste. Im Schlüsselfeld beginnt {enter} eine neue Zeile.
- {next} und {prev} wechseln zwischen den Feldern.
- {save} übernimmt das Formular. {back} verwirft es, nach einer Frage.
- {yes} führt es aus. Ohne root fragt es zuerst nach dem sudo-Passwort. {no} bricht ab, und {enter} nimmt die markierte Antwort, nämlich Abbrechen.

Einen Schlüssel zu ersetzen lässt sich nicht rückgängig machen: Der alte Schlüssel funktioniert sofort nicht mehr, und die Git-Plattform weist diesen Host ab, bis der neue öffentliche Schlüssel dort eingetragen ist.
Das Hinterlegen nimmt den privaten OpenSSH-Schlüssel ohne Passphrase, entweder eingefügt oder aus einer Schlüsseldatei, nicht beides. Speichern fragt um Bestätigung, mit dem alten Fingerabdruck und dem neuen Schlüssel, und ein Speichern ohne Änderung wird abgewiesen.
Der Schlüssel wird nie gezeigt. Danach zeigt die Seite den öffentlichen Teil. Derselbe Dialog sagt dir, wenn ein Ordner, den du hinzufügen wolltest, noch keinen Deploy-Schlüssel hat.

Details: `qhost help credentials`, `man qhost-key-set`.
