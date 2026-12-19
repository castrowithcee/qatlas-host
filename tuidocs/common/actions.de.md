---
title: Stack-Aktionen
keywords: [Update, Deploy, Pause, Fortsetzen, Festhalten, Prüfen, Start, Stopp, Neustart, Bestätigung, Vorschau, Ergebnis]
---
# Stack-Aktionen

Jede Aktion auf Stacks fragt zuerst und erreicht den Dienst erst nach deiner Antwort. Dieselben Fragen erscheinen für Start, Stopp und Neustart in Container.

- {yes} führt die Aktion aus.
- {no} bricht ab. {enter} bricht ebenfalls ab, ein versehentlicher Tastendruck bewirkt also nichts.
- Update öffnet zuerst eine Vorschau mit den Versionen, die sich ändern, und den Release-Notes. Blättere mit {up}, {down}, {pageup}, {pagedown}, {first} und {last}. {yes} erscheint, sobald jeder Changelog gelesen ist oder gescheitert ist. Die Tabelle zeigt eine neuere Version neben einem Update innerhalb der Obergrenze, etwa „1.4.2 · neuer 3.0.1“. Die Stack-Ansicht aktualisiert einmalig darauf mit {updatemajor}: Die Vorschau nennt Ziel und Weg (update.major), zeigt die Auszüge der Major-Release-Notes, sagt, was die Prüfung des Stacks belegt, bietet {yes} an, sobald die Notes gelesen sind oder ihr Abruf gescheitert ist, und erinnert an die Beobachtung. Sie läuft immer mit root oder sudo, nie über eine Freigabe, und lässt die Obergrenze unverändert.
- Prüfen fragt die Registries nach neueren Versionen und ändert nichts an den Stacks. Es sendet Anfragen an Registries außerhalb des Hosts.
- Das Ergebnis listet jeden Stack als ok, fehlgeschlagen oder nicht ausgeführt. {no} schließt es. {showlog} öffnet den Lauf in Läufe, wo ein Lauf gestartet wurde. Ein Stack, der wegen nicht committeter Änderungen abgelehnt wurde, bietet zusätzlich die Antwort {showchanges}, die Deployment > Änderungen mit dem Stack angehakt öffnet.

Ohne root zeigt eine zweite Frage den genauen sudo-Befehl jedes Stacks.

Während der Beobachtung nach einem Update sagt die Frage zusätzlich, wann sie endet und was die Aktion mit ihr macht. Sie warnt nur.

Start, Stopp und Neustart enden beim ersten fehlgeschlagenen Stack und markieren die übrigen als nicht ausgeführt.

Details: `qhost help stack-settings`, `man qhost-stack-update`.
