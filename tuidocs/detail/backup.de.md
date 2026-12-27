---
title: Backup eines Stacks
keywords: [Backup, Standard, Volumes, Datenordner, Befehl]
---
# Backup eines Stacks

Dieses Formular legt fest, was ein Backup des Stacks sichert und wie lange Backups bleiben. Das Speichern ändert nur das Backup. Das Backup wirkt beim nächsten Update, die Einstellung für eine andere Datenbank beim nächsten regelmäßigen Backup.

- Das Formular ist eine Seite der Stack-Details und liest die Einstellungen bei jedem Öffnen neu. Seine Felder stehen sofort da, {down} oder ein Klick führt hinein, und {backupform} öffnet es mit dem Fokus darin.
- {next} und {prev} wechseln zwischen den Feldern.
- Backups für diesen Stack: an oder aus. Aus stoppt die automatischen Backups dieses Stacks vor einem Lauf. Ein selbst erstelltes Backup funktioniert weiterhin.
- Datenordner: Ordner unterhalb des Stack-Ordners, die gesichert werden. Eine Liste, {enter} im Feld öffnet ihren Editor.
- Volumes: benannte Volumes der Compose-Dateien. {toggle} hakt eines ab. Ein (!) sagt, es ist gespeichert, steht aber nicht mehr in den Compose-Dateien.
- Befehl: Programm und Argumente, auf dem Host ohne Shell ausgeführt. Der erste Eintrag ist das Programm. Eine Liste.
- Andere Datenbank: wie das regelmäßige Backup die Daten einer Datenbank sichert, die Qatlas Host nicht am Image erkennt. PostgreSQL, MariaDB, MySQL, MongoDB und Redis sichert Qatlas Host selbst per Dump, während der Stack läuft, dies ist also für jede andere. keine sichert die Dateien, wie sie sind. eigener Befehl führt den Befehl oben auf dem Host aus, während der Stack läuft, und sichert seine Ausgabe; er braucht einen Befehl. kurzer Stopp hält den Stack bei jedem regelmäßigen Backup an, kopiert seine Daten und startet ihn wieder; der Stack steht so lange still, die Stack-Seite zeigt es nach dem ersten Lauf. Es wirkt beim nächsten regelmäßigen Backup.
- Aufbewahren (Anzahl): so viele neueste Backups bleiben, mindestens 1. Höchstalter (Tage): ältere Backups werden entfernt, mindestens 1.
- {save} prüft die Werte und öffnet eine Frage, die nur die geänderten Felder mit altem und neuem Wert nennt. Ein Speichern ohne Änderung wird abgewiesen.
- {yes} committet die neuen Einstellungen im Stack-Ordner und pusht, wo der Ordner ein Remote hat. {no} oder {enter} bricht ab.
- {back} verwirft die Änderungen und führt zur Unterreiter-Zeile. Bei Änderungen fragt es zuerst, ebenso ein Wechsel der Seite oder des Bereichs.
- In einem Editor fügt {new} einen Eintrag hinzu, {edit} ändert den unter dem Cursor, {delete} entfernt ihn und {back} schließt den Editor. Beim Befehl verschieben {moveup} und {movedown} den Eintrag. {save} übernimmt einen Eintrag und {back} verwirft ihn.

Ein Stack ohne Backup-Einstellung startet mit dem Standard vorbelegt, markiert durch einen Hinweis über den Feldern. Das Speichern legt ihn als eigene Einstellung des Stacks ab.
Der Abschnitt Backup des Stacks zeigt, woher sein Backup kommt, wie seine Daten konsistent gesichert werden (ein Dump der am Image erkannten Datenbank, ein eigener Befehl, ein kurzer Stopp oder seine Dateien, wie sie sind) und was der letzte Lauf tat: gesichert, übersprungen, wenn der Container nicht lief, oder gescheitert mit der Ursache. Der Schalter für den ganzen Host liegt in Deployment > Backups.

Details: `qhost help backups`, `qhost help stack-settings`
