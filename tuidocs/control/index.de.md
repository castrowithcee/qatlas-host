---
title: Leitstelle
keywords: [Leitstelle, Hosts, gekoppelt, erreichbar, nicht erreichbar, Host-Key, Fingerabdruck, Auslastung, Alarme, Backup, Updates, Backup-Schlüssel, verwahrt]
---
# Leitstelle

Der Hauptpunkt für die Hosts, mit denen dieser Host gekoppelt ist. Er erscheint nur, solange der Zweckbereich control eingeschaltet ist (`sudo qhost area on control`). Die Liste liest nur. Außer Lesefragen sendet der Host-Dienst nur den neuen Schlüssel eines offenen Schlüsseltauschs (siehe unten) und die Vorschläge, die du in der Ansicht eines Hosts sendest (siehe Vorschläge).

Die Liste hat eine Zeile je Host: seinen Namen (die Adresse, mit Port, wenn er nicht 22 ist), davor den Anzeigennamen, den der Host sich gegeben hat, wenn er einen hat (dort unter Plattform > Allgemein), sodass ein Host als „Shop production (web.example.org)“ erscheint, seinen Zustand, die Version von qhost, die Auslastung als Anteil von CPU, Speicher und Platte `/` und die Zeit der letzten Abfrage. Alarme zeigt, wie viele Prozesse der Host in den letzten 24 Stunden wegen vollen Speichers beendet hat, oder "nicht verfügbar" bei einem Host älterer Version, der die Frage nicht beantwortet. Letztes Backup zeigt Datum und Ergebnis des letzten regelmäßigen Backups (ok, fehlgeschlagen oder unvollständig, mit "zu alt", wenn es überfällig ist), "aus", wenn das Backup abgeschaltet ist, oder "noch keins". Offene Updates zeigt, wie viele Updates offen sind, wie viele davon Sicherheitsupdates sind und ob ein Neustart nötig ist, oder "nicht unterstützt" bei einem Host ohne Paketverwaltung, die qhost kennt. Beide zeigen "nicht verfügbar" bei einem Host älterer Version, der die Frage nicht beantwortet. Probleme erscheinen in der Warnfarbe.

- **erreichbar**: Die letzte Abfrage wurde beantwortet.
- **noch nicht abgefragt**: Seit dem Start des Host-Dienstes ist keine Abfrage fertig geworden.
- **nicht erreichbar**, mit Ursache: keine Verbindung, Host-Key geändert, Zugang abgewiesen, ungültige Antwort oder keine Antwort.

Der Host-Dienst fragt jeden Host alle 5 Minuten per SSH ab, mit dem Schlüssel dieses Hosts, und stellt nur feste Lesefragen: Version, Auslastung, Alarme, letztes Backup, offene Updates und, wenn diese Leitstelle sie verwahren darf, die Backup-Schlüssel. Die Antwort zu den Alarmen enthält je Eintrag nur Zeit, Programm und Dienst. Die Antwort zum Backup enthält nur, wann der letzte Lauf endete und wie. Die Antwort zu den Updates enthält nur Zahlen. Kein Fehlertext, kein Stack-Name und kein Paketname wird gesendet. Die Namen der Backup-Ziele und ihre nur für diese Leitstelle verschlüsselten Schlüssel gehen nur dann mit, wenn der Host ihr die Verwahrung erlaubt hat. Bevor er sich anmeldet, vergleicht er den Host-Key mit dem, der beim Koppeln gespeichert wurde. Weicht er ab, wird nichts gesendet.

Die Spalte Schlüsseltausch ist leer, solange jeder Host den aktuellen Schlüssel dieser Leitstelle hat, und zeigt "offen" für einen Host, der noch nur einen älteren annimmt, weil ihn ein Tausch des Schlüssels nicht erreicht hat. Die Liste sagt das dann über sich, und die Ansicht des Hosts wiederholt es im Feld Kopplung. Der Host-Dienst zieht einen solchen Host beim nächsten Kontakt nach, solange der Zweckbereich control an ist, und sendet dabei nur den öffentlichen Teil des neuen Schlüssels über den festen Befehl der Kopplung. Auch der nächste Tausch des Schlüssels unter Host > Leitstellen ({rekeystation}) zieht ihn nach. Beide Seiten halten jeden Tausch mit der Kennung der Leitstelle im Aktionslog fest, nie einen Schlüssel.

Bei Verlust des Schlüssels oder Verdacht auf fremde Hände hilft der Tausch nicht, denn wer den alten Schlüssel hat, könnte ihn ebenfalls tauschen. Entferne auf jedem Host diese Leitstelle unter Host > Leitstellen und koppele mit einem neuen Token neu.

- {enter} öffnet die Ansicht des markierten Hosts: den Zustand mit Ursache und nächstem Schritt, die Messwerte (Kerne, Last, Speicher, Swap, Dateisysteme, letztes Backup mit voller Zeit, offene Updates, Neustart nötig und wann die Paketliste aktualisiert wurde), die Alarme mit Zeit, Programm und Dienst und die Kopplung mit Adresse, Port, Typ und Fingerabdruck des Host-Keys, der Kennung dieser Leitstelle auf dem Host, der Rolle, der Gruppe und der Zeit der Kopplung.
- {reload} fragt die Hosts sofort ab und wartet auf ihre Antworten. Die Liste bleibt dabei bedienbar. In der Ansicht eines Hosts liest es auch die Vorschläge neu.
- {search} filtert die Liste nach Host und Gruppenname, {back} schließt die Ansicht oder löscht den Filter.
- {ctlgroup} setzt den Host in eine Gruppe. Mit Gruppen steht die Liste in Abschnitten, siehe Gruppen.
- {ctlroute} legt fest, wie dieser Host den Host erreicht: direkt, über qrelay oder beides. Die Spalte Weg zeigt den zuletzt genutzten, siehe Weg zum Host.

Die Ansicht eines Hosts hat auch ein Feld Backup-Schlüssel. Wurde der Host so gekoppelt, dass seine Backup-Schlüssel verwahrt werden, listet das Feld jedes Backup-Ziel des Hosts mit „verwahrt seit“ und der Zeit, oder mit „offen“, solange der Host diesen Schlüssel noch nicht für diese Leitstelle verschlüsselt hat. Bei einem offenen Schlüssel führst du auf jenem Host `sudo qhost backup target keep-keys` aus oder wählst unter Backups, Ziele „Schlüssel verwahren“. „Nicht verwahrt“ heißt, dass die Kopplung ohne diese Wahl entstand, und „ältere Version“, dass der Host dafür zu alt ist. Eine Kopplung von vor dieser Version verwahrt nichts: Entferne sie und lade diese Leitstelle neu ein.

{ctlshowkeys} zeigt die verwahrten Backup-Schlüssel des markierten Hosts im Klartext, auch wenn der Host nicht erreichbar ist. Dafür ist es da, nachdem ein Host verloren ging. sudo fragt nach deinem Passwort, dann bleiben die Schlüssel auf dem Bildschirm, bis du die Meldung schließt. Journal und Aktionsprotokoll halten nur fest, dass sie angezeigt wurden. Die Schlüssel öffnen die Repositorys der Ziele, nicht aber deren Adresse oder Zugang: Sichere diese selbst.

Eine leere Liste heißt, dass noch kein Host gekoppelt ist. Koppele einen unter Host > Leitstellen mit "mit Host koppeln": Den Einladungstext gibt dir der Host, du fügst ihn dort ein.

{menu} wechselt den Bereich, {quit} beendet.

Einzelheiten: `qhost help areas`, `qhost control hosts --help`.
