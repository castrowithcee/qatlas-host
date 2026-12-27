---
title: Leitstellen
keywords: [Leitstelle, Leitstellen, SSH, einladen, koppeln, Token, entfernen, Zugang, Fingerabdruck]
---
# Leitstellen

Eine Leitstelle ist ein anderer Rechner, der diesem Host über SSH Fragen stellt. Mit der Rolle lesen schaut sie nur zu. Mit der Rolle anfragen darf sie auch Änderungen vorschlagen, die als Vorschläge der Leitstelle erscheinen und die nur ein Admin auf diesem Host übernehmen kann. Eine Leitstelle jeder Rolle sieht außerdem die Stacks dieses Hosts: je Stack Name, Engine, Zustand, die Versionen seiner Images mit dem Update, das eine Update-Regel anbietet, sowie Ergebnis und Zeit des letzten Laufs, nie einen Pfad, eine Adresse, ein Log oder einen Fehlertext. Mit der Rolle anfragen darf sie einen Neustart, ein Update oder ein Deploy eines Stacks vorschlagen. Auch diese erscheinen als Vorschläge der Leitstelle, unter Übersicht > Vorschläge und Deployment > Vorschläge, und nichts geschieht, bevor du einen freigibst. Sie kann selbst nichts ändern und keine Shell öffnen. Die Liste zeigt jede Leitstelle mit Kennung, Rolle, Fingerabdruck ihres Schlüssels, ob sie die Backup-Schlüssel dieses Hosts verwahrt, und der Zeit ihrer letzten Anfrage, oder nie, wenn das Protokoll keine enthält. Der Schlüssel selbst wird nie gezeigt.

- {up} und {down} markieren eine Leitstelle, {search} filtert die Liste. {back} hebt den Filter auf.
- {delete} fragt, ob die markierte Leitstelle entfernt werden soll. Die Frage zeigt die genauen Befehle. {yes} führt sie mit sudo aus, {no} verwirft die Änderung.
- {enter} öffnet die Berechtigungen der markierten Leitstelle: was sie ohne Freigabe ausführen darf, erklärt auf der Seite Berechtigungen.
- {new} lädt eine Leitstelle ein: Es erzeugt ein Token für die andere Maschine. {pair} koppelt diesen Host per Token mit einem anderen. Beides steht auf der Seite Koppeln. {rekeystation} ersetzt den Schlüssel dieses Hosts als Leitstelle auf jedem gekoppelten Host, ohne neu zu koppeln, ebenfalls dort erklärt.
- {stationaccess} erscheint nur, wenn dieser Host eine rootless Instanz eines Benutzers ohne Admin-Recht hat. Eine solche Instanz antwortet Leitstellen über ihre Stacks erst, nachdem du sie einschaltest, weil sie nicht den Admins des Hosts gehört. Die Seite listet dann jede solche Instanz, mit ja, wenn sie antwortet. {stationaccess} fragt, ob ein Schalter umgelegt werden soll, nach dem genauen Befehl `sudo qhost control stacks-access` mit `--engine rootless:<Benutzer>`. Solange er aus ist, erfährt keine Leitstelle, dass die Instanz existiert. Der Deploy-Dienst der System-Engine und die Instanzen von Admins antworten immer.
- {reload} liest die Liste neu.

Das Entfernen löscht die Zeile der Leitstelle aus der Schlüsseldatei ihres Kontos, `qhost-control` für die Rolle lesen oder `qhost-control-propose` für die Rolle anfragen. Diese Dateien sind die `authorized_keys` unter `/var/lib/qhost-control/.ssh/` und `/var/lib/qhost-control-propose/.ssh/`, die nur root schreiben kann. Ihr Schlüssel wird nicht mehr angenommen und eine offene Sitzung endet. Der Reiter Änderungen listet die Änderung und nimmt sie zurück.

Details: `qhost help host-tui`, `qhost control --help`.
