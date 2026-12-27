---
title: Allgemein
keywords: [Allgemein, neue Versionen, Update-Prüfung, Auslastungszeile, Fußzeile, Theme, Design, Sprache, Maus, Symbole, Editor, Navigation, Freie Vorschläge, Verlauf der Auslastung, Container-Metriken, Anzeigename, Hostname, Aufbewahrung, sudo, Passwort]
---
# Allgemein

Dieser Reiter ist ein Formular mit den Voreinstellungen dieser Oberfläche: Theme, Sprache, Startansicht, Navigation, Symbole, Maus, Auslastungszeile, Fußzeile, Editor und die Prüfung auf Updates. Diese Felder sind in jedem Qatlas-Werkzeug gleich. Darunter stehen die Felder, die nur Qatlas Host hat, etwa sudo vergessen nach. Freie Vorschläge und Verlauf der Auslastung erscheinen ebenfalls, sobald der Host-Dienst geantwortet hat, und Container-Metriken behalten, sobald ein Deploy-Dienst geantwortet hat. Anzeigename gehört zum Host, nicht zu diesem Gerät, und folgt ihnen.

- {next} und {prev} wechseln zwischen den Feldern.
- {enter} öffnet die Liste eines Felds mit Auswahl, darin markieren {up} und {down} einen Wert und {enter} übernimmt ihn. Textfelder nehmen Eingaben.
- {save} speichert die Werte. Sie gelten sofort, außer der Startansicht, die ab dem nächsten Start gilt.
- {back} verwirft die Änderungen und führt zur Reiterzeile zurück. Bei ungespeicherten Änderungen fragt es vorher, und {yes} wirft sie weg.

Bei eingeschalteter Maus markierst du Text wie im Terminal mit gedrückter Umschalttaste.

Auslastungszeile zeigt oder blendet die Zeile unter dem Kopf mit CPU, RAM, Swap, der vollsten Platte, GPU und Netzwerk aus, alle zwei Sekunden gemessen, und misst nichts, solange sie aus ist. Werte ab 80 % sind als Warnung markiert, ab 95 % als Fehler. Fußzeile legt fest, wie viele Zeilen der Text unten im Bild belegen darf, etwa die Position in einer langen Ansicht: bis zu zwei (Vorgabe) oder eine. Die Aktionen einer Seite stehen nicht dort, sondern in der Leiste oben, und was dort nicht passt, führt die Aktionsübersicht. Auf Updates prüfen (standardmäßig an) lässt die Oberfläche beim Start und danach höchstens einmal am Tag bei GitHub nach einem neueren stabilen Release fragen und zeigt es im Kopf an; `QHOST_NO_UPDATE_CHECK=1` schaltet die Prüfung ab, was das Formular auch sagt.

sudo vergessen nach (standardmäßig 5 Minuten) ist die Zeit ohne Tasten- oder Mauseingabe, nach der Qatlas Host `sudo -k` aufruft, und es ruft es auch beim Beenden von Qatlas Host auf, ebenso bei einem Beenden-Signal. `sudo` merkt sich das Passwort eine Weile, für jeden Befehl in diesem Terminal. Vergessen heißt: Die nächste Aktion mit root fragt wie gewohnt wieder nach dem Passwort, und auf dem Bildschirm erscheint nichts Neues. Andere Terminals behalten, was sie sich gemerkt haben. Läuft Qatlas Host selbst mit root (`sudo qhost`), gibt es nichts zu vergessen, und die Einstellung gilt nicht. Sie steht als `sudo_forget_minutes` in `~/.qatlas/qhost/tui.yaml`, und eine ältere Version von Qatlas Host ignoriert den Schlüssel.

Hat dieses Gerät keinen Ort für die Voreinstellungen, sagt das Formular es und speichert nichts.
Freie Vorschläge lässt Agenten Befehle vorschlagen, die Qatlas Host nicht prüft und nicht rückgängig machen kann. Speichern mit geändertem Wert fragt nach und läuft mit sudo: {yes} schaltet um, {no} lässt es, wie es war.
Verlauf der Auslastung schaltet die Aufzeichnung der Host-Last an oder aus und legt fest, wie lange Rohwerte, Minuten und Stunden behalten werden, jede gröbere Stufe mindestens so lange wie die feinere. Speichern einer Änderung fragt nach und läuft mit sudo, nach Freie Vorschläge, wenn sich beide ändern.
Container-Metriken behalten legt fest, wie lange ein Deploy-Dienst die Stundenwerte seiner Container behält: CPU, Speicher und Prozesse, je Stunde mit niedrigstem, mittlerem und höchstem Wert und dem 95. Perzentil. Erlaubt sind 7d bis 1825d, etwa 90d (Vorgabe); die Werte einzelner Minuten bleiben immer 48 Stunden. Eine kürzere Zeit löscht das Überzählige sofort, das lässt sich nicht rückgängig machen. Bei mehreren Deploy-Diensten hat das Formular je Dienst ein Feld, benannt nach seiner Docker-Engine (`system`, `rootless:<user>`). Ein Dienst, der nicht eingerichtet, nicht erreichbar oder für diese Einstellung zu alt ist, hat kein Feld. Ist seine Einstellungsdatei nicht nutzbar, zeigt das Feld nur die Meldung. Speichern einer Änderung fragt nach und läuft mit sudo, je geändertem Dienst eine Frage, nach den oben genannten.

Anzeigename ist ein kurzer Name für Menschen, etwa Shop production, höchstens 64 Zeichen ohne Steuerzeichen, standardmäßig leer. Nachrichten des Hosts und jedes Deploy-Dienstes nennen ihn neben dem Hostnamen, der sich nie ändert, die Übersicht zeigt ihn, und eine Leitstelle, die diesen Host abfragt, führt den Host unter ihm. Speichern einer geänderten Eingabe fragt nach und läuft mit `sudo qhost host display-name set` oder `clear`, nach den oben genannten. Ein Dienst folgt sofort. Ohne sudo zeigt das Formular den Wert, und die Rückfrage verlangt sudo. Ist die Datei nicht nutzbar, zeigt das Feld nur die Meldung.

Details: `qhost help notifications`, `qhost host display-name --help`, `qhost help proposals`, `man qhost-proposal-commands`, `man qhost-host-usage-history-settings`, `qhost container metrics-settings --help`.
