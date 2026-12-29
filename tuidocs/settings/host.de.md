---
title: Host
keywords: [Host, Freie Vorschläge, Verlauf der Auslastung, Container-Metriken, Anzeigename, Hostname, Aufbewahrung, sudo]
---
# Host

Dieser Abschnitt enthält die Einstellungen des ganzen Hosts, nicht dieses Geräts: der Anzeigename, Freie Vorschläge, der Verlauf der Auslastung und die Aufbewahrung der Container-Metriken jedes Deploy-Dienstes. Ein Feld erscheint, sobald die Datei oder der Dienst dahinter geantwortet hat. Solange kein Dienst erreichbar ist, fehlt der Abschnitt.

- {next} und {prev} wechseln zwischen den Feldern.
- {enter} öffnet die Liste eines Felds mit Auswahl, darin markieren {up} und {down} einen Wert und {enter} übernimmt ihn. Textfelder nehmen Eingaben.
- {save} stellt je geänderter Einstellung eine Frage und führt jede mit sudo aus: {yes} ändert sie. Nach {no} oder einem abgelehnten sudo hat sich nichts geändert, und deine Eingabe wartet weiter auf das Speichern.
- {back} schließt die Einstellungen. Bei ungespeicherten Änderungen fragt es vorher, und {yes} wirft sie weg.

Anzeigename ist ein kurzer Name für Menschen, etwa Shop production, höchstens 64 Zeichen ohne Steuerzeichen, standardmäßig leer. Nachrichten des Hosts und jedes Deploy-Dienstes nennen ihn neben dem Hostnamen, der sich nie ändert, die Übersicht zeigt ihn, und eine Leitstelle, die diesen Host abfragt, führt den Host unter ihm. Speichern einer geänderten Eingabe fragt nach und läuft mit `sudo qhost host display-name set` oder `clear`, nach den anderen Fragen. Ein Dienst folgt sofort. Ohne sudo zeigt der Abschnitt den Wert, und die Rückfrage verlangt sudo. Ist die Datei nicht nutzbar, zeigt das Feld nur die Meldung.
Freie Vorschläge lässt Agenten Befehle vorschlagen, die Qatlas Host nicht prüft und nicht rückgängig machen kann. Speichern mit geändertem Wert fragt nach und läuft mit sudo: {yes} schaltet um.
Verlauf der Auslastung schaltet die Aufzeichnung der Host-Last an oder aus und legt fest, wie lange Rohwerte, Minuten und Stunden behalten werden, jede gröbere Stufe mindestens so lange wie die feinere. Speichern einer Änderung fragt nach und läuft mit sudo, nach Freie Vorschläge, wenn sich beide ändern.
Container-Metriken behalten legt fest, wie lange ein Deploy-Dienst die Stundenwerte seiner Container behält: CPU, Speicher und Prozesse, je Stunde mit niedrigstem, mittlerem und höchstem Wert und dem 95. Perzentil. Erlaubt sind 7d bis 1825d, etwa 90d (Vorgabe); die Werte einzelner Minuten bleiben immer 48 Stunden. Eine kürzere Zeit löscht das Überzählige sofort, das lässt sich nicht rückgängig machen. Bei mehreren Deploy-Diensten hat der Abschnitt je Dienst ein Feld, benannt nach seiner Docker-Engine (`system`, `rootless:<user>`). Ein Dienst, der nicht eingerichtet, nicht erreichbar oder für diese Einstellung zu alt ist, hat kein Feld. Ist seine Einstellungsdatei nicht nutzbar, zeigt das Feld nur die Meldung. Speichern einer Änderung fragt nach und läuft mit sudo, je geändertem Dienst eine Frage, nach den anderen.

Details: `qhost help notifications`, `qhost host display-name --help`, `qhost help proposals`, `man qhost-proposal-commands`, `man qhost-host-usage-history-settings`, `qhost container metrics-settings --help`.
