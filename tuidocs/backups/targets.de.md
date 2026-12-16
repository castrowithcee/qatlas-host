---
title: Backup-Ziele
keywords: [Backups, Sicherung, restic, borg, Ziel, Schlüssel, Schlüssel verwahren, Leitstelle, SFTP, S3, REST-Server, Storage Box, Ordner, prüfen, Stände, vorhandenes Repository, entfernen]
---
# Backup-Ziele

Die erste Seite von Backups. Sie listet die Ziele, an die die Backups gehen, je mit restic oder borg: ein Ordner auf diesem Host oder einer zusätzlichen Platte, ein SFTP-Server wie eine Storage Box, ein S3-Bucket oder ein restic-REST-Server. Jede Zeile zeigt Name, Art, Werkzeug, das Repository ohne Zugangsdaten, wie sich dieser Host anmeldet und welche Leitstellen den Schlüssel des Ziels verwahren.

Die Liste ist die Datei `/etc/qhost/backup.json` und enthält kein Geheimnis. Der Schlüssel der Backups und der Zugang zu einem Ziel liegen auf diesem Host mit systemd-creds verschlüsselt unter `/etc/credstore.encrypted` und nie im Klartext. Lesen darf root oder die Gruppe qhost, jede Änderung läuft mit sudo. Das Werkzeug jedes Ziels muss installiert sein: `sudo qhost software install restic --confirm`, oder `borg` statt `restic`.

- {new} richtet ein Ziel in drei Schritten ein, der Schlüssel erscheint einmal. Auch ein vorhandenes Repository lässt sich mit seinem Schlüssel benutzen. Siehe „Backup-Ziel einrichten“.
- {bkcheck} prüft das markierte Ziel als root: den freien Platz eines Ordners oder SFTP-Servers und ob sich das Repository mit seinem Schlüssel öffnen lässt. Die Ausgabe erscheint während des Laufs, ihre letzten Zeilen im Ergebnis.
- {bksnapshots} liest die Stände aller Hosts im Repository des markierten Ziels, nach dem sudo-Passwort, und zeigt sie auf der Seite des regelmäßigen Backups, wo du sie durchsuchst und wiederherstellst. Das geht bei jedem Ziel, auch wenn das regelmäßige Backup aus ist.
- {bkshowkey} zeigt den Schlüssel des markierten Ziels erneut. sudo fragt nach deinem Passwort, dann bleibt der Schlüssel auf dem Bildschirm, bis du die Meldung schließt. Journal und Aktionsprotokoll halten nur fest, dass er angezeigt wurde.
- {bkkeepkeys} erscheint, solange eine Leitstelle, die die Backup-Schlüssel dieses Hosts verwahrt, von manchen Schlüsseln noch keine Kopie hat, etwa bei einem Ziel, das vor der Kopplung dieser Leitstelle eingerichtet wurde. Es verschlüsselt die Schlüssel aller Ziele für jede solche Leitstelle, nach dem sudo-Passwort. Jeder Schlüssel wird kurz entschlüsselt und neu verschlüsselt, sodass nur diese Leitstelle ihn lesen kann. Die Seite sagt dann in der Spalte Verwahrt von „offen für“ mit den Kennungen und zeigt einen Hinweis über der Liste. Das Ergebnis zeigt eine Warnung, wenn ein Schlüssel nicht verwahrt werden konnte.
- {delete} entfernt das markierte Ziel von diesem Host: Sein verschlüsselter Schlüssel und Zugang werden gelöscht. Das Repository am Ziel bleibt mit seinen Backups erhalten, öffnen lässt es sich danach nur mit dem Schlüssel, den du gesichert hast.
- {reload} liest die Liste neu.

Eine Leitstelle verwahrt den Schlüssel eines Ziels nur, wenn sie mit „Backup-Schlüssel verwahren“ eingeladen wurde (Vorgabe), siehe Koppeln. Dann holt sie ihre Kopie innerhalb weniger Minuten ab und zeigt den Schlüssel nach dem Verlust des Hosts mit sudo unter Leitstelle. Die Spalte zeigt „verwahrt von“ mit den Kennungen, „offen für“, solange eine Kopie fehlt, oder „keine Leitstelle verwahrt ihn“. Sie zeigt „-“, solange sich die Leitstellen oder die Datei nicht lesen lassen, wofür die Gruppe qhost nötig ist. Das Entfernen eines Ziels entfernt auch seine Kopien. Verwahrt wird nur der Schlüssel, nie Adresse oder Zugang des Ziels.

Backups eines Stacks vor einem Update sind eine Einstellung von Deployment und kein Ziel hier.

Details: `qhost help host-admin`, `qhost backup target --help`.
