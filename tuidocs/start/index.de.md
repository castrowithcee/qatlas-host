---
title: Willkommen
keywords: [Bereiche, Hilfe, Suche]
---
# Willkommen

Die Oberfläche hat einen Hauptpunkt für jede Aufgabe am Host. Deployment und Leitstelle erscheinen nur, solange ihr Bereich eingeschaltet ist: Deployment unter Einstellungen > Bereiche, Leitstelle mit `sudo qhost area on control`. Alle anderen sind immer da.

- Übersicht zeigt, wie es dem Host geht.
- Host verwaltet die Maschine: Benutzer, Gruppen, Ordner, Dienste, Updates, sein Protokoll der Änderungen und die Leitstellen, die ihn erreichen dürfen.
- Sicherheit zeigt, was den Host schützt, und behebt Mängel: Bewertung, Anmeldung per SSH, Firewall, Auffälligkeiten und Ersteinrichtung.
- Backups hält die Ziele der Backups und das regelmäßige Backup des Hosts.
- Überwachung zeigt das Systemprotokoll in verständlichen Worten und warnt, wenn Speicherplatz, Arbeitsspeicher oder CPU knapp werden.
- Software installiert Werkzeuge aus Rezepten, richtet sie ein und zeigt, welche Domain zu welcher App führt.
- Netzwerk zeigt dein eigenes VPN, die VPN-Clients und die Adressen des Hosts.
- Deployment rollt die Stacks aus: Stacks, Änderungen zum Committen, Läufe, Container und Vorschläge, dann die Einstellungen des Deploy-Dienstes.
- Leitstelle zeigt die Hosts, mit denen dieser Host als Leitstelle gekoppelt ist.
- Einstellungen, am unteren Ende der Seitenleiste, enthält, was für den ganzen Host und dieses Gerät gilt, etwa Sprache, Zeitplan, Speicher und Bereiche. Ihr Fenster liegt über der Seite, auf der du bist, und hat eine Suche über alle Abschnitte. {back} führt zu dieser Seite zurück.

- {command}, {menu} und {keys} öffnen dasselbe Fenster, die Aktionsübersicht. Tippe den Namen eines Hauptpunkts, einer Seite, eines Abschnitts der Einstellungen oder eines Befehls, und {enter} führt dorthin oder führt ihn aus. Jeder Befehl ist entweder `go`, er öffnet nur etwas wie einen Hauptpunkt, eine Seite oder eine Ansicht, oder `do`, er löst etwas aus oder schaltet es um. Das Präfix ist beim Tippen freiwillig: `go ` oder `do ` vor dem Text begrenzt die Befehle auf diese Art, und der bloße Name findet wie bisher. `go` öffnet auch jede Seite, von jedem Bildschirm aus, etwa `go deployment zugangsdaten` oder `go host benutzer`, und jeden Abschnitt der Einstellungen, etwa `go einstellungen allgemein`. Ein Befehl, der hier nicht wirkt, sagt, wo er wirkt.
- Die Seitenleiste links enthält die Hauptpunkte, ihre Seiten klappen darunter auf. Einstellungen hat dort keine Seiten, denn die Abschnitte stehen im Fenster. {up} und {down} bewegen die Markierung, {left} und {right} klappen einen Hauptpunkt zu und auf, {enter} zeigt die markierte Seite. Der Fokus bleibt auf der Seitenleiste: {next} oder noch einmal {enter} führt in die Seite, {back} führt aus der Seite zurück zur Seitenleiste. Ein Klick zeigt eine Seite, das Mausrad scrollt die Seitenleiste.
- {sidebar} klappt die Seitenleiste zu einem Streifen mit Symbolen ein und wieder aus, ebenso die Schaltfläche an ihrem unteren Ende. Auf dem Streifen öffnen {enter} oder {right} auf einem Hauptpunkt die Liste seiner Seiten. Ziehe die Linie neben der Seitenleiste, um ihre Breite zu ändern. Breite und Zustand bleiben auf diesem Gerät gespeichert. Unter 100 Spalten steht nur der Streifen, und {sidebar} legt die Namen über die Seite, bis du einen wählst oder sie mit {back} oder einem Klick daneben schließt.
- Die Details eines Stacks stehen unter Deployment > Stacks, ihre Seiten als Abschnitte: {enter} öffnet sie in Stacks, {stackdetail} in Container und Läufe.
- {help} oder {help.f9} öffnet die Hilfe des Bildschirms. Zurück schließt sie und führt zum Bildschirm, den du verlassen hast.
- {help.outline} öffnet die Übersicht und {search} die Suche.
- Die Aktionen einer Seite stehen in der Leiste oben, ein Klick führt eine aus. Viele tragen ein Icon, das du unter Einstellungen > Aussehen mit Symbole wählst. Reicht die Breite nicht, bricht die Leiste in weitere Zeilen um. In einem kleinen Fenster zeigen Schaltflächen nur ihr Icon oder fallen weg, und die Aktionsübersicht ({keys}) führt sie auf.
- In Listen und Tabellen markiert ein Klick eine Zeile, ein Doppelklick öffnet sie. In der Übersicht öffnet ein Klick.
- Ein Rechtsklick, ein Klick mit Alt oder ein langes Drücken auf einen Eintrag einer Liste, einer Tabelle oder des Dateibrowsers markiert ihn und öffnet sein Kontextmenü mit den Aktionen, die gerade auf ihn wirken. Jede davon steht auch in der Aktionsübersicht ({keys}). Unter Einstellungen > Allgemein schaltest du den Rechtsklick ab, wenn dein Terminal oder Multiplexer ein eigenes Menü hat. Die beiden anderen Wege bleiben.
- Bei eingeschalteter Maus ist unter dem Zeiger hervorgehoben, was ein Klick träfe, und ein Tooltip daneben sagt, was der Klick tut, und nennt seine Taste. Unter Einstellungen > Allgemein schaltest du die Tooltips ab.
- Eine gerahmte Karte oben auf einer Seite bittet dich zu handeln oder sagt, dass die Seite unvollständig ist. Der Titel nennt, was ist, der Text, was zu tun ist, und eine Schaltfläche führt die passende Aktion der Seite aus, mit derselben Frage wie die Taste, die sie nennt. Die wichtigste Karte ist offen, die übrigen zeigen ihren Titel. {up} von der ersten Zeile einer Liste oder {down} auf einer Textseite markiert eine Karte, {enter} oder ein Klick auf ihren Titel klappt sie auf und zu. Eine Karte bleibt, bis ihre Ursache behoben ist. In einem niedrigen Fenster klappen zuerst die Karten ein, damit eine Liste ihre Zeilen behält.
- Ein kurzer Hinweis unten rechts sagt, was passiert ist. Warnungen und Fehler bleiben außerdem in den Meldungen ({messages}), deren Anzahl bei den Zuständen steht.

Der Kopf zeigt den Produktnamen und die laufende Version von Qatlas Host. Die Zustände, die Anzahl der Meldungen, die Auslastung des Hosts und der Hinweis auf ein neueres Release stehen in der Statusleiste in der letzten Zeile, oder im Kopf, wenn unter Einstellungen > Aussehen die Statusangaben oben stehen. Ein Zustand verlangt eine Reaktion, und ein Klick darauf öffnet die Seite, auf der du dich darum kümmerst. Gibt es ein neueres stabiles Release, steht dort „Update <neu>“, und ein Klick darauf startet das Selbst-Update wie {update}. Die Oberfläche sucht beim Start und danach höchstens einmal am Tag nach einem neueren Release, im Hintergrund und ohne Meldung bei Fehler, ohne Netz oder in einem Entwicklungs-Build. Schalte die Prüfung in Einstellungen > Allgemein oder mit der Umgebungsvariable `QHOST_NO_UPDATE_CHECK=1` ab, die Vorrang hat.

{keys}, {keys.f4} oder {keys.ctrlspace} öffnet die Aktionsübersicht. Unter Dieser Bildschirm erklärt sie die Tasten des Bildschirms mit je einem Satz, unter Überall die Tasten, die auf jedem Bildschirm wirken. Ihre Suche ist sofort aktiv, was du tippst, grenzt die Liste ein und findet auch Seiten und Befehle, und {back} schließt sie. {help.f9}, {keys.f4} und {keys.ctrlspace} wirken auch in einem Textfeld, wo das Fragezeichen und der Buchstabe als Zeichen getippt werden.
