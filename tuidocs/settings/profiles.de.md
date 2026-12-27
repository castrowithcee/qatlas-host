---
title: Profile
keywords: [Profile, Profil, Ebene, Grundlage, Rolle, Abweichung, zuweisen, entfernen, Soll, Baustein, Profilquelle, Git, Repository, Deploy-Schlüssel, Hostschlüssel, Fingerabdruck, Commit, neuer Stand, vergleichen, ausgeben, abweichen, angleichen, sudo, Administrator, SSH, Firewall, Port]
---
# Profile

Ein Profil sagt, wie ein Host aussehen soll. Es gehört zu einer von drei Ebenen, und die Ebene sagt, woher ein Teil des Solls kommt: Die Grundlage ist, was jeder Host braucht, die Rolle ist der Zweck des Hosts, und die Abweichung ist, was nur dieser Host anders oder zusätzlich hat. Dieser Reiter zeigt die Profilquelle, dann die drei Ebenen mit der Angabe, ob sie ein Profil haben, und darunter das Soll je Baustein mit der Ebene, aus der es kommt.

- {new} fragt nach einer Ebene und dem Pfad einer Profildatei, prüft die Datei und fragt dann mit dem genauen Befehl, bevor das Profil zugewiesen wird. Eine Ebene hat ein Profil, Zuweisen ersetzt also das vorhandene.
- {delete} fragt nach einer Ebene, die ein Profil hat, und entfernt es nach der Frage mit dem Befehl. Das Journal unter Host > Änderungen kann es zurücknehmen.
- {edit} gleicht den Host an seine Profile an, wo er abweicht: Es fragt mit dem genauen Befehl nach der nächsten Änderung, die eine Abweichung behebt, führt sie aus und vergleicht neu. Ein neuer Administrator braucht zuerst ein Startpasswort: Gib es zweimal ein. Es dient sudo und muss bei der ersten Anmeldung geändert werden.
- {profilecompare} vergleicht als root mit `sudo qhost profile compare`, damit auch Administrator, SSH und Firewall gelesen werden. Es ändert nichts. Die Taste erscheint nur, solange ein Baustein root zum Lesen braucht.
- {profilesource} richtet die Profilquelle ein oder ersetzt sie, siehe unten.
- {fetch} liest die Profilquelle jetzt statt zur nächsten Stunde.
- {profiletake} zeigt, was eine Datei der Profilquelle im Profil einer Ebene ändern würde, und gibt der Ebene nach deiner Bestätigung genau diese Datei.
- {profileexport} liest diesen Host mit `sudo qhost profile export` und zeigt ihn als Profil ohne Geheimnisse, mit den Kommentaren, die nennen, was es nicht enthält. Am Host ändert sich nichts. Gibt es mehrere Administratoren und ist keiner der Aufrufer, fragt es, welchen das Profil nennt. {yes} speichert es in eine Datei deiner Wahl, die dir gehört und die Rechte 0600 hat. Eine vorhandene Datei wird nur nach Rückfrage ersetzt, eine Verknüpfung nie. Zum Aufbewahren committest du die Datei in ein eigenes Repository und richtest es als Profilquelle ein.
- {profilesourceremove} beendet die Profilquelle nach einer Frage mit dem Befehl.
- {reload} liest die Profile neu und vergleicht sie mit dem Host.
- {yes} bestätigt eine Frage und {no} bricht ab. Eine Änderung braucht root, deshalb folgt eine weitere Frage, wenn du nicht root bist.

Eine höhere Ebene, die einen Baustein enthält, ersetzt ihn ganz: Vom Baustein der tieferen Ebene bleibt nichts, auch kein Listeneintrag. Jeder Baustein kommt also aus genau einer Ebene. Die Ports der Firewall gelten genau so, alles andere ist geschlossen. Eine Liste von Rezepten heißt mindestens diese Rezepte: Qatlas Host entfernt nie ein Rezept, weil es im Profil fehlt.
Eine Datei mit Passwort oder eine, die nicht zum Format passt, wird abgelehnt, und es wird nichts geschrieben. Ein Profil auf dem Host, das sich nicht lesen lässt, steht als Problem da. Ersetze oder entferne es.
Ein zugewiesenes Profil ändert allein nichts am Host. Unter jedem Baustein steht, ob der Host übereinstimmt, wo er abweicht oder warum nicht verglichen wurde. Eine Abweichung ohne Änderung wird nur angezeigt: Qatlas Host hat keine Aktion dafür, oder jemand anderes führt diese Einrichtung. Der Host-Dienst vergleicht alle 15 Minuten ohne root, und die Übersicht nennt eine Abweichung. Was nur root lesen kann, vergleicht {profilecompare}. Nach jeder Änderung verfällt dieser Vergleich, vergleiche also für die nächste Abweichung erneut.
Angleichen macht SSH nie unsicherer und entfernt keinen Administrator und keinen Schlüssel. Es härtet SSH nur, wenn es einen Administrator mit Passwort und SSH-Schlüssel gibt. Gehärtetes SSH, ein neuer SSH-Port und eine eingeschaltete Firewall werden nach 10 Minuten zurückgenommen, wenn du sie nicht aus einer neuen Anmeldung bestätigst, den Port über diesen Port. Bis dahin fragt die Seite nach keiner anderen Änderung.
Die Firewall wird verglichen, wo Qatlas Host ufw oder firewalld führt. Angleichen schaltet sie ein, öffnet die Ports des Profils, gibt einem offenen Port die fehlende Begründung und schließt jeden anderen Port, mit einer eigenen Frage je Port. Die Frage nennt den Port, seine Begründung in der Firewall, was darauf lauscht und ob Docker ihn für einen Container veröffentlicht. Die Ports von SSH und des VPN von Qatlas Host werden nie geschlossen: Die Seite nennt sie unter dem Ergebnis. Regeln, die mehr als einen Port öffnen, Regeln für bestimmte Absender und eine fremde Firewall werden nur angezeigt.

## Profilquelle

Eine Profilquelle ist ein Git-Repository, aus dem Profile übernommen werden, für Admins mit vielen Hosts. Es ist entweder ein Ordner auf diesem Host oder ein Repository auf einem Git-Server, erreicht über SSH. Jede YAML-Datei darin kann ein Profil sein. Ohne Quelle ändert sich nichts: Die Seite sagt das und funktioniert wie bisher.

Der Host-Dienst liest das Repository einmal pro Stunde und bei {fetch}. Er liest nur und pusht, committet oder führt nie etwas daraus aus. Die Seite zeigt die Quelle, den Commit des letzten Stands mit der Zeit des Abrufs, die Zahl der Dateien und, wenn der letzte Versuch scheiterte, den Fehler mit seiner Zeit. Der letzte gute Stand bleibt dann erhalten. Für einen Git-Server zeigt sie auch den öffentlichen Schlüssel, den du auf der Git-Plattform als Deploy-Schlüssel mit nur Lesezugriff einträgst, und den Hostschlüssel des Servers, den du bestätigt hast.

- {profilesource} fragt nach einer SSH-Adresse wie user@host:pfad oder dem absoluten Pfad eines Repositorys auf diesem Host. Bei einem Ordner muss der Benutzer `qhost` ihn lesen können, und es zählt nur, was auf seinem ausgecheckten Branch committet ist. Bei einem Git-Server liest eine erste Frage den Hostschlüssel des Servers mit `sudo qhost profile source probe`. Die nächste Frage zeigt den Fingerabdruck, und Ja bestätigt genau diesen Schlüssel, vergleiche ihn also vorher mit der Git-Plattform. Ein Hostschlüssel, der von dem früher bestätigten abweicht, wird nie mit Ja bestätigt: Ein Blatt nennt beide Fingerabdrücke, und du tippst den neuen ein. Einrichten, Beenden und Abrufen brauchen root, deshalb zeigt jedes den genauen Befehl mit sudo.
- Eine Ebene, deren Profil eine Control station vorgeschlagen hat, zeigt deren Kennung.
- Jede Ebene, deren Profil aus der Quelle kam, zeigt die Datei, den Commit und ihren Stand: unverändert, ein neuer Stand ist verfügbar (hervorgehoben), im Repository entfernt oder unbekannt mit dem Grund.
- Ein neuer Stand ändert von allein nichts. {profiletake} fragt nach einer Ebene und einer Datei und zeigt dann den Unterschied zum Profil der Ebene mit dem Commit. {yes} gibt der Ebene genau diese Datei in diesem Commit mit der Änderung profile.take, und ein Stand, der dazwischen kam, wird abgelehnt. Das Journal unter Host > Änderungen nimmt sie samt Vermerk von Datei und Commit zurück.
- Text aus dem Repository erscheint, wie er ist, mit sichtbar gemachten Steuerzeichen.

Details: `qhost help profiles`, `qhost profile show`, `qhost profile compare`, `qhost profile source status`.
