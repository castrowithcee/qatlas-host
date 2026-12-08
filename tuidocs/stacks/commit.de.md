---
title: Änderungen committen
keywords: [committen, Push, abgelehnt, Secrets, geschützter Branch, Läufe]
---
# Änderungen committen

Die Frage nennt die Zahl der Dateien und den Ordner und listet die Dateien. Der normale Lauf rollt danach ihre Stacks aus, Dateien außerhalb der Stacks lösen keinen Lauf aus.

- {yes} committet und pusht bei einem Klon. Ohne root zeigt die Frage den sudo-Befehl, den Ja ausführt.
- {no} bricht ab, und {enter} nimmt die markierte Antwort, nämlich Abbrechen.
- {up} und {down} blättern in der Frage.
- Nach dem Commit sagt ein Hinweis, dass der Lauf der Stacks jetzt startet. {showlog} öffnet Deployment > Läufe, {no} schließt den Hinweis.
- Ein abgelehnter Commit zeigt einen Hinweis mit dem Grund und der Aussage, dass nichts committet wurde, und die Liste wird neu gelesen. {no} oder {enter} schließt ihn.

Ein Commit, der geheimnisartige Dateien pushen würde, wird abgelehnt. Halte geheime Werte in secrets.env, die den Host nie verlässt.
Lehnt das Remote den Push ab, wie es ein geschützter Branch tut, ändere das auf der Git-Plattform.
Ist der Ordner weitergerückt oder läuft ein Stack der Dateien, wird nichts committet. Prüfe die Liste oder committe erneut, wenn der Lauf beendet ist.
Lässt sich ein Stack der Dateien nicht mehr laden, bietet eine zweite Frage mit Warnung an, trotzdem zu committen, damit sich eine kaputte Compose-Datei reparieren lässt. Das braucht root, das Aktionsprotokoll hält es fest, und neue Dateien außer Compose-, .env- und Einstellungsdateien bleiben gesperrt.

Details: `qhost help sources`, `man qhost-source-commit`.
