---
title: Auffälligkeiten
keywords: [Auffälligkeiten, Einbruch, Verdacht, klären, Fund, Dienst, Cronjob, Root-Konto, Programmdateien, vergleichen, Anmeldung, neuer Ort, Herkunft, bekannt, root, fehlgeschlagene Anmeldungen, Administrator, SSH-Schlüssel, Port, sudo]
---
# Auffälligkeiten

Was der Sicherheitswächter des Hosts gefunden hat, von oben nach unten in drei Blöcken. Jeder Fund geht auch an deine Benachrichtigungskanäle. Beim ersten Blick auf einen Host lernt Qatlas Host nur, was normal ist, und meldet nichts.

1. **Einbruchsverdacht**: Jemand hat sich angemeldet, nachdem es viele Fehlversuche gab oder seine Adresse gesperrt war. Der Verdacht bleibt stehen, bis ein Administrator ihn mit einem Grund klärt.
2. **Offene Funde**: ein Dienst, Timer oder Cronjob, den weder ein Paket noch Qatlas Host eingerichtet hat, ein neues Konto mit Root-Rechten, eine neue vorgeladene Bibliothek und Programmdateien, die nicht mehr zu ihrem Paket passen. Ein Fund bleibt stehen, bis du ihn als bekannt markierst, auch wenn die Sache selbst weg ist („nicht mehr vorhanden“, „weicht nicht mehr ab“).
3. **Verlauf**: Anmeldungen von einem neuen Ort, viele fehlgeschlagene Anmeldungen, Anmeldungen als root, neue Administratoren, neue SSH-Schlüssel und neu geöffnete Ports, die neuesten zuerst.

Jede Zeile zeigt die Zeit, was geschah, das Konto (bei einem Fund, als wer er läuft), die Adresse, Datei oder das Paket und bei Anmeldungen, ob der Ort bekannt ist. Ein Ort ist die Adresse, von der eine Anmeldung kam. Die Liste kürzt lange Zeilen, die markierte Zeile steht darunter ganz.

Darunter steht, wann die Programmdateien zuletzt verglichen wurden und wie das ausging. Der Vergleich läuft einmal am Tag. Die Seite warnt, wenn das Ergebnis zu alt ist, fehlt oder nicht lesbar ist. Er findet die üblichen Veränderungen, nicht jeden Angriff: Wer auf diesem Host root ist, kann auch die Prüfsummen der Pakete ändern, sodass der Vergleich nichts bemerkt.

Die Seite liest beim Öffnen ohne root: Ein Administrator in der Gruppe `qhost` darf die Liste lesen. Läuft der Host-Dienst nicht, sagt die Seite das, und `qhost doctor` findet die Ursache.

Jede Änderung fragt vorher, zeigt den genauen Befehl, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie.

- {anoclear} klärt den markierten Verdacht. Vorher fragt es nach einem Grund. Kläre ihn nur, wenn du weißt, dass die Anmeldung harmlos war.
- {known} markiert den markierten Fund als bekannt oder den Ort der markierten Anmeldung, damit eine spätere Anmeldung von dort nicht mehr als neu gemeldet wird.
- {programcheck} startet den Vergleich der Programmdateien sofort. Er läuft im Hintergrund, die Seite sagt, ob er gestartet wurde, wartet oder schon läuft.
- {search} filtert die Zeilen.
- {reload} liest die Liste neu.

Details: `qhost host security --help`, `qhost help notifications`.
