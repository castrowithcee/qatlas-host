---
title: Prüfung eines Stacks
keywords: [Prüfung, Gesundheit, HTTP, Container, Bereit innerhalb, Images vergleichen]
---
# Prüfung eines Stacks

Dieses Formular legt fest, wann der Stack nach einem Deploy als gesund gilt. Das Speichern ändert nur die Prüfung und lässt Update-Regeln, Backup und Compose-Dateien, wie sie sind. {save} prüft die Werte und öffnet eine Frage, die nur die geänderten Felder mit altem und neuem Wert nennt. Ein Speichern ohne Änderung wird abgewiesen. Ihr {yes} erzeugt im Stack-Ordner einen Commit mit den neuen Einstellungen und pusht ihn, wenn der Ordner einen Remote hat. Die Prüfung wirkt ab dem nächsten Deploy, der Vergleich ab der nächsten Übernahme. {no} oder {enter} bricht ab.

- {next} und {prev} wechseln zwischen den Feldern. {enter} wählt in einem Auswahlfeld an oder aus.
- Container-Prüfung: An heißt, der Stack gilt nur als gesund, solange alle seine Container laufen.
- HTTP-Prüfung: An heißt, die Adresse darunter muss wie erwartet antworten. Aus lässt die fünf Felder darunter unbeachtet.
- Adresse (URL): eine absolute http- oder https-URL.
- Erwarteter Status: der HTTP-Status, mit dem die Adresse antworten muss, 100 bis 599. Standard 200.
- Bereit innerhalb: wie lange ein Lauf nach dem Start auf die Bereitschaft des Stacks wartet, von 1s bis 60m, zum Beispiel 5m. Die Zeit je Abruf (request_timeout, Standard 10s) steht nicht im Formular. Datei und qhost stack settings set ändern sie, das Formular behält sie.
- Antwort muss enthalten und Antwort darf nicht enthalten: optionale feste Texte bis 1024 Byte, geprüft in den ersten 64 KiB der Antwort. Groß- und Kleinschreibung zählt. Die Prüfung ist nur grün, wenn Status und beide Texte stimmen. Ein Fehlschlag nennt die fehlende Bedingung, nie den Inhalt der Antwort. Leer heißt nicht geprüft.
- Was die HTTP-Prüfung für die Beobachtung nach einem Major-Update bedeutet, steht beim Feld Beobachtung im Formular Update-Regeln.
- Images bei Übernahme vergleichen: An heißt, eine Übernahme von Versionen in diesen Stack wird verweigert, wenn seine Images nicht die der Quelle sind, nach Fingerabdruck. Standard aus.
- {back} verwirft das Formular und fragt zuerst, wenn sich etwas geändert hat.
