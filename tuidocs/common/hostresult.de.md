---
title: Ergebnis eines sudo-Laufs
keywords: [sudo, Ergebnis, Journal, rückgängig, abgelehnt, zurückgestellt, fehlgeschlagen, Prüfung]
---
# Ergebnis eines sudo-Laufs

Dieser Dialog meldet, was ein mit sudo ausgeführter Befehl getan hat: Erledigt, Nicht geändert, Fehlgeschlagen mit zurückgestelltem vorherigem Zustand oder Fehlgeschlagen. Weitere Zeilen nennen den Grund, die Prüfung, eine Audit-Warnung oder den Hinweis, dass diese Sitzung die Oberfläche neu starten muss, um die Gruppe qhost zu erhalten.

- {no} und {enter} schließen den Dialog. Die Listen dahinter werden neu gelesen.

Erledigt nennt den Journaleintrag, und System > Änderungen nimmt ihn zurück. Eine Änderung, die sich nicht rückgängig machen lässt, sagt das stattdessen.

Gab der Lauf keine brauchbare Antwort, nennt der Dialog den Grund: sudo fehlt, die Passwortabfrage wurde abgebrochen oder abgelehnt, der Befehl endete mit einem Exit-Code, oder seine Antwort ließ sich nicht lesen. Eine abgebrochene Abfrage heißt, dass nichts geändert wurde.

Nicht geändert heißt, dass eine Regel des Hosts die Änderung abgelehnt hat. Prüfe nach Fehlgeschlagen, was lief, bevor du es erneut versuchst.

Details: `qhost help host-tui`
