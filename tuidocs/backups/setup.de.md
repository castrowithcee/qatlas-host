---
title: Backup-Ziel einrichten
keywords: [Backup-Ziel, einrichten, vorhandenes Repository, verlorener Host, Schlüssel, bestätigen, letzte Gruppe, SFTP, SSH-Schlüssel, Passwort, S3, Zugriffsschlüssel, REST-Server, restic init, borg]
---
# Backup-Ziel einrichten

Ein Ziel entsteht in drei Formularen. {save} geht weiter, {back} verwirft alles bisher Eingegebene. Vor der letzten Frage ändert sich auf dem Host nichts.

1. **Name, Art, Werkzeug und Repository.** Der Name hat 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche und beginnt mit einem Buchstaben. Die Art sagt, wohin die Backups gehen: ein Ordner auf diesem Host oder einer zusätzlichen Platte, ein SFTP-Server mit SSH-Schlüssel oder mit Passwort, ein S3-Bucket oder ein restic-REST-Server. Das Werkzeug ist restic oder borg. restic erreicht jede Art. borg erreicht nur einen Ordner und einen SFTP-Server, und auf dem SFTP-Server muss borg installiert sein (`borg serve`); für S3 und einen REST-Server lehnt das Formular borg ab. Das Repository ist ein neues oder ein vorhandenes, siehe unten.
2. **Adresse und Zugang.** Die Felder der Art: der Ordner, bei SFTP Server, Port, Benutzer und Ordner, bei S3 Endpunkt, Bucket und Ordner, bei einem REST-Server die Adresse und ein optionaler Benutzer. Geheime Felder, also privater Schlüssel, Passwort und Zugriffsschlüssel von S3, sind maskiert. Ein SFTP-Passwort braucht das Programm sshpass auf diesem Host.
3. **Schlüssel.** Qatlas Host erzeugt einen neuen Schlüssel der Backups und zeigt ihn hier einmal. Sichere ihn außerhalb dieses Hosts, in einem Passwortmanager oder auf Papier: Ohne ihn kann niemand die Backups lesen, wenn der Host verloren ist. Tippe seine letzte Gruppe ab, die Zeichen nach dem letzten Bindestrich, und drücke {save}.

**Ein vorhandenes Repository.** Wähle es, um Backups zu erreichen, die Qatlas Host früher gemacht hat, etwa nach dem Verlust eines Hosts. Statt Schritt 3 tippst du den Schlüssel, den du beim Anlegen des Repositorys gesichert hast. Er ist maskiert und wird nie angezeigt. Qatlas Host öffnet das Repository damit und legt nichts an. Passt der Schlüssel nicht oder liegt dort kein Repository, wird nichts eingerichtet. Danach listet die Seite des regelmäßigen Backups die Stände aller Hosts im Repository, zum Durchsuchen und Wiederherstellen. Das regelmäßige Backup bleibt, wie es ist. Schalte es dort ein, wenn dieser Host in das Repository sichern soll.

Mehrere Hosts dürfen in ein Repository sichern, die Liste nennt dann den Host jedes Stands. Jeder Host entfernt und prüft nur seine eigenen Stände. Lass die Hosts zu verschiedenen Zeiten sichern: Während einer alte Stände entfernt, scheitert das Backup eines anderen. Jeder dieser Hosts braucht eine Version von Qatlas Host, die das vorhandene Repository anbietet, denn eine frühere entfernt auch Stände der anderen.

Danach kommt die Frage der Änderung mit ihren genauen Befehlen. {yes} übergibt das Terminal an `sudo qhost host apply`. Das verschlüsselt Schlüssel und Zugang mit systemd-creds, legt das Repository mit `restic init` oder `borg init` über das Netz dieses Hosts an und trägt das Ziel in die Liste ein. Scheitert das Anlegen des Repositorys, werden die verschlüsselten Dateien wieder entfernt. Eine erste SSH-Verbindung vertraut dem Hostschlüssel des Servers.

Wer ein Formular verlässt oder mit {no} antwortet, verwirft den Schlüssel, der nächste Versuch erzeugt einen neuen oder fragt erneut danach. Später erscheint der Schlüssel nur noch mit sudo, über {bkshowkey} in der Liste. Das Journal kann das Einrichten rückgängig machen, das Repository am Ziel bleibt.
