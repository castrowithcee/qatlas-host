---
title: Profile
keywords: [Profile, Profil, Ebene, Grundlage, Rolle, Abweichung, zuweisen, entfernen, Soll, Baustein, vergleichen, abweichen, angleichen]
---
# Profile

Ein Profil sagt, wie ein Host aussehen soll. Es gehört zu einer von drei Ebenen, und die Ebene sagt, woher ein Teil des Solls kommt: Die Grundlage ist, was jeder Host braucht, die Rolle ist der Zweck des Hosts, und die Abweichung ist, was nur dieser Host anders oder zusätzlich hat. Dieser Reiter listet die drei Ebenen mit der Angabe, ob sie ein Profil haben, und darunter das Soll je Baustein mit der Ebene, aus der es kommt.

- {new} fragt nach einer Ebene und dem Pfad einer Profildatei, prüft die Datei und fragt dann mit dem genauen Befehl, bevor das Profil zugewiesen wird. Eine Ebene hat ein Profil, Zuweisen ersetzt also das vorhandene.
- {delete} fragt nach einer Ebene, die ein Profil hat, und entfernt es nach der Frage mit dem Befehl. Das Journal unter Host > Änderungen kann es zurücknehmen.
- {edit} gleicht den Host an seine Profile an, wo er abweicht: Es fragt mit dem genauen Befehl nach der nächsten Änderung, die eine Abweichung behebt, führt sie aus und vergleicht neu.
- {reload} liest die Profile neu und vergleicht sie mit dem Host.
- {yes} bestätigt eine Frage und {no} bricht ab. Eine Änderung braucht root, deshalb folgt eine weitere Frage, wenn du nicht root bist.

Eine höhere Ebene, die einen Baustein enthält, ersetzt ihn ganz: Vom Baustein der tieferen Ebene bleibt nichts, auch kein Listeneintrag. Jeder Baustein kommt also aus genau einer Ebene. Die Ports der Firewall gelten genau so, alles andere ist geschlossen. Eine Liste von Rezepten heißt mindestens diese Rezepte: qhost entfernt nie ein Rezept, weil es im Profil fehlt.
Eine Datei mit Passwort oder eine, die nicht zum Format passt, wird abgelehnt, und es wird nichts geschrieben. Ein Profil auf dem Host, das sich nicht lesen lässt, steht als Problem da. Ersetze oder entferne es.
Ein zugewiesenes Profil ändert allein nichts am Host. Unter jedem Baustein steht, ob der Host übereinstimmt, wo er abweicht oder warum nicht verglichen wurde. Eine Abweichung ohne Änderung wird nur angezeigt: qhost hat keine Aktion dafür, oder jemand anderes führt diese Einrichtung. Der Host-Dienst vergleicht alle 15 Minuten ohne root, und die Übersicht nennt eine Abweichung. Was nur root lesen kann, vergleicht `sudo qhost profile compare`.

Details: `qhost help profiles`, `qhost profile show`, `qhost profile compare`.
