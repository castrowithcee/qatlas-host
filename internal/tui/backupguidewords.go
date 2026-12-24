package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// The words of the steps and of their entries. A step is named by its ID and a group of entries by its kind.

func guideTitle(id guided.ID) kittui.TextID { return kittui.TextID("gd.title." + string(id)) }
func guideWhy(id guided.ID) kittui.TextID   { return kittui.TextID("gd.why." + string(id)) }

var guideStepTexts = map[kittui.TextID][2]string{
	"gd.title.target": {"Connect the backup target with its key", "Backup-Ziel mit Schlüssel anbinden"},
	"gd.why.target": {
		"Qatlas Host opens the backups of the old server with the key you saved. Nothing in them changes.",
		"Qatlas Host öffnet die Backups des alten Servers mit dem Schlüssel, den du gesichert hast. Darin ändert sich nichts.",
	},
	"gd.title.snapshot": {"Choose the snapshot", "Stand wählen"},
	"gd.why.snapshot": {
		"Choose the day the server goes back to. The newest snapshot is usually right.",
		"Wähle den Tag, auf den der Server zurückgeht. Meist ist der neueste Stand richtig.",
	},
	"gd.title.compare": {"Compare the old server with this one", "Alten Server mit diesem vergleichen"},
	"gd.why.compare": {
		"See what fits and where conflicts are possible, and choose what comes back. The comparison never locks anything.",
		"Sieh, was passt und wo Konflikte möglich sind, und wähle, was zurückkommt. Der Vergleich sperrt nie etwas.",
	},
	"gd.title.old-server-off": {"Make sure that the old server is off", "Alter Server ist aus"},
	"gd.why.old-server-off": {
		"Two servers with the same stacks, VPN keys and SSH keys disturb each other. Switch the old one off before you go on.",
		"Zwei Server mit denselben Stacks, VPN-Schlüsseln und SSH-Schlüsseln stören einander. Schalte den alten aus, bevor du weitermachst.",
	},
	"gd.title.packages": {"Package sources and packages", "Paketquellen und Pakete"},
	"gd.why.packages": {
		"Installs the packages you had chosen on the old server, with their own sources.",
		"Installiert die Pakete, die du auf dem alten Server gewählt hattest, mit ihren eigenen Quellen.",
	},
	"gd.title.recipes": {"Software recipes and Docker", "Software-Rezepte und Docker"},
	"gd.why.recipes": {
		"Sets up Docker and the tools that Qatlas Host had installed, with their old settings.",
		"Richtet Docker und die Werkzeuge ein, die Qatlas Host installiert hatte, mit ihren alten Einstellungen.",
	},
	"gd.title.accounts": {"Accounts and groups", "Konten und Gruppen"},
	"gd.why.accounts": {
		"Creates the accounts that are missing here. Your own account stays as it is.",
		"Legt die Konten an, die hier fehlen. Dein eigenes Konto bleibt, wie es ist.",
	},
	"gd.title.data": {"Files of the accounts and services", "Dateien der Konten und Dienste"},
	"gd.why.data": {
		"Copies the files back and gives them to their accounts. Files that are here stay.",
		"Kopiert die Dateien zurück und gibt sie ihren Konten. Dateien, die hier sind, bleiben.",
	},
	"gd.title.services": {"Jobs, own units and system settings", "Aufträge, eigene Units und Systemwerte"},
	"gd.why.services": {
		"Brings scheduled jobs, your own services and settings of the system back.",
		"Holt geplante Aufträge, eigene Dienste und Einstellungen des Systems zurück.",
	},
	"gd.title.qhost": {"Qatlas Host with its vault", "Qatlas Host mit seinem Vault"},
	"gd.why.qhost": {
		"Brings the state of Qatlas Host back: channels, credentials and settings. The host service restarts.",
		"Holt den Zustand von Qatlas Host zurück: Kanäle, Zugangsdaten und Einstellungen. Der Host-Dienst startet dabei neu.",
	},
	"gd.title.deploy": {"Deploy services and sources", "Deploy-Dienste und Quellen"},
	"gd.why.deploy": {
		"Sets up the deploy services and binds their Git sources. The stacks stay stopped until their data is back.",
		"Richtet die Deploy-Dienste ein und bindet ihre Git-Quellen. Die Stacks bleiben gestoppt, bis ihre Daten zurück sind.",
	},
	"gd.title.stacks": {"Stacks with their data", "Stacks mit ihren Daten"},
	"gd.why.stacks": {
		"Brings folders, volumes and databases of the stacks back and starts them.",
		"Holt Ordner, Volumes und Datenbanken der Stacks zurück und startet sie.",
	},
	"gd.title.firewall": {"Open ports of the firewall", "Offene Ports der Firewall"},
	"gd.why.firewall": {
		"Opens the ports that everyone could reach on the old server. No port is closed, and your SSH access stays.",
		"Öffnet die Ports, die auf dem alten Server für alle offen waren. Kein Port wird geschlossen, und dein SSH-Zugang bleibt.",
	},
	"gd.title.ssh": {"SSH keys and settings of the server", "SSH-Schlüssel und SSH-Einstellungen"},
	"gd.why.ssh": {
		"Takes the SSH keys of the old server over, so that nobody who knows it gets a warning. Your access stays.",
		"Übernimmt die SSH-Schlüssel des alten Servers, damit niemand, der ihn kennt, eine Warnung bekommt. Dein Zugang bleibt.",
	},
	"gd.title.stations": {"Control stations", "Leitstellen"},
	"gd.why.stations": {
		"Couples the control stations again that managed the old server.",
		"Koppelt die Leitstellen wieder, die den alten Server verwaltet haben.",
	},
	"gd.title.backup": {"Switch the regular backup on", "Regelmäßiges Backup einschalten"},
	"gd.why.backup": {
		"From now on this server saves itself. It stays off until you switch it on.",
		"Ab jetzt sichert sich dieser Server selbst. Das Backup bleibt aus, bis du es einschaltest.",
	},
	"gd.title.doctor": {"Check the host with doctor", "Host mit dem Doctor prüfen"},
	"gd.why.doctor": {
		"The doctor looks for what is broken or missing. The step is done once it finds no error.",
		"Der Doctor sucht, was kaputt ist oder fehlt. Der Schritt ist erledigt, sobald er keinen Fehler findet.",
	},
	"gd.title.reboot": {"Restart the server as a test", "Server zur Probe neu starten"},
	"gd.why.reboot": {
		"Only a restart shows that everything comes up by itself. It ends your session. Afterwards log in again and open this page: the restore goes on here.",
		"Erst ein Neustart zeigt, dass alles von selbst hochkommt. Er beendet deine Sitzung. Melde dich danach neu an und öffne diese Seite: Hier geht es weiter.",
	},
}

// guidePartTexts name the parts of the plan that no entry may stand for.
var guidePartTexts = map[kittui.TextID][2]string{
	"gd.part.deploy-dumps": {"Database dumps of the stacks", "Datenbank-Dumps der Stacks"},
}

var guideKindTexts = map[kittui.TextID][2]string{
	"gd.kind.git source":             {"Git sources", "Git-Quellen"},
	"gd.kind.source":                 {"Package sources", "Paketquellen"},
	"gd.kind.package":                {"Packages", "Pakete"},
	"gd.kind.recipe":                 {"Recipes", "Rezepte"},
	"gd.kind.docker-config":          {"Settings of Docker", "Einstellungen von Docker"},
	"gd.kind.group":                  {"Groups", "Gruppen"},
	"gd.kind.account":                {"Accounts", "Konten"},
	"gd.kind.ssh-keys":               {"Old SSH keys of the accounts", "Alte SSH-Schlüssel der Konten"},
	"gd.kind.numbers":                {"Numbers of the accounts", "Nummern der Konten"},
	"gd.kind.data":                   {"Files and folders", "Dateien und Ordner"},
	"gd.kind.stack":                  {"Stacks", "Stacks"},
	"gd.kind.scheduled jobs":         {"Scheduled jobs", "Geplante Aufträge"},
	"gd.kind.kernel values":          {"Kernel values and limits", "Kernelwerte und Limits"},
	"gd.kind.time zone and language": {"Time zone and language", "Zeitzone und Sprache"},
	"gd.kind.admin rights":           {"Admin rights (sudo)", "Admin-Rechte (sudo)"},
	"gd.kind.own host lines":         {"Own lines of /etc/hosts", "Eigene Zeilen von /etc/hosts"},
	"gd.kind.host name":              {"Host name", "Hostname"},
	"gd.kind.packaged service":       {"Settings of packaged services", "Einstellungen von Paketdiensten"},
	"gd.kind.WireGuard":              {"WireGuard", "WireGuard"},
	"gd.kind.own unit":               {"Own systemd units", "Eigene systemd-Units"},
	"gd.kind.crontab":                {"Crontabs", "Crontabs"},
	"gd.kind.certificate authority":  {"Certificate authorities", "Zertifizierungsstellen"},
	"gd.kind.not taken over":         {"Not taken over", "Nicht übernommen"},
	"gd.kind.state":                  {"State of Qatlas Host", "Zustand von Qatlas Host"},
	"gd.kind.vault":                  {"Vault", "Vault"},
	"gd.kind.history":                {"Load history", "Lastverlauf"},
	"gd.kind.journal":                {"Journal of the old server", "Journal des alten Servers"},
	"gd.kind.configuration":          {"Configuration of Qatlas Host", "Konfiguration von Qatlas Host"},
	"gd.kind.deploy service":         {"Deploy services", "Deploy-Dienste"},
	"gd.kind.open port":              {"Ports", "Ports"},
	"gd.kind.SSH keys of the server": {"SSH keys of the server", "SSH-Schlüssel des Servers"},
	"gd.kind.SSH setting":            {"SSH settings", "SSH-Einstellungen"},
	"gd.kind.control station":        {"Control stations", "Leitstellen"},
}

// guideKind names a kind of entries. One it does not know, as after a newer command, stays as it is.
func (m *Model) guideKind(kind string) string {
	if kind == hostrestore.KindSource && m.bk.guide.open == guided.StepDeploy {
		kind = "git source"
	}
	id := kittui.TextID("gd.kind." + kind)
	if _, ok := guideKindTexts[id]; ok {
		return m.text.Lookup(id)
	}
	return kittui.Escape(kind)
}

// guidePart names a part of the plan.
func (m *Model) guidePart(part string) string {
	if v := m.bk.compare; v != nil {
		for _, p := range v.rowsOf("plan") {
			if p.ID == part && m.lang != i18n.German {
				return kittui.Escape(p.Topic)
			}
		}
	}
	if id := kittui.TextID("gd.part." + part); guidePartTexts[id] != [2]string{} {
		return m.text.Lookup(id)
	}
	if name, ok := comparePartNames[part]; ok && m.lang == i18n.German {
		return name
	}
	return kittui.Escape(strings.TrimPrefix(part, "stack:"))
}

// guideParagraphs are the parts of a text of the commands, which join them with a semicolon.
func guideParagraphs(text string) []string {
	var out []string
	for _, p := range strings.Split(text, "; ") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// guideReasons are the reasons of an entry in the language of the interface. A text without words is the message of a
// command, which stays English behind a sentence that says so. The hint at an option of the command line names the tick
// instead.
func (m *Model) guideReasons(reason string) []string {
	var out []string
	told := m.lang != i18n.German
	for _, p := range guideParagraphs(reason) {
		if before, _, ok := strings.Cut(p, ": add it with --add "); ok {
			_, more, _ := strings.Cut(before, "left out by default, ")
			out = append(out, m.guideReason(leftOutUnlessTicked))
			if p = more; p == "" {
				continue
			}
		}
		text, known := m.guideWords(p)
		if !known && !told && strings.Contains(p, " ") {
			text, told = m.text.Lookup(textGdCommandSays, p), true
		}
		out = append(out, text)
	}
	return out
}

func (m *Model) guideReason(english string) string {
	text, _ := m.guideWords(english)
	return text
}

// guideWords is a text of the commands in the language of the interface, and whether there are words for it.
func (m *Model) guideWords(english string) (string, bool) {
	if m.lang != i18n.German {
		return english, true
	}
	return guideGerman(english)
}

// guideDetail are the parts of the detail of an entry in the language of the interface.
func (m *Model) guideDetail(detail string) []string {
	out := guideParagraphs(detail)
	for i, p := range out {
		out[i] = m.guideReason(p)
	}
	return out
}

// guideFirst is the reason the row shows; all of them stand below the list. That an entry is left out shows its tick, so
// any other reason goes before that.
func (m *Model) guideFirst(reason string) string {
	all := m.guideReasons(reason)
	if len(all) > 1 && all[0] == m.guideReason(leftOutUnlessTicked) {
		all = all[1:]
	}
	if len(all) == 0 {
		return ""
	}
	return all[0]
}

// guideName names an entry in its row: a port with its reason, a stack and a source of another engine with that engine.
func (m *Model) guideName(id, kind, name string) string {
	shown := m.guideReason(name)
	switch {
	case name == "" || name == id:
		return id
	case kind == hostchange.RestoreGroupOpening:
		return id + "  " + shown
	case kind != hostrestore.KindStack && (kind != hostrestore.KindSource || m.bk.guide.open != guided.StepDeploy):
		return shown
	}
	_, engine, _ := strings.Cut(id, ":")
	if engine = strings.TrimRight(strings.TrimSuffix(engine, name), ":/"); engine == "" || engine == "system" {
		return name
	}
	return name + " (" + engine + ")"
}

// leftOutUnlessTicked is the reason of an entry that a step leaves out by itself.
const leftOutUnlessTicked = "left out unless you tick it"

// guideKnow is what the row of an entry says: its first reason, else its detail.
func (m *Model) guideKnow(e hostrestore.Entry) string {
	if first := m.guideFirst(e.Reason); first != "" {
		return first
	}
	return strings.Join(m.guideDetail(e.Detail), ", ")
}
