---
title: Backup-Ziel einrichten
keywords: [Backup-Ziel, einrichten, Schlüssel, bestätigen, letzte Gruppe, SFTP, SSH-Schlüssel, Passwort, S3, Zugriffsschlüssel, REST-Server, restic init, borg]
---
# Backup-Ziel einrichten

Ein Ziel entsteht in drei Formularen. {save} geht weiter, {back} verwirft alles bisher Eingegebene. Vor der letzten Frage ändert sich auf dem Host nichts.

1. **Name, Art und Werkzeug.** Der Name hat 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche und beginnt mit einem Buchstaben. Die Art sagt, wohin die Backups gehen: ein Ordner auf diesem Host oder einer zusätzlichen Platte, ein SFTP-Server mit SSH-Schlüssel oder mit Passwort, ein S3-Bucket oder ein restic-REST-Server. Das Werkzeug ist restic oder borg. restic erreicht jede Art. borg erreicht nur einen Ordner und einen SFTP-Server, und auf dem SFTP-Server muss borg installiert sein (`borg serve`); für S3 und einen REST-Server lehnt das Formular borg ab.
2. **Adresse und Zugang.** Die Felder der Art: der Ordner, bei SFTP Server, Port, Benutzer und Ordner, bei S3 Endpunkt, Bucket und Ordner, bei einem REST-Server die Adresse und ein optionaler Benutzer. Geheime Felder, also privater Schlüssel, Passwort und Zugriffsschlüssel von S3, sind maskiert. Ein SFTP-Passwort braucht das Programm sshpass auf diesem Host.
3. **Schlüssel.** qhost erzeugt einen neuen Schlüssel der Backups und zeigt ihn hier einmal. Sichere ihn außerhalb dieses Hosts, in einem Passwortmanager oder auf Papier: Ohne ihn kann niemand die Backups lesen, wenn der Host verloren ist. Tippe seine letzte Gruppe ab, die Zeichen nach dem letzten Bindestrich, und drücke {save}.

Danach kommt die Frage der Änderung mit ihren genauen Befehlen. {yes} übergibt das Terminal an `sudo qhost host apply`. Das verschlüsselt Schlüssel und Zugang mit systemd-creds, legt das Repository mit `restic init` oder `borg init` über das Netz dieses Hosts an und trägt das Ziel in die Liste ein. Scheitert das Anlegen des Repositorys, werden die verschlüsselten Dateien wieder entfernt. Eine erste SSH-Verbindung vertraut dem Hostschlüssel des Servers.

Wer ein Formular verlässt oder mit {no} antwortet, verwirft den Schlüssel, der nächste Versuch erzeugt einen neuen. Später erscheint der Schlüssel nur noch mit sudo, über {bkshowkey} in der Liste. Das Journal kann das Einrichten rückgängig machen, das Repository am Ziel bleibt.
