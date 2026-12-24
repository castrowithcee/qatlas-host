package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Backups area and its forms.
const (
	textAreaBackups          kittui.TextID = "area.backups"
	textBkExplain            kittui.TextID = "bk.explain"
	textBkReading            kittui.TextID = "bk.reading"
	textBkUnread             kittui.TextID = "bk.unread"
	textBkEmpty              kittui.TextID = "bk.empty"
	textColBkKind            kittui.TextID = "bk.colkind"
	textColBkRepo            kittui.TextID = "bk.colrepo"
	textColBkTool            kittui.TextID = "bk.coltool"
	textFieldBkTool          kittui.TextID = "bk.fieldtool"
	textHintBkTool           kittui.TextID = "bk.hinttool"
	textBkToolRestic         kittui.TextID = "bk.toolrestic"
	textBkToolBorg           kittui.TextID = "bk.toolborg"
	textProblemBkBorgKind    kittui.TextID = "bk.problemborgkind"
	textColBkLogin           kittui.TextID = "bk.collogin"
	textBkKindLocal          kittui.TextID = "bk.kindlocal"
	textBkKindSFTP           kittui.TextID = "bk.kindsftp"
	textBkKindS3             kittui.TextID = "bk.kinds3"
	textBkKindREST           kittui.TextID = "bk.kindrest"
	textBkLoginKey           kittui.TextID = "bk.loginkey"
	textBkLoginPassword      kittui.TextID = "bk.loginpassword"
	textBkLoginAccessKey     kittui.TextID = "bk.loginaccesskey"
	textBkLoginNone          kittui.TextID = "bk.loginnone"
	textKeyBkAdd             kittui.TextID = "key.bkadd"
	textKeyBkCheck           kittui.TextID = "key.bkcheck"
	textKeyBkShowKey         kittui.TextID = "key.bkshowkey"
	textTitleBkTarget        kittui.TextID = "title.bktarget"
	textLeadBkTarget         kittui.TextID = "bk.leadtarget"
	textHintBkName           kittui.TextID = "bk.hintname"
	textFieldBkKind          kittui.TextID = "bk.fieldkind"
	textHintBkKind           kittui.TextID = "bk.hintkind"
	textBkChoiceLocal        kittui.TextID = "bk.choicelocal"
	textBkChoiceSFTPKey      kittui.TextID = "bk.choicesftpkey"
	textBkChoiceSFTPPassword kittui.TextID = "bk.choicesftppassword"
	textBkChoiceS3           kittui.TextID = "bk.choices3"
	textBkChoiceREST         kittui.TextID = "bk.choicerest"
	textTitleBkAccess        kittui.TextID = "title.bkaccess"
	textLeadBkAccess         kittui.TextID = "bk.leadaccess"
	textFieldBkFolder        kittui.TextID = "bk.fieldfolder"
	textHintBkFolder         kittui.TextID = "bk.hintfolder"
	textFieldBkServer        kittui.TextID = "bk.fieldserver"
	textHintBkServer         kittui.TextID = "bk.hintserver"
	textHintBkPort           kittui.TextID = "bk.hintport"
	textHintBkSFTPUser       kittui.TextID = "bk.hintsftpuser"
	textFieldBkRemotePath    kittui.TextID = "bk.fieldremotepath"
	textHintBkRemotePath     kittui.TextID = "bk.hintremotepath"
	textFieldBkPrivateKey    kittui.TextID = "bk.fieldprivatekey"
	textHintBkPrivateKey     kittui.TextID = "bk.hintprivatekey"
	textHintBkSFTPPassword   kittui.TextID = "bk.hintsftppassword"
	textFieldBkEndpoint      kittui.TextID = "bk.fieldendpoint"
	textHintBkEndpoint       kittui.TextID = "bk.hintendpoint"
	textFieldBkBucket        kittui.TextID = "bk.fieldbucket"
	textHintBkBucket         kittui.TextID = "bk.hintbucket"
	textFieldBkPrefix        kittui.TextID = "bk.fieldprefix"
	textHintBkPrefix         kittui.TextID = "bk.hintprefix"
	textFieldBkKeyID         kittui.TextID = "bk.fieldkeyid"
	textHintBkKeyID          kittui.TextID = "bk.hintkeyid"
	textFieldBkSecretKey     kittui.TextID = "bk.fieldsecretkey"
	textHintBkSecretKey      kittui.TextID = "bk.hintsecretkey"
	textFieldBkURL           kittui.TextID = "bk.fieldurl"
	textHintBkURL            kittui.TextID = "bk.hinturl"
	textHintBkRESTUser       kittui.TextID = "bk.hintrestuser"
	textHintBkRESTPassword   kittui.TextID = "bk.hintrestpassword"
	textTitleBkKey           kittui.TextID = "title.bkkey"
	textLeadBkKey            kittui.TextID = "bk.leadkey"
	textFieldBkKey           kittui.TextID = "bk.fieldkey"
	textFieldBkConfirm       kittui.TextID = "bk.fieldconfirm"
	textHintBkConfirm        kittui.TextID = "bk.hintconfirm"
	textProblemBkName        kittui.TextID = "bk.problemname"
	textProblemBkTaken       kittui.TextID = "bk.problemtaken"
	textProblemBkConfirm     kittui.TextID = "bk.problemconfirm"
	textAskBkAdd             kittui.TextID = "bk.askadd"
	textAskBkCheck           kittui.TextID = "bk.askcheck"
	textWhatBkCheck          kittui.TextID = "bk.whatcheck"
	textAskBkRemove          kittui.TextID = "bk.askremove"
	textWhatBkRemove         kittui.TextID = "bk.whatremove"
	textTitleBkShowKey       kittui.TextID = "title.bkshowkey"
	textAskBkShowKey         kittui.TextID = "bk.askshowkey"
	textWhatBkShowKey        kittui.TextID = "bk.whatshowkey"
	textTitleBkKeyShown      kittui.TextID = "title.bkkeyshown"
	textBkKeyShownFor        kittui.TextID = "bk.keyshownfor"
	textBkKeyShownNote       kittui.TextID = "bk.keyshownnote"
	textBkKeyFailed          kittui.TextID = "bk.keyfailed"
)

// backupTexts are the texts of the area, English and German.
var backupTexts = map[kittui.TextID][2]string{
	textAreaBackups: {
		"Backups",
		"Backups",
	},
	textBkExplain: {
		"The backups of this host go to these targets, each with restic or borg. Setting up a target creates its repository there " +
			"and shows its key once: keep the key off this host, or the backups cannot be read once the host is lost. The list holds " +
			"no secret. The key and the access to each target are encrypted on this host with systemd-creds. The tool of the " +
			"target must be installed: sudo qhost software install restic --confirm, or borg instead of restic.",
		"Die Backups dieses Hosts gehen an diese Ziele, je mit restic oder borg. Beim Einrichten eines Ziels entsteht dort sein " +
			"Repository, und sein Schlüssel erscheint einmal: Verwahre ihn außerhalb dieses Hosts, sonst lassen sich die Backups " +
			"nach dem Verlust des Hosts nicht mehr lesen. Die Liste enthält kein Geheimnis. Schlüssel und Zugang jedes Ziels " +
			"liegen auf diesem Host mit systemd-creds verschlüsselt. Das Werkzeug des Ziels muss installiert sein: sudo qhost software install restic --confirm, oder borg statt restic.",
	},
	textBkReading: {
		"Reading the targets…",
		"Die Ziele werden gelesen…",
	},
	textBkUnread: {
		"The targets cannot be read: %s. Only root and the administrators in the group qhost read them.",
		"Die Ziele lassen sich nicht lesen: %s. Nur root und die Administratoren der Gruppe qhost lesen sie.",
	},
	textBkEmpty: {
		"No target yet. Add one to start.",
		"Noch kein Ziel. Füge eines hinzu.",
	},
	textColBkKind: {
		"Kind",
		"Art",
	},
	textColBkRepo: {
		"Repository",
		"Repository",
	},
	textColBkTool: {
		"Tool",
		"Werkzeug",
	},
	textFieldBkTool: {
		"Tool",
		"Werkzeug",
	},
	textHintBkTool: {
		"restic works with every kind. borg works with a folder or an SFTP server. An SFTP server then needs borg " +
			"installed (borg serve). left and right change it.",
		"restic geht mit jeder Art. borg geht mit einem Ordner oder einem SFTP-Server. Der SFTP-Server braucht dann " +
			"borg (borg serve). Links und rechts wechseln es.",
	},
	textBkToolRestic: {"restic", "restic"},
	textBkToolBorg:   {"borg", "borg"},
	textProblemBkBorgKind: {
		"borg cannot keep a repository on an S3 bucket or a REST server. Choose restic or another kind.",
		"borg kann kein Repository in einem S3-Bucket oder auf einem REST-Server ablegen. Wähle restic oder eine andere Art.",
	},
	textColBkLogin: {
		"Login",
		"Anmeldung",
	},
	textBkKindLocal: {
		"folder",
		"Ordner",
	},
	textBkKindSFTP: {
		"SFTP",
		"SFTP",
	},
	textBkKindS3: {
		"S3",
		"S3",
	},
	textBkKindREST: {
		"REST server",
		"REST-Server",
	},
	textBkLoginKey: {
		"SSH key",
		"SSH-Schlüssel",
	},
	textBkLoginPassword: {
		"password",
		"Passwort",
	},
	textBkLoginAccessKey: {
		"access key",
		"Zugriffsschlüssel",
	},
	textBkLoginNone: {
		"none",
		"keine",
	},
	textKeyBkAdd: {
		"add target",
		"Ziel hinzufügen",
	},
	textKeyBkCheck: {
		"check",
		"prüfen",
	},
	textKeyBkShowKey: {
		"show key",
		"Schlüssel zeigen",
	},
	textTitleBkTarget: {
		"New backup target",
		"Neues Backup-Ziel",
	},
	textLeadBkTarget: {
		"Name the target and choose where the backups go. The next step asks for its address and access.",
		"Benenne das Ziel und wähle, wohin die Backups gehen. Der nächste Schritt fragt nach Adresse und Zugang.",
	},
	textHintBkName: {
		"1 to 32 lowercase letters, digits and dashes, starting with a letter, such as offsite.",
		"1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche, beginnend mit einem Buchstaben, etwa offsite.",
	},
	textFieldBkKind: {
		"Kind",
		"Art",
	},
	textHintBkKind: {
		"Where the backups go. left and right change it.",
		"Wohin die Backups gehen. Links und rechts wechseln sie.",
	},
	textBkChoiceLocal: {
		"Folder on this host or an extra disk",
		"Ordner auf diesem Host oder einer zusätzlichen Platte",
	},
	textBkChoiceSFTPKey: {
		"SFTP server with an SSH key",
		"SFTP-Server mit SSH-Schlüssel",
	},
	textBkChoiceSFTPPassword: {
		"SFTP server with a password",
		"SFTP-Server mit Passwort",
	},
	textBkChoiceS3: {
		"S3 bucket",
		"S3-Bucket",
	},
	textBkChoiceREST: {
		"restic REST server",
		"restic-REST-Server",
	},
	textTitleBkAccess: {
		"Backup target %s",
		"Backup-Ziel %s",
	},
	textLeadBkAccess: {
		"Where the tool keeps the repository and how this host logs in. Secret fields are never shown. They are " +
			"encrypted on this host and never written in plain text.",
		"Wo das Werkzeug das Repository ablegt und wie sich dieser Host anmeldet. Geheime Felder werden nie angezeigt, " +
			"auf diesem Host verschlüsselt und nie im Klartext gespeichert.",
	},
	textFieldBkFolder: {
		"Folder",
		"Ordner",
	},
	textHintBkFolder: {
		"Absolute folder on this host or a mounted extra disk, such as /mnt/backup/restic.",
		"Absoluter Ordner auf diesem Host oder einer eingehängten zusätzlichen Platte, etwa /mnt/backup/restic.",
	},
	textFieldBkServer: {
		"Server",
		"Server",
	},
	textHintBkServer: {
		"Host name or IPv4 address of the SFTP server.",
		"Hostname oder IPv4-Adresse des SFTP-Servers.",
	},
	textHintBkPort: {
		"SSH port of the server, 22 for most.",
		"SSH-Port des Servers, meist 22.",
	},
	textHintBkSFTPUser: {
		"User on the server.",
		"Benutzer auf dem Server.",
	},
	textFieldBkRemotePath: {
		"Folder on the server",
		"Ordner auf dem Server",
	},
	textHintBkRemotePath: {
		"Folder of the repository, relative to the home folder of the user or absolute.",
		"Ordner des Repositorys, relativ zum Home-Ordner des Benutzers oder absolut.",
	},
	textFieldBkPrivateKey: {
		"Private SSH key",
		"Privater SSH-Schlüssel",
	},
	textHintBkPrivateKey: {
		"Paste the private key without passphrase. Its public key must be in the authorized keys on the server.",
		"Füge den privaten Schlüssel ohne Passphrase ein. Sein öffentlicher Schlüssel muss auf dem Server hinterlegt sein.",
	},
	textHintBkSFTPPassword: {
		"Password of the user on the server. This host needs the program sshpass for it.",
		"Passwort des Benutzers auf dem Server. Dieser Host braucht dafür das Programm sshpass.",
	},
	textFieldBkEndpoint: {
		"Endpoint",
		"Endpunkt",
	},
	textHintBkEndpoint: {
		"https:// or http:// with host and optional port, such as https://s3.example.com.",
		"https:// oder http:// mit Host und optionalem Port, etwa https://s3.example.com.",
	},
	textFieldBkBucket: {
		"Bucket",
		"Bucket",
	},
	textHintBkBucket: {
		"Name of the bucket: 3 to 63 lowercase letters, digits, dots and dashes.",
		"Name des Buckets: 3 bis 63 Kleinbuchstaben, Ziffern, Punkte und Bindestriche.",
	},
	textFieldBkPrefix: {
		"Folder in the bucket",
		"Ordner im Bucket",
	},
	textHintBkPrefix: {
		"Optional, without a leading /.",
		"Optional, ohne führendes /.",
	},
	textFieldBkKeyID: {
		"Access key ID",
		"Zugriffsschlüssel-ID",
	},
	textHintBkKeyID: {
		"The ID of the access key of the bucket.",
		"Die ID des Zugriffsschlüssels für den Bucket.",
	},
	textFieldBkSecretKey: {
		"Secret access key",
		"Geheimer Zugriffsschlüssel",
	},
	textHintBkSecretKey: {
		"The secret that belongs to the access key ID.",
		"Das Geheimnis zur Zugriffsschlüssel-ID.",
	},
	textFieldBkURL: {
		"Address",
		"Adresse",
	},
	textHintBkURL: {
		"https:// or http:// with host, optional port and path, without user and password.",
		"https:// oder http:// mit Host, optionalem Port und Pfad, ohne Benutzer und Passwort.",
	},
	textHintBkRESTUser: {
		"Optional user of the REST server.",
		"Optionaler Benutzer des REST-Servers.",
	},
	textHintBkRESTPassword: {
		"Password of the user. Needed with a user.",
		"Passwort des Benutzers, nötig mit einem Benutzer.",
	},
	textTitleBkKey: {
		"Key of the backups of %s",
		"Schlüssel der Backups von %s",
	},
	textLeadBkKey: {
		"Save this key now, away from this host: in a password manager or on paper. Without it nobody can read the " +
			"backups once the host is lost. It is shown only now, and later only with sudo. Type its last group to confirm that you " +
			"saved it. Only then is the target set up.",
		"Sichere diesen Schlüssel jetzt außerhalb dieses Hosts: in einem Passwortmanager oder auf Papier. Ohne ihn " +
			"kann niemand die Backups lesen, wenn der Host verloren ist. Er erscheint nur jetzt, später nur mit sudo. Tippe seine " +
			"letzte Gruppe ab, um zu bestätigen, dass du ihn gesichert hast. Erst dann wird das Ziel eingerichtet.",
	},
	textFieldBkKey: {
		"Key",
		"Schlüssel",
	},
	textFieldBkConfirm: {
		"Last group",
		"Letzte Gruppe",
	},
	textHintBkConfirm: {
		"The characters after the last dash of the key.",
		"Die Zeichen nach dem letzten Bindestrich des Schlüssels.",
	},
	textProblemBkName: {
		"Use 1 to 32 lowercase letters, digits and dashes, starting with a letter.",
		"Verwende 1 bis 32 Kleinbuchstaben, Ziffern und Bindestriche, beginnend mit einem Buchstaben.",
	},
	textProblemBkTaken: {
		"There is a target with this name already.",
		"Es gibt schon ein Ziel mit diesem Namen.",
	},
	textProblemBkConfirm: {
		"This is not the last group of the key. Check what you saved.",
		"Das ist nicht die letzte Gruppe des Schlüssels. Prüfe, was du gesichert hast.",
	},
	textAskBkAdd: {
		"Set up the backup target %s at %s: create the %s repository there and keep its key and access " +
			"encrypted on this host.",
		"Das Backup-Ziel %s unter %s einrichten: dort das %s-Repository anlegen und Schlüssel und Zugang " +
			"verschlüsselt auf diesem Host ablegen.",
	},
	textAskBkCheck: {
		"Check the backup target %s at %s: its free space where it reports one, and whether the repository opens with its key.",
		"Das Backup-Ziel %s unter %s prüfen: seinen freien Platz, wo es ihn meldet, und ob sich das Repository mit seinem Schlüssel öffnen lässt.",
	},
	textWhatBkCheck: {
		"Runs with sudo and only reads the target. Its output appears while it runs and in the result.",
		"Läuft mit sudo und liest das Ziel nur. Seine Ausgabe erscheint während des Laufs und im Ergebnis.",
	},
	textAskBkRemove: {
		"Remove the backup target %s at %s from this host.",
		"Das Backup-Ziel %s unter %s von diesem Host entfernen.",
	},
	textWhatBkRemove: {
		"Runs with sudo. The encrypted key and access are deleted from this host and cannot be brought back. The repository at the target stays with its backups. From then on only the key you saved opens it.",
		"Läuft mit sudo. Der verschlüsselte Schlüssel und Zugang werden von diesem Host gelöscht und lassen sich nicht zurückholen. Das Repository am Ziel bleibt mit seinen Backups erhalten, öffnen lässt es sich danach nur mit dem Schlüssel, den du gesichert hast.",
	},
	textTitleBkShowKey: {
		"Show key",
		"Schlüssel zeigen",
	},
	textAskBkShowKey: {
		"Show the key of the backups of the target %s?",
		"Den Schlüssel der Backups des Ziels %s zeigen?",
	},
	textWhatBkShowKey: {
		"sudo asks for your password, then the key is decrypted and shown until you close the message. The journal " +
			"and the action log record only that it was shown.",
		"sudo fragt nach deinem Passwort, dann wird der Schlüssel entschlüsselt und angezeigt, bis du die Meldung " +
			"schließt. Journal und Aktionsprotokoll halten nur fest, dass er angezeigt wurde.",
	},
	textTitleBkKeyShown: {
		"Key of the backups",
		"Schlüssel der Backups",
	},
	textBkKeyShownFor: {
		"The key of the backups of the target %s:",
		"Der Schlüssel der Backups des Ziels %s:",
	},
	textBkKeyShownNote: {
		"Keep it off this host. Closing this message takes it off the screen.",
		"Verwahre ihn außerhalb dieses Hosts. Schließen nimmt ihn vom Bildschirm.",
	},
	textBkKeyFailed: {
		"The key of the target %s could not be shown.",
		"Der Schlüssel des Ziels %s ließ sich nicht anzeigen.",
	},
}

func backupTargetsEnglish() map[kittui.TextID]string {
	return joinTexts(pickTexts(backupTexts, 0), pickTexts(backupExistingTexts, 0), keptKeysEnglish())
}

func backupTargetsGerman() map[kittui.TextID]string {
	return joinTexts(pickTexts(backupTexts, 1), pickTexts(backupExistingTexts, 1), keptKeysGerman())
}

// pickTexts takes the texts of one language from pairs of English and German.
func pickTexts(pairs map[kittui.TextID][2]string, lang int) map[kittui.TextID]string {
	out := make(map[kittui.TextID]string, len(pairs))
	for id, p := range pairs {
		out[id] = p[lang]
	}
	return out
}
