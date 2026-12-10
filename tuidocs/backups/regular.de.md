---
title: Regelmäßiges Backup
keywords: [regelmäßiges Backup, Timer, systemd, restic, Stände, Aufbewahrung, Zeitplan, jetzt sichern, einschalten, ausschalten, Wiederherstellen, Vault, Maschinenschlüssel]
---
# Regelmäßiges Backup

Die zweite Seite von Backups. Das Feld zeigt, ob das regelmäßige Backup eingeschaltet ist, sein Ziel, die Zeit und den letzten Lauf: wann er endete, wie lange er dauerte, wie viel er las und wie viel davon neue Daten waren. Ein fehlgeschlagener Lauf zeigt den gescheiterten Schritt und das Ende seiner Fehlermeldung. Darunter zeigt die wöchentliche Prüfung, wann sie zuletzt lief, wie viel der Daten sie las und wie viele zufällige Dateien sie unversehrt wiederherstellte. Eine fehlgeschlagene Prüfung zeigt den gescheiterten Schritt und das Ende ihrer Fehlermeldung. Danach listet die Liste die Stände, die der letzte Lauf sah, den neuesten zuerst.

Ist es eingeschaltet, startet systemd restic als root zum Platz „Backup“ des Zeitplans. restic läuft in einer Sandbox, die jede Datei liest, nur ihren Cache, ihr Ergebnis und bei einem Ordner auf dem Host den Ordner des Ziels schreibt und nur das Ziel erreicht. Es wartet auf seinen Platz unter den schweren Aufgaben des Hosts, sichert den Umfang und entfernt dann alte Stände nach der Aufbewahrung. qhost führt das Backup nicht selbst aus: Es richtet es ein, liest das Ergebnis und meldet es. Der Umfang ist `/etc`, `/home`, `/root`, `/srv`, `/opt`, die Docker-Volumes und der Zustand von qhost, dazu die Liste der installierten Pakete.

Vor jedem Backup läuft ein Schritt mit qhost als root, außerhalb der Sandbox: Jeder Deploy-Dienst sichert die Datenbanken seiner Stacks per Dump, während sie laufen. Er erkennt PostgreSQL, MariaDB, MySQL, MongoDB und Redis am Image des Containers und führt das Dump-Werkzeug im Container aus, mit dem Passwort aus dessen eigener Umgebung, nie in einer Befehlszeile oder einem Log. Den letzten Dump jeder Datenbank hält der Zustandsordner des Deploy-Dienstes, nur für diesen Dienst lesbar, und das Backup sichert diesen Ordner mit dem Zustand von qhost. Ein Stack mit einer anderen Datenbank kann im Backup-Formular einen eigenen Backup-Befehl oder einen kurzen Stopp wählen. Ein gescheiterter Dump hält das Backup nicht auf: Es sichert dann die Dateien dieser Datenbank, wie sie sind, und der letzte Lauf nennt die betroffenen Stacks. Jede Stack-Seite zeigt, wie ihre Daten gesichert werden und was der letzte Lauf getan hat.

- {bkon} wählt ein Ziel und schaltet das Backup ein. Nochmals gedrückt wechselt es das Ziel. Jede Änderung fragt mit den genauen Befehlen, bevor sudo sie ausführt.
- {bknow} startet jetzt ein Backup, außer der Reihe. Es läuft im Hintergrund, lade die Seite nach dem Ende neu.
- {bkoff} schaltet das Backup aus. Ziele, Stände und Einstellungen bleiben.

Die Übersicht warnt, solange das Backup eingeschaltet ist und kein Ergebnis vorliegt, der letzte Lauf fehlschlug oder er älter ist, als der Zeitplan erlaubt. Ein fehlgeschlagener Lauf sendet auch sofort das Ereignis backup-failed, ein guter Lauf backup-done mit den gesammelten. Einmal in der Woche läuft eine zweite Unit, die wöchentliche Prüfung, an ihrem eigenen Platz unter den schweren Aufgaben und nie während eines Backups. Sie liest einen Teil des Repositorys mit `restic check` (zunächst 5 Prozent), stellt einige zufällige Dateien (zunächst 5) des letzten Stands in einen privaten Ordner wieder her, vergleicht sie mit dem Repository und löscht sie. Eine fehlgeschlagene Prüfung sendet sofort das Ereignis backup-check-failed. Umfang, Ausnahmen, Aufbewahrung (7 tägliche, 4 wöchentliche, 12 monatliche) und Größe der Prüfung (`--check-percent`, `--check-files`) ändern sich mit `sudo qhost backup settings`.

Wiederherstellen: Die Stände holst du mit restic und dem Schlüssel des Ziels zurück. Der Maschinenschlüssel des Vaults ist nie gesichert. Stellst du `/etc` mit dem Drop-in `20-vault-machine-key.conf`, aber ohne die Schlüsseldatei wieder her, startet der Host-Dienst nicht. Lege die Datei zurück oder entferne zuerst das Drop-in.

Details: `qhost backup --help`, `qhost backup status`.
