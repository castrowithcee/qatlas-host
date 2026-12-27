package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page First setup of Security.
const (
	textPageFirstSetup  kittui.TextID = "page.firstsetup"
	textFsOff           kittui.TextID = "fs.off"
	textFsFailed        kittui.TextID = "fs.failed"
	textFsRowAdmin      kittui.TextID = "fs.row.admin"
	textFsRowTest       kittui.TextID = "fs.row.test"
	textFsRowHarden     kittui.TextID = "fs.row.harden"
	textFsRowRoot       kittui.TextID = "fs.row.root"
	textFsRowPort       kittui.TextID = "fs.row.port"
	textFsDone          kittui.TextID = "fs.done"
	textFsOpen          kittui.TextID = "fs.open"
	textFsNext          kittui.TextID = "fs.next"
	textFsAdmin         kittui.TextID = "fs.admin"
	textFsAdminThen     kittui.TextID = "fs.admin.then"
	textFsWait          kittui.TextID = "fs.wait"
	textFsWaitPassword  kittui.TextID = "fs.wait.password"
	textFsContinue      kittui.TextID = "fs.continue"
	textFsContinueThen  kittui.TextID = "fs.continue.then"
	textFsHarden        kittui.TextID = "fs.harden"
	textFsHardenThen    kittui.TextID = "fs.harden.then"
	textFsRoot          kittui.TextID = "fs.root"
	textFsRootThen      kittui.TextID = "fs.root.then"
	textFsFinish        kittui.TextID = "fs.finish"
	textFsPortLogin     kittui.TextID = "fs.port.login"
	textFsPortLoginThen kittui.TextID = "fs.port.login.then"
	textFsPortConfirm   kittui.TextID = "fs.port.confirm"
	textFsPortThen      kittui.TextID = "fs.port.then"
	textFsComplete      kittui.TextID = "fs.complete"
	textFsPortOffer     kittui.TextID = "fs.port.offer"
	textFsNothing       kittui.TextID = "fs.nothing"
	textKeyFsAdmin      kittui.TextID = "key.fsadmin"
	textKeyFsRoot       kittui.TextID = "key.fsroot"
	textTitleFsAdmin    kittui.TextID = "title.firstsetupadmin"
	textLeadFsAdmin     kittui.TextID = "lead.fsadmin"
	textHintFsPassword  kittui.TextID = "hint.fspassword"
	textFieldFsRootKeys kittui.TextID = "field.fsrootkeys"
	textHintFsRootKeys  kittui.TextID = "hint.fsrootkeys"
	textHintFsKeys      kittui.TextID = "hint.fskeys"
	textProblemFsKey    kittui.TextID = "problem.fskey"
	textProblemFsPort   kittui.TextID = "problem.fsport"
	textAskFsCreate     kittui.TextID = "ask.fs.create"
	textAskFsAdmin      kittui.TextID = "ask.fs.admin"
	textAskFsKey        kittui.TextID = "ask.fs.key"
	textAskFsLock       kittui.TextID = "ask.fs.lock"
	textAskFsConfirm    kittui.TextID = "ask.fs.confirm"
	textFsRootRisk      kittui.TextID = "fs.root.risk"
	textFsPassword      kittui.TextID = "fs.password"
	textFsMustChange    kittui.TextID = "fs.mustchange"
	textFsThen          kittui.TextID = "fs.then"
	textFsPortDone      kittui.TextID = "fs.port.done"
)

func firstSetupEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageFirstSetup: "First setup",
		textFsOff: "The first setup secures a new host: an administrator who logs in with an SSH key, then no login with a password " +
			"or as root. It runs as root: quit and start it with sudo qhost setup.",
		textFsFailed:    "The host cannot be read: %s",
		textFsRowAdmin:  "Administrator with SSH key",
		textFsRowTest:   "Login with the key tested",
		textFsRowHarden: "SSH: keys only, no login as root",
		textFsRowRoot:   "Password of root locked",
		textFsRowPort:   "SSH port (optional)",
		textFsDone:      "done",
		textFsOpen:      "open",
		textFsNext:      "Next step",
		textFsAdmin: "Create the administrator you work as from now on: a user with sudo, a password and your SSH key. " +
			"Leave the password empty and Qatlas Host makes a random one, which it shows once.",
		textFsAdminThen: "Afterwards you log in as this user with your key in a new session to test it.",
		textFsWait: "Test the login now: open a new terminal on your computer and log in as %[1]s with your key, for example " +
			"ssh %[1]s@<this host>. Qatlas Host waits here and goes on as soon as that login works.",
		textFsWaitPassword: "At the first login %s must choose a new password. SSH may then close the connection, so log in once more.",
		textFsContinue: "The login as %s works. Continue in that login with sudo qhost setup: the next steps turn off the login as root, " +
			"so they run from there.",
		textFsContinueThen: "This session is no longer needed. q quits.",
		textFsHarden:       "Allow SSH logins with a key only: no password and no login as root.",
		textFsHardenThen:   "Logins that are open stay open. From then on everyone logs in with a key.",
		textFsRoot:         "Lock the password of root.",
		textFsRootThen:     "root can then no longer log in with a password. You work as %s with sudo.",
		textFsFinish:       "Let SSH listen on the new port %d only.",
		textFsPortLogin: "Open a new SSH connection through port %[1]d, for example ssh -p %[1]d %[2]s@<this host>, and run " +
			"sudo qhost setup there.",
		textFsPortLoginThen: "Only a login through the new port shows that it can be reached. Without it the host takes a waiting change back at its deadline.",
		textFsPortConfirm:   "This login came in through the new port %d: confirm the change.",
		textFsPortThen:      "SSH then keeps the new port, and the next step drops the old one.",
		textFsComplete:      "The first setup is done: you log in as %s with your key, and root and logins with a password are off.",
		textFsPortOffer:     "Optional: move SSH from port 22 to another port, which keeps away bots that try port 22 only.",
		textFsNothing:       "Nothing is left to change.",
		textKeyFsAdmin:      "create administrator",
		textKeyFsRoot:       "lock root password",
		textTitleFsAdmin:    "Create the administrator",
		textLeadFsAdmin: "The administrator logs in with an SSH key and uses sudo with the password. " +
			"At the first login the password must be changed.",
		textHintFsPassword:  "Hidden while typed. Leave both fields empty and Qatlas Host makes a random password and shows it once.",
		textFieldFsRootKeys: "Keys of root",
		textHintFsRootKeys:  "The keys stored for root, often by your provider. Space ticks the ones the administrator takes over.",
		textHintFsKeys:      "Paste public keys, one per line. They are not shown.",
		textProblemFsKey:    "At least one SSH key is needed: paste one or tick a key of root.",
		textProblemFsPort:   "Enter a port number from %d to %d.",
		textAskFsCreate:     "Create the user %s?",
		textAskFsAdmin:      "Make %s an administrator with sudo and access to Qatlas Host?",
		textAskFsKey:        "Store the SSH key %[2]s for %[1]s?",
		textAskFsLock:       "Lock the password of root?",
		textAskFsConfirm:    "Confirm the move of SSH to port %d?",
		textFsRootRisk:      "Only the password is locked: cron jobs of root and sudo keep working, and you go on as %s with sudo.",
		textFsPassword:      "The password of %[1]s, shown only this once: %[2]s",
		textFsMustChange:    "At the first login %s must choose a new password.",
		textFsThen:          "Then: %s",
		textFsPortDone: "Now open a new SSH connection through port %[3]s and run sudo qhost setup there within %[2]s: it confirms the change. " +
			"Do not close this session before.",
	}
}

func firstSetupGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageFirstSetup: "Ersteinrichtung",
		textFsOff: "Die Ersteinrichtung sichert einen neuen Host: ein Administrator, der sich mit SSH-Schlüssel anmeldet, danach keine " +
			"Anmeldung mit Passwort oder als root. Sie läuft als root: Beende Qatlas Host und starte sie mit sudo qhost setup.",
		textFsFailed:    "Der Host kann nicht gelesen werden: %s",
		textFsRowAdmin:  "Administrator mit SSH-Schlüssel",
		textFsRowTest:   "Anmeldung mit dem Schlüssel getestet",
		textFsRowHarden: "SSH: nur Schlüssel, keine Anmeldung als root",
		textFsRowRoot:   "Passwort von root gesperrt",
		textFsRowPort:   "SSH-Port (optional)",
		textFsDone:      "erledigt",
		textFsOpen:      "offen",
		textFsNext:      "Nächster Schritt",
		textFsAdmin: "Lege den Administrator an, als der du ab jetzt arbeitest: ein Benutzer mit sudo, einem Passwort und deinem SSH-Schlüssel. " +
			"Lässt du das Passwort leer, erzeugt Qatlas Host ein zufälliges und zeigt es einmal an.",
		textFsAdminThen: "Danach meldest du dich in einer neuen Sitzung mit deinem Schlüssel als dieser Benutzer an, um es zu testen.",
		textFsWait: "Teste jetzt die Anmeldung: Öffne auf deinem Rechner ein neues Terminal und melde dich mit deinem Schlüssel als %[1]s an, " +
			"zum Beispiel ssh %[1]s@<dieser Host>. Qatlas Host wartet hier und geht weiter, sobald diese Anmeldung klappt.",
		textFsWaitPassword: "Bei der ersten Anmeldung muss %s ein neues Passwort wählen. SSH schließt danach eventuell die Verbindung, dann melde dich noch einmal an.",
		textFsContinue: "Die Anmeldung als %s klappt. Mach in dieser Anmeldung mit sudo qhost setup weiter: Die nächsten Schritte schalten " +
			"die Anmeldung als root ab und laufen deshalb dort.",
		textFsContinueThen: "Diese Sitzung wird nicht mehr gebraucht, q beendet sie.",
		textFsHarden:       "Nur noch SSH-Anmeldungen mit Schlüssel erlauben: kein Passwort und keine Anmeldung als root.",
		textFsHardenThen:   "Offene Anmeldungen bleiben offen, danach meldet sich jeder mit einem Schlüssel an.",
		textFsRoot:         "Das Passwort von root sperren.",
		textFsRootThen:     "root kann sich danach nicht mehr mit Passwort anmelden, du arbeitest als %s mit sudo.",
		textFsFinish:       "SSH nur noch auf dem neuen Port %d lauschen lassen.",
		textFsPortLogin: "Öffne eine neue SSH-Verbindung über Port %[1]d, zum Beispiel ssh -p %[1]d %[2]s@<dieser Host>, und führe dort " +
			"sudo qhost setup aus.",
		textFsPortLoginThen: "Nur eine Anmeldung über den neuen Port zeigt, dass er erreichbar ist. Ohne sie nimmt der Host eine wartende Änderung zu ihrer Frist zurück.",
		textFsPortConfirm:   "Diese Anmeldung kam über den neuen Port %d: Bestätige die Änderung.",
		textFsPortThen:      "SSH behält dann den neuen Port, und der nächste Schritt gibt den alten auf.",
		textFsComplete:      "Die Ersteinrichtung ist erledigt: Du meldest dich als %s mit deinem Schlüssel an, root und Anmeldungen mit Passwort sind aus.",
		textFsPortOffer:     "Optional: SSH von Port 22 auf einen anderen Port legen. Das hält Bots fern, die nur Port 22 probieren.",
		textFsNothing:       "Es ist nichts mehr zu ändern.",
		textKeyFsAdmin:      "Administrator anlegen",
		textKeyFsRoot:       "root-Passwort sperren",
		textTitleFsAdmin:    "Administrator anlegen",
		textLeadFsAdmin: "Der Administrator meldet sich mit einem SSH-Schlüssel an und nutzt sudo mit dem Passwort. " +
			"Bei der ersten Anmeldung muss er das Passwort ändern.",
		textHintFsPassword:  "Beim Tippen verborgen. Lässt du beide Felder leer, erzeugt Qatlas Host ein zufälliges Passwort und zeigt es einmal an.",
		textFieldFsRootKeys: "Schlüssel von root",
		textHintFsRootKeys:  "Die Schlüssel, die für root hinterlegt sind, oft vom Anbieter. Leertaste hakt die an, die der Administrator übernimmt.",
		textHintFsKeys:      "Öffentliche Schlüssel einfügen, einer je Zeile. Sie werden nicht angezeigt.",
		textProblemFsKey:    "Mindestens ein SSH-Schlüssel ist nötig: Füge einen ein oder hake einen Schlüssel von root an.",
		textProblemFsPort:   "Gib eine Portnummer von %d bis %d ein.",
		textAskFsCreate:     "Den Benutzer %s anlegen?",
		textAskFsAdmin:      "%s zum Administrator mit sudo und Zugang zu Qatlas Host machen?",
		textAskFsKey:        "Den SSH-Schlüssel %[2]s für %[1]s hinterlegen?",
		textAskFsLock:       "Das Passwort von root sperren?",
		textAskFsConfirm:    "Den Wechsel von SSH auf Port %d bestätigen?",
		textFsRootRisk:      "Nur das Passwort wird gesperrt: Cron-Jobs von root und sudo funktionieren weiter, und du arbeitest als %s mit sudo weiter.",
		textFsPassword:      "Das Passwort von %[1]s, nur dieses eine Mal angezeigt: %[2]s",
		textFsMustChange:    "Bei der ersten Anmeldung muss %s ein neues Passwort wählen.",
		textFsThen:          "Danach: %s",
		textFsPortDone: "Öffne jetzt eine neue SSH-Verbindung über Port %[3]s und führe dort innerhalb von %[2]s sudo qhost setup aus: Es bestätigt die Änderung. " +
			"Schließe diese Sitzung nicht vorher.",
	}
}
