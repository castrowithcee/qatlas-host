---
title: Freigaben eines Stacks
keywords: [Freigabe, sudo, Benutzer, Leitstelle, Fingerabdruck, Ablauf, Aktion]
---
# Freigaben eines Stacks

Eine Freigabe erlaubt einem Benutzer und jedem Agenten, der unter seinem Konto arbeitet, eine Aktion auf diesem Stack ohne sudo, oder einer Leitstelle, sie ohne Freigabe auszuführen.

- {grantadd} öffnet ein Formular. {next} und {prev} wechseln zwischen den Feldern: Wer (ein Benutzer oder eine Leitstelle mit der Rolle anfragen), Aktion (Stack neu starten, Container neu starten, Updates prüfen oder Stack aktualisieren), Letzter Tag (JJJJ-MM-TT, gültig bis zum Ende dieses Tages in UTC, leer heißt ohne Ablauf) und, wenn es eine solche Leitstelle gibt, der Fingerabdruck ihres Schlüssels, den du auf der Leitstelle selbst abliest (station_key in `qhost control allowed`) und den dieser Host nie anbietet. Bei einem Benutzer bleibt er leer.
- {save} prüft den Tag und öffnet eine Frage, die den sudo-Befehl zeigt, ob der Stack Backup und Prüfung eingerichtet hat und bei einem Update, dass er in die Quelle committet und pusht. {yes} gibt frei, {no} oder {enter} bricht ab.
- {back} verwirft das Formular und fragt zuerst, wenn sich etwas geändert hat.
- {grantremove} öffnet die Liste der Freigaben, und die Wahl einer Freigabe öffnet ihre Frage. {yes} entzieht sie, und der Benutzer und jeder Agent brauchen dafür wieder sudo, oder die Leitstelle eine Freigabe. {no} oder {enter} bricht ab.

Ein Benutzer braucht Zugang zu Qatlas Host, um eine Freigabe zu halten. Ohne so einen Benutzer und ohne so eine Leitstelle sagt eine Meldung das. Alle Aktionen an allen Stacks einer rootless Instanz erlaubst du einer Leitstelle in ihren Berechtigungen unter Host > Leitstellen.
Dieselbe Aktion erneut freizugeben ersetzt den Ablauf.
Das Feld Freigaben markiert eine Freigabe als gültig oder nennt den Grund, warum nicht: abgelaufen, der Stack fehlt, das Konto hat sich geändert, der Schlüssel der Leitstelle ist getauscht oder die Leitstelle ist nicht gekoppelt.

Details: `qhost help grants`, `man qhost-grant-add`.
