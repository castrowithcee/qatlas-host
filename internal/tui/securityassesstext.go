package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Assessment page. The subject, why, urgency, check and state texts are looked up by their prefix and
// the kind of finding, the urgency, the check or the state that `qhost security assess` reports; a kind this version
// knows no text for shows the English text of the report.
const (
	textPageAssess     kittui.TextID = "page.assess"
	textKeyAsFix       kittui.TextID = "key.asfix"
	textKeyAsAccept    kittui.TextID = "key.asaccept"
	textKeyAsWithdraw  kittui.TextID = "key.aswithdraw"
	textColAsFinding   kittui.TextID = "col.asfinding"
	textColAsNote      kittui.TextID = "col.asnote"
	textAsEmpty        kittui.TextID = "as.empty"
	textAsNotRead      kittui.TextID = "as.notread"
	textAsNeedRoot     kittui.TextID = "as.needroot"
	textAskAssess      kittui.TextID = "ask.assess"
	textWhatAssess     kittui.TextID = "what.assess"
	textAsScore        kittui.TextID = "as.score"
	textAsOpen         kittui.TextID = "as.open"
	textAsChecked      kittui.TextID = "as.checked"
	textAsWithRoot     kittui.TextID = "as.withroot"
	textAsWithoutRoot  kittui.TextID = "as.withoutroot"
	textAsGaps         kittui.TextID = "as.gaps"
	textAsBans         kittui.TextID = "as.bans"
	textAsBansFailed   kittui.TextID = "as.bansfailed"
	textAsCritical     kittui.TextID = "as.critical"
	textAsImportant    kittui.TextID = "as.important"
	textAsNote         kittui.TextID = "as.note"
	textAsAccepted     kittui.TextID = "as.accepted"
	textAsFixable      kittui.TextID = "as.fixable"
	textAsNoFix        kittui.TextID = "as.nofix"
	textAsFixWhat      kittui.TextID = "as.fixwhat"
	textAsAcceptedWhy  kittui.TextID = "as.acceptedwhy"
	textAskAsFix       kittui.TextID = "ask.asfix"
	textAskAsAccept    kittui.TextID = "ask.asaccept"
	textAskAsReason    kittui.TextID = "ask.asreason"
	textAskAsWithdraw  kittui.TextID = "ask.aswithdraw"
	textTitleAsAccept  kittui.TextID = "title.asaccept"
	textTitleAsReason  kittui.TextID = "title.asreason"
	textLeadAsAccept   kittui.TextID = "lead.asaccept"
	textLeadAsReason   kittui.TextID = "lead.asreason"
	textFieldAsReason  kittui.TextID = "field.asreason"
	textHintAsReason   kittui.TextID = "hint.asreason"
	textAsSubject      kittui.TextID = "as.subject."
	textAsWhy          kittui.TextID = "as.why."
	textAsUrgency      kittui.TextID = "as.urgency."
	textAsCheck        kittui.TextID = "as.check."
	textAsState        kittui.TextID = "as.state."
	textOvAsCritical   kittui.TextID = "ov.ascritical"
	textOvAsImportant  kittui.TextID = "ov.asimportant"
	textOvAsNote       kittui.TextID = "ov.asnote"
	textOvAsNotChecked kittui.TextID = "ov.asnotchecked"
	textOvAsRootHint   kittui.TextID = "ov.asroothint"
)

func assessEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAssess:    "Assessment",
		textKeyAsFix:      "fix it",
		textKeyAsAccept:   "accept",
		textKeyAsWithdraw: "withdraw",
		textColAsFinding:  "Finding",
		textColAsNote:     "Fix or reason",
		textAsEmpty:       "Nothing found.",
		textAsNotRead:     "Not checked yet. Press r to check the host.",
		textAsNeedRoot: "Some checks can only be made as root. Press r: Qatlas Host shows the exact command, sudo qhost security assess, and runs it only after you confirm. " +
			"It only reads, nothing is changed.",
		textAskAssess:     "Check the host with root? Some checks read what only root can read.",
		textWhatAssess:    "sudo asks for your password. Nothing is changed.",
		textAsScore:       "score %d of 100",
		textAsOpen:        "Open: %d critical, %d important, %d notes",
		textAsChecked:     "Checked %s, %s",
		textAsWithRoot:    "with root",
		textAsWithoutRoot: "without root",
		textAsBans:        "Banned addresses now: %d (read from fail2ban and CrowdSec by the host service).",
		textAsBansFailed:  "The number of banned addresses could not be read: the host service did not answer.",
		textAsGaps:        "Not checked in full: %s. The score covers only what was checked.",
		textAsCritical:    "Critical",
		textAsImportant:   "Important",
		textAsNote:        "Notes",
		textAsAccepted:    "Accepted",
		textAsFixable:     "can be fixed here",
		textAsNoFix:       "fix it by hand",
		textAsFixWhat:     "Fix: Qatlas Host runs the host change %s with sudo, after you confirm. You can undo it in Host > Changes.",
		textAsAcceptedWhy: "Accepted on %s. Reason: %s",
		textAskAsFix:      "Fix this finding: %s?",
		textAskAsAccept:   "Accept the finding %s? Reason: %s. It stays in the list as accepted and no longer counts.",
		textAskAsReason:   "Fix this finding: %s? Reason to save: %s",
		textAskAsWithdraw: "Withdraw the acceptance of %s? The finding counts again.",
		textTitleAsAccept: "Accept: %s",
		textTitleAsReason: "Fix: %s",
		textLeadAsAccept: "Accepting says you know about this finding and want it to stay. Qatlas Host saves your reason and the finding in its own file, /etc/qhost/security.json. " +
			"Nothing else on the host changes. The finding stays in the list as accepted and no longer counts for the score. You can withdraw it again.",
		textLeadAsReason:  "This fix needs a reason that only you can give. Qatlas Host saves it with the change. The question shows the exact command.",
		textFieldAsReason: "Reason",
		textHintAsReason:  "A sentence that tells the next person why, for example: only reachable over the company VPN.",
	}
}

// assessFindingsEnglish are the texts of the kinds of findings, urgencies, checks and states, and of the Overview.
func assessFindingsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAsSubject + "ssh.password":           "SSH login with a password",
		textAsSubject + "ssh.root-login":         "SSH login as root",
		textAsSubject + "firewall.inactive":      "no firewall is on",
		textAsSubject + "firewall.default-allow": "ufw lets incoming traffic in by default",
		textAsSubject + "port-reason":            "port %s has no reason",
		textAsSubject + "container-port":         "port %s of the container %s",
		textAsSubject + "updates.security":       "%d security updates waiting",
		textAsSubject + "updates.reboot":         "restart needed",
		textAsSubject + "updates.auto":           "automatic updates are not running",
		textAsSubject + "bans.none":              "nothing bans attackers",
		textAsSubject + "bans.fixed":             "%s bans repeat attackers no longer than others",
		textAsSubject + "bans.database":          "the database of %s is large",
		textAsSubject + "bans.many":              "very many addresses are banned",
		textAsSubject + "admin":                  "administrator %s",
		textAsSubject + "sudo-no-password":       "sudo without a password for %s",
		textAsWhy + "ssh.password":               "Anyone on the internet can try passwords against your SSH login day and night. Keys cannot be guessed that way.",
		textAsWhy + "ssh.root-login":             "Attackers know the account root exists, so they only have to find its password. Log in as your own user and use sudo instead.",
		textAsWhy + "firewall.inactive":          "Without a firewall every service that listens on this host can be reached from the internet, also the ones you forgot about.",
		textAsWhy + "firewall.default-allow":     "The firewall is on but blocks nothing that is not forbidden, so every new service is open to the internet at once. It should block everything and open only what you name.",
		textAsWhy + "port-reason":                "Nobody wrote down why this port is open. A port nobody can explain is one nobody will notice when it should be closed.",
		textAsWhy + "container-port":             "Docker opens this port in front of the firewall, so the firewall rules do not protect it: anyone on the internet can reach the container.",
		textAsWhy + "updates.security":           "A security update closes a hole that is known to attackers. Until it is installed, the hole stays open.",
		textAsWhy + "updates.reboot":             "Updates that are installed already, a new kernel for example, protect you only after a restart.",
		textAsWhy + "updates.auto":               "Security updates are installed only when someone remembers to. Automatic updates close known holes within a day, without you.",
		textAsWhy + "bans.none":                  "Without a tool that bans addresses after failed logins, a bot can try passwords and exploits from one address without end.",
		textAsWhy + "bans.fixed":                 "An address that attacks again after its ban is banned for the same short time again. Save the settings of the tool under Software to ban it longer each time.",
		textAsWhy + "bans.database":              "The database is larger than 256 MB, so the tool slows down and fills the disk. Let it remember blocks for a shorter time in its settings under Software.",
		textAsWhy + "bans.many":                  "At least 2000 addresses are banned at once. The tool sets each of them again when it starts, which can take minutes. A shorter longest block in its settings under Software keeps the number down.",
		textAsWhy + "admin":                      "This user can do everything on the host as root. Whoever takes over this account, or its keys, owns the host. Accept it if it is meant.",
		textAsWhy + "sudo-no-password":           "Whoever gets into this account, with a stolen key or a hijacked session, becomes root without any further hurdle.",
		textAsUrgency + "critical":               "critical",
		textAsUrgency + "important":              "important",
		textAsUrgency + "note":                   "note",
		textAsCheck + "ssh":                      "SSH",
		textAsCheck + "firewall":                 "firewall",
		textAsCheck + "port-reasons":             "port reasons",
		textAsCheck + "container-ports":          "container ports",
		textAsCheck + "security-updates":         "security updates",
		textAsCheck + "auto-updates":             "automatic updates",
		textAsCheck + "ban-tool":                 "ban tool",
		textAsCheck + "ban-growth":               "growth of the bans",
		textAsCheck + "admin-users":              "administrators",
		textAsCheck + "sudo-no-password":         "sudo without a password",
		textAsState + "needs-root":               "needs root",
		textAsState + "not-set-up":               "not set up",
		textAsState + "unavailable":              "not available",
		textOvAsCritical:                         "Critical findings",
		textOvAsImportant:                        "Important findings",
		textOvAsNote:                             "Notes",
		textOvAsNotChecked:                       "Checks that need root did not run",
		textOvAsRootHint:                         "open Security > Assessment and press r",
	}
}

func assessGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageAssess:    "Bewertung",
		textKeyAsFix:      "beheben",
		textKeyAsAccept:   "akzeptieren",
		textKeyAsWithdraw: "zurücknehmen",
		textColAsFinding:  "Befund",
		textColAsNote:     "Behebung oder Grund",
		textAsEmpty:       "Nichts gefunden.",
		textAsNotRead:     "Noch nicht geprüft. Drücke r, um den Host zu prüfen.",
		textAsNeedRoot: "Manche Prüfungen gehen nur mit root. Drücke r: Qatlas Host zeigt den genauen Befehl, sudo qhost security assess, und führt ihn erst nach deiner Bestätigung aus. " +
			"Er liest nur, nichts wird geändert.",
		textAskAssess:     "Den Host mit root prüfen? Manche Prüfungen lesen, was nur root lesen darf.",
		textWhatAssess:    "sudo fragt nach deinem Passwort. Es wird nichts geändert.",
		textAsScore:       "Punktzahl %d von 100",
		textAsOpen:        "Offen: %d kritisch, %d wichtig, %d Hinweise",
		textAsChecked:     "Geprüft am %s, %s",
		textAsWithRoot:    "mit root",
		textAsWithoutRoot: "ohne root",
		textAsBans:        "Jetzt gesperrte Adressen: %d (der Host-Dienst liest sie von fail2ban und CrowdSec).",
		textAsBansFailed:  "Die Zahl der gesperrten Adressen konnte nicht gelesen werden: Der Host-Dienst hat nicht geantwortet.",
		textAsGaps:        "Nicht vollständig geprüft: %s. Die Punktzahl gilt nur für das, was geprüft wurde.",
		textAsCritical:    "Kritisch",
		textAsImportant:   "Wichtig",
		textAsNote:        "Hinweise",
		textAsAccepted:    "Akzeptiert",
		textAsFixable:     "hier behebbar",
		textAsNoFix:       "von Hand beheben",
		textAsFixWhat:     "Behebung: Qatlas Host führt die Host-Änderung %s mit sudo aus, nach deiner Bestätigung. Du kannst sie unter Host > Änderungen rückgängig machen.",
		textAsAcceptedWhy: "Akzeptiert am %s. Grund: %s",
		textAskAsFix:      "Diesen Befund beheben: %s?",
		textAskAsAccept:   "Den Befund %s akzeptieren? Grund: %s. Er bleibt als akzeptiert in der Liste und zählt nicht mehr.",
		textAskAsReason:   "Diesen Befund beheben: %s? Zu speichernder Grund: %s",
		textAskAsWithdraw: "Die Akzeptanz von %s zurücknehmen? Der Befund zählt wieder.",
		textTitleAsAccept: "Akzeptieren: %s",
		textTitleAsReason: "Beheben: %s",
		textLeadAsAccept: "Akzeptieren heißt: Du kennst diesen Befund und willst ihn so lassen. Qatlas Host speichert deinen Grund und den Befund in seiner eigenen Datei /etc/qhost/security.json. " +
			"Sonst ändert sich nichts am Host. Der Befund bleibt als akzeptiert in der Liste und zählt nicht mehr für die Punktzahl. Du kannst ihn wieder zurücknehmen.",
		textLeadAsReason:  "Diese Behebung braucht einen Grund, den nur du geben kannst. Qatlas Host speichert ihn mit der Änderung, die Rückfrage zeigt den genauen Befehl.",
		textFieldAsReason: "Grund",
		textHintAsReason:  "Ein Satz, der der nächsten Person sagt, warum, zum Beispiel: nur über das Firmen-VPN erreichbar.",
	}
}

// assessFindingsGerman are the texts of the kinds of findings, urgencies, checks and states, and of the Overview.
func assessFindingsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAsSubject + "ssh.password":           "SSH-Anmeldung mit Passwort",
		textAsSubject + "ssh.root-login":         "SSH-Anmeldung als root",
		textAsSubject + "firewall.inactive":      "keine Firewall ist an",
		textAsSubject + "firewall.default-allow": "ufw lässt eingehenden Verkehr standardmäßig durch",
		textAsSubject + "port-reason":            "Port %s ohne Grund",
		textAsSubject + "container-port":         "Port %s des Containers %s",
		textAsSubject + "updates.security":       "%d Sicherheitsupdates warten",
		textAsSubject + "updates.reboot":         "Neustart nötig",
		textAsSubject + "updates.auto":           "automatische Updates laufen nicht",
		textAsSubject + "bans.none":              "nichts sperrt Angreifer",
		textAsSubject + "bans.fixed":             "%s sperrt wiederholte Angreifer nicht länger als andere",
		textAsSubject + "bans.database":          "die Datenbank von %s ist groß",
		textAsSubject + "bans.many":              "sehr viele Adressen sind gesperrt",
		textAsSubject + "admin":                  "Administrator %s",
		textAsSubject + "sudo-no-password":       "sudo ohne Passwort für %s",
		textAsWhy + "ssh.password":               "Jeder im Internet kann Tag und Nacht Passwörter gegen deine SSH-Anmeldung probieren. Schlüssel lassen sich so nicht erraten.",
		textAsWhy + "ssh.root-login":             "Angreifer wissen, dass es das Konto root gibt, und müssen nur noch sein Passwort finden. Melde dich als eigener Benutzer an und nutze sudo.",
		textAsWhy + "firewall.inactive":          "Ohne Firewall ist jeder Dienst, der auf diesem Host lauscht, aus dem Internet erreichbar, auch die, die du vergessen hast.",
		textAsWhy + "firewall.default-allow":     "Die Firewall ist an, sperrt aber nur, was ausdrücklich verboten ist. Jeder neue Dienst ist sofort aus dem Internet erreichbar. Sie sollte alles sperren und nur freigeben, was du nennst.",
		textAsWhy + "port-reason":                "Niemand hat notiert, warum dieser Port offen ist. Einen Port, den niemand erklären kann, bemerkt niemand, wenn er geschlossen gehört.",
		textAsWhy + "container-port":             "Docker öffnet diesen Port vor der Firewall, darum schützen ihn die Regeln der Firewall nicht: Jeder im Internet kann den Container erreichen.",
		textAsWhy + "updates.security":           "Ein Sicherheitsupdate schließt eine Lücke, die Angreifern bekannt ist. Bis es installiert ist, bleibt die Lücke offen.",
		textAsWhy + "updates.reboot":             "Bereits installierte Updates, etwa ein neuer Kernel, schützen erst nach einem Neustart.",
		textAsWhy + "updates.auto":               "Sicherheitsupdates werden nur installiert, wenn jemand daran denkt. Automatische Updates schließen bekannte Lücken binnen eines Tages, ohne dich.",
		textAsWhy + "bans.none":                  "Ohne ein Werkzeug, das Adressen nach fehlgeschlagenen Anmeldungen sperrt, kann ein Bot von einer Adresse endlos Passwörter und Angriffe probieren.",
		textAsWhy + "bans.fixed":                 "Eine Adresse, die nach ihrer Sperre wieder angreift, wird wieder nur genauso kurz gesperrt. Speichern Sie die Einstellungen des Werkzeugs unter Software, damit sie jedes Mal länger gesperrt wird.",
		textAsWhy + "bans.database":              "Die Datenbank ist größer als 256 MB. Das Werkzeug wird dadurch langsamer und füllt die Platte. Lassen Sie es Sperren in seinen Einstellungen unter Software kürzer merken.",
		textAsWhy + "bans.many":                  "Mindestens 2000 Adressen sind gleichzeitig gesperrt. Das Werkzeug setzt jede davon beim Start neu, das kann Minuten dauern. Eine kürzere längste Sperre in seinen Einstellungen unter Software hält die Zahl klein.",
		textAsWhy + "admin":                      "Dieser Benutzer darf auf dem Host alles als root. Wer dieses Konto oder seine Schlüssel übernimmt, besitzt den Host. Akzeptiere es, wenn es so gewollt ist.",
		textAsWhy + "sudo-no-password":           "Wer in dieses Konto kommt, mit einem gestohlenen Schlüssel oder einer übernommenen Sitzung, wird ohne weitere Hürde root.",
		textAsUrgency + "critical":               "kritisch",
		textAsUrgency + "important":              "wichtig",
		textAsUrgency + "note":                   "Hinweis",
		textAsCheck + "ssh":                      "SSH",
		textAsCheck + "firewall":                 "Firewall",
		textAsCheck + "port-reasons":             "Port-Gründe",
		textAsCheck + "container-ports":          "Container-Ports",
		textAsCheck + "security-updates":         "Sicherheitsupdates",
		textAsCheck + "auto-updates":             "automatische Updates",
		textAsCheck + "ban-tool":                 "Sperrwerkzeug",
		textAsCheck + "ban-growth":               "Wachstum der Sperren",
		textAsCheck + "admin-users":              "Administratoren",
		textAsCheck + "sudo-no-password":         "sudo ohne Passwort",
		textAsState + "needs-root":               "braucht root",
		textAsState + "not-set-up":               "nicht eingerichtet",
		textAsState + "unavailable":              "nicht verfügbar",
		textOvAsCritical:                         "Kritische Befunde",
		textOvAsImportant:                        "Wichtige Befunde",
		textOvAsNote:                             "Hinweise",
		textOvAsNotChecked:                       "Prüfungen, die root brauchen, liefen nicht",
		textOvAsRootHint:                         "Sicherheit > Bewertung öffnen und r drücken",
	}
}
