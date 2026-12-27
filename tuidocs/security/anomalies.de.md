---
title: Auffälligkeiten
keywords: [Auffälligkeiten, Anmeldung, neuer Ort, Herkunft, bekannt, root, fehlgeschlagene Anmeldungen, Administrator, SSH-Schlüssel, Port, sudo]
---
# Auffälligkeiten

Was der Sicherheitswächter des Hosts gefunden hat, die neuesten zuerst. Jede Minute sucht Qatlas Host nach einer Anmeldung von einem Ort, den es noch nicht kennt, vielen fehlgeschlagenen Anmeldungen von einer Adresse, einer Anmeldung als root, einem neuen Administrator, einem neuen SSH-Schlüssel und einem neu geöffneten Port. Jeder Fund steht hier und geht an deine Benachrichtigungskanäle. Beim ersten Blick auf einen Host lernt Qatlas Host nur, was normal ist, und meldet nichts.

Jede Zeile zeigt die Zeit, in einfachen Worten was geschah, das Konto, die Adresse oder das Detail (der Fingerabdruck eines neuen Schlüssels, der geöffnete Port) und ob der Ort bekannt ist. Ein Ort ist die Adresse, von der eine Anmeldung kam.

Die Seite liest beim Öffnen ohne root: Ein Administrator in der Gruppe `qhost` darf die Liste lesen. Läuft der Host-Dienst nicht, sagt die Seite das, und `qhost doctor` findet die Ursache.

- {known} markiert den Ort der markierten Zeile als bekannt, damit eine spätere Anmeldung von dort nicht mehr als neu gemeldet wird. Es fragt vorher und zeigt den genauen Befehl, `sudo qhost host security known <Adresse> --output json`, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie. Der Befehl trägt nur die Adresse in die Liste bekannter Orte ein.
- {search} filtert die Zeilen.
- {reload} liest die Liste neu.

Details: `qhost host security --help`, `qhost help notifications`.
