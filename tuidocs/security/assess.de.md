---
title: Bewertung
keywords: [Bewertung, Punktzahl, Befunde, Dringlichkeit, kritisch, wichtig, akzeptieren, Grund, beheben, root, sudo, Sicherheit]
---
# Bewertung

Listet, was am Host Aufmerksamkeit braucht, damit er sicher bleibt, das Dringendste zuerst, und gibt eine Punktzahl, die es zusammenfasst. Die Punktzahl steht nie allein: Sie ist die Zahl über der Liste, und was zählt, ist die Liste.

Das erste Feld zeigt die Punktzahl (100 heißt: nichts ist offen), wie viele Befunde als kritisch, wichtig und Hinweis offen sind, wann die Prüfungen liefen und ob root dabei war. Eine Karte darüber nennt die Prüfungen ohne vollständiges Ergebnis. Kritische Befunde wiegen in der Punktzahl am meisten, darum verdeckt ein Haufen Hinweise keinen kritischen. Eine Prüfung, die root braucht und ohne ihn lief, sagt das und trägt nichts zur Punktzahl bei. Darunter hat die Liste eine Gruppe je Dringlichkeit, dann die akzeptierten Befunde. Der markierte Befund wird unter der Liste erklärt: ein Satz, warum er zählt, und wo Qatlas Host ihn beheben kann, was die Behebung ausführt.

Die Prüfungen betreffen SSH (Anmeldung mit Passwort oder als root), die Firewall (an und sperrt alles, was nicht freigegeben ist), Ports ohne Grund, Container-Ports, die Docker an der Firewall vorbei öffnet, Sicherheitsupdates und einen nötigen Neustart, automatische Updates, ein Werkzeug, das Angreifer sperrt, Benutzer mit Administrator-Recht und sudo ohne Passwort.

Die Seite liest beim Öffnen ohne root. Die SSH-Einstellungen und einige weitere Prüfungen brauchen root. {reload} fragt dann vorher: Die Frage zeigt den genauen Befehl, `sudo qhost security assess --output json`, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie. Der Befehl liest nur. Danach zeigt die Seite die Zeit und „mit root“. Läuft die Oberfläche als root, liest sie sofort mit root.

- {reload} prüft den Host neu.
- {showbans} öffnet die Liste der gesperrten Adressen unter Sicherheit > Firewall. Sie erscheint, wenn ein Sperrwerkzeug läuft und die Seite die Zahl der Sperren zeigt.
- {assessfix} behebt den markierten Befund, wo Qatlas Host es kann: Die Frage zeigt den Befund, warum er zählt, und den genauen Befehl `sudo qhost host apply`, und {yes} führt ihn aus. Braucht eine Behebung einen Grund von dir, etwa warum ein Port offen ist, fragt sie zuerst danach. Jede Behebung lässt sich unter Host > Änderungen rückgängig machen, außer einem Neustart.
- {assessaccept} akzeptiert den markierten Befund bewusst. Du schreibst einen Grund, er ist Pflicht. Qatlas Host speichert ihn mit dem Befund in `/etc/qhost/security.json` und ändert sonst nichts am Host. Der Befund wandert zu Akzeptiert mit seinem Grund und zählt nicht mehr für die Punktzahl.
- {delete} bei einem akzeptierten Befund nimmt die Akzeptanz zurück, damit er wieder zählt. Eine Akzeptanz, die kein Befund mehr trifft, etwa weil die Ursache weg ist, bleibt in der Liste, damit du sie zurücknehmen kannst.

Dieselbe Liste gibt `qhost security assess` aus, als Text oder mit `--output json`. Die Übersicht zeigt, wie viele Befunde je Dringlichkeit offen sind.

Details: `qhost security assess --help`, `qhost help security-assessment`.
