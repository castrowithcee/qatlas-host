---
title: Auffälligkeiten
keywords: [Auffälligkeiten, automatische Reaktion, Gegenmaßnahme, Vorschlag, Adresse sperren, Konto sperren, Sitzung beenden, Einbruch, Verdacht, klären, Fund, Dienst, Cronjob, Root-Konto, Programmdateien, vergleichen, AIDE, Systemdateien, geänderte Dateien, bestätigen, Anmeldung, neuer Ort, Herkunft, bekannt, root, fehlgeschlagene Anmeldungen, Administrator, SSH-Schlüssel, Port, sudo]
---
# Auffälligkeiten

Was der Sicherheitswächter des Hosts gefunden hat, von oben nach unten in drei Blöcken. Jeder Fund geht auch an deine Benachrichtigungskanäle. Beim ersten Blick auf einen Host lernt Qatlas Host nur, was normal ist, und meldet nichts.

1. **Einbruchsverdacht**: Jemand hat sich angemeldet, nachdem es viele Fehlversuche gab oder seine Adresse gesperrt war. Der Verdacht bleibt stehen, bis ein Administrator ihn mit einem Grund klärt.
2. **Offene Funde**: ein Dienst, Timer oder Cronjob, den weder ein Paket noch Qatlas Host eingerichtet hat, ein neues Konto mit Root-Rechten, eine neue vorgeladene Bibliothek und Programmdateien, die nicht mehr zu ihrem Paket passen. Ein Fund bleibt stehen, bis du ihn als bekannt markierst, auch wenn die Sache selbst weg ist („nicht mehr vorhanden“, „weicht nicht mehr ab“).
3. **Verlauf**: Anmeldungen von einem neuen Ort, viele fehlgeschlagene Anmeldungen, Anmeldungen als root, neue Administratoren, neue SSH-Schlüssel und neu geöffnete Ports, die neuesten zuerst.

## Geänderte Systemdateien

Ist das Rezept `aide` installiert, prüft AIDE einmal am Tag alle Systemdateien, nicht nur Programme: auch Einstellungen, Skripte und neue oder gelöschte Dateien, die zu keinem Paket gehören. Was ein Update von Paketen oder Qatlas Host selbst geändert hat, kommt von allein in den gespeicherten Stand, ohne Meldung. Der Rest steht als eine Zeile je Ordner und Art (neu, geändert oder gelöscht) da, mit den Dateien darunter. Bei vielen Dateien nennt eine Gruppe nur die ersten; die Gruppe als bekannt zu markieren nimmt alle mit. Der erste Lauf legt nur den gespeicherten Stand an und meldet nichts.

Eine Datei oder eine Gruppe als bekannt zu markieren heißt: Genau der gesehene Inhalt kommt in den gespeicherten Stand. Eine spätere Änderung wird wieder gemeldet. Der gespeicherte Stand liegt auf demselben Host: Wer root ist, kann ihn auch ändern. So fallen versehentliche Änderungen und die üblichen Angriffe auf, aber nicht jeder.

## Was du bei einem Einbruchsverdacht tun kannst

Unter einem Verdacht stehen die Gegenmaßnahmen, die Qatlas Host vorschlägt, in der Reihenfolge, in der sie am besten laufen, jede mit ihrem Stand. Kein Vorschlag läuft ohne deine Bestätigung. Von selbst handelt nur die automatische Reaktion, und nur solange du sie eingeschaltet hast (siehe unten). Es gibt vier:

- **Sitzung beenden**: trennt genau diese eine Anmeldung und alle Programme, die sie gestartet hat, auch solche, die im Hintergrund weiterlaufen, etwa tmux. Das Konto wird nicht gesperrt, und die Person kann sich erneut anmelden. Das lässt sich nicht rückgängig machen.
- **Adresse sperren**: fail2ban oder CrowdSec weist die Adresse 24 Stunden lang ab, und das lässt sich zurücknehmen. Eine von dort offene Anmeldung verliert ihre Verbindung, ihre Programme laufen aber weiter, bis du die Sitzung beendest. Dieselbe Person kann von einer anderen Adresse kommen.
- **Konto sperren**: Niemand kann sich mehr an diesem Konto anmelden, weder mit Passwort noch mit SSH-Schlüssel. Eine schon offene Anmeldung bleibt bestehen, und Dienste des Kontos laufen weiter.
- **Neuen SSH-Schlüssel entfernen**: nimmt einen Schlüssel weg, der nach der verdächtigen Anmeldung dazugekommen ist. Ältere Schlüssel bleiben, und eine offene Anmeldung bleibt auch.

Was Qatlas Host nicht vorschlägt, steht mit dem Grund unter dem markierten Verdacht. Ohne fail2ban und CrowdSec kann nichts eine Adresse sperren; {recipeinstall} installiert fail2ban.

Mit diesen Vorschlägen kannst du dich nicht selbst aussperren: Die Adresse deiner eigenen Anmeldung wird nicht gesperrt und deine eigene Sitzung nicht beendet. Das Konto des letzten Administrators, der sich noch anmelden kann, wird nicht gesperrt, und seine letzten Schlüssel werden nicht entfernt. Ein neuer Schlüssel zählt dabei nicht als Zugang, denn er kann dem Angreifer gehören. Läuft die Oberfläche in tmux, kann Qatlas Host nicht feststellen, welche Anmeldung du gerade benutzt. Dann gelten alle deine Sitzungen als deine eigenen, und keine davon wird beendet. Melde dich ohne tmux neu an, um eine davon zu beenden.

## Automatische Reaktion

Die Zeile unter der Liste sagt, ob die automatische Reaktion an ist und wie lange sie eine Adresse sperrt. Sie ist aus, bis ein Administrator sie einschaltet. Ein Update schaltet sie nie ein. Ist sie an, reagiert Qatlas Host auf einen Einbruchsverdacht nach einer Anmeldung über SSH selbst, sofort und ohne Rückfrage: Er beendet genau diese Anmeldung und sperrt ihre Adresse für die eingestellte Zeit, am Anfang 1 Stunde und höchstens 24 Stunden. Zum Sperren braucht es fail2ban oder CrowdSec. Konten und SSH-Schlüssel bleiben, wie sie sind, und die Vorschläge dazu warten auf dich.

Das kann auch einen Administrator aussperren, etwa nach vielen falsch getippten Passwörtern. Markiere zuerst deine eigenen Adressen als bekannt ({known}). Bekannte Adressen und die des Hosts selbst trifft es nie, und es gibt höchstens 10 Reaktionen je Stunde, danach nur noch Meldungen und Vorschläge.

Was getan wurde, steht unter dem Verdacht als Zeile „selbst getan“. Eine Sperre endet von selbst. Willst du sie früher aufheben, mach ihren Eintrag unter Host > Änderungen rückgängig. Die markierte Zeile nennt ihn. Eine beendete Sitzung kommt nicht zurück, die Person kann sich aber neu anmelden. Das Ereignis break-in-reaction meldet es an deine Benachrichtigungskanäle, und Host > Änderungen zeigt diese Änderungen als von Qatlas Host selbst gemacht.

Sagt die Seite, dass die Einstellung nicht lesbar ist, reagiert Qatlas Host solange nicht selbst, und der Schalter wird nicht angeboten.

- {edit} schaltet die Reaktion ein oder aus und ändert die Dauer der Sperre. Es fragt vorher und läuft mit sudo.

- {approve} auf einem Verdacht führt nach einer Rückfrage alle seine offenen Vorschläge aus, auf der Zeile eines Vorschlags nur diesen. Lehnt eine Schutzregel einen ab, ändert er nichts, und die anderen laufen trotzdem.

Jede Zeile zeigt die Zeit, was geschah, das Konto (bei einem Fund, als wer er läuft), die Adresse, Datei oder das Paket und bei Anmeldungen, ob der Ort bekannt ist. Ein Ort ist die Adresse, von der eine Anmeldung kam. Die Liste kürzt lange Zeilen, die markierte Zeile steht darunter ganz.

Darunter steht, wann die Programmdateien zuletzt verglichen wurden und wie das ausging. Der Vergleich läuft einmal am Tag. Die Seite warnt, wenn das Ergebnis zu alt ist, fehlt oder nicht lesbar ist. Er findet die üblichen Veränderungen, nicht jeden Angriff: Wer auf diesem Host root ist, kann auch die Prüfsummen der Pakete ändern, sodass der Vergleich nichts bemerkt.

Ist das Rezept `aide` installiert, steht darunter dasselbe für die letzte Prüfung der Systemdateien.

Die Seite liest beim Öffnen ohne root: Ein Administrator in der Gruppe `qhost` darf die Liste lesen. Läuft der Host-Dienst nicht, sagt die Seite das, und `qhost doctor` findet die Ursache.

Jede Änderung fragt vorher, zeigt den genauen Befehl, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie.

- {anoclear} klärt den markierten Verdacht. Vorher fragt es nach einem Grund. Kläre ihn nur, wenn du weißt, dass die Anmeldung harmlos war.
- {known} markiert den markierten Fund, die Gruppe oder die Datei als bekannt oder den Ort der markierten Anmeldung, damit eine spätere Anmeldung von dort nicht mehr als neu gemeldet wird.
- {programcheck} startet den Vergleich der Programmdateien sofort. Er läuft im Hintergrund, die Seite sagt, ob er gestartet wurde, wartet oder schon läuft.
- {filecheck} startet die Prüfung der Systemdateien sofort, wenn das Rezept `aide` installiert ist. Sie verhält sich wie {programcheck}.
- {search} filtert die Zeilen.
- {reload} liest die Liste neu.

Details: `qhost host security --help`, `qhost help notifications`.
