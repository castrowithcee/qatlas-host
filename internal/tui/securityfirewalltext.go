package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Firewall page. The kind, control, rules and reach texts are looked up by their prefix and the
// value `qhost host firewall` reports.
const (
	textPageFirewall      kittui.TextID = "page.firewall"
	textAskFirewall       kittui.TextID = "ask.firewall"
	textWhatFirewall      kittui.TextID = "what.firewall"
	textFwNotRead         kittui.TextID = "fw.notread"
	textFwNeedRoot        kittui.TextID = "fw.needroot"
	textFwFirewall        kittui.TextID = "fw.firewall"
	textFwControl         kittui.TextID = "fw.control"
	textFwRules           kittui.TextID = "fw.rules"
	textFwDocker          kittui.TextID = "fw.docker"
	textFwNoDocker        kittui.TextID = "fw.nodocker"
	textFwPorts           kittui.TextID = "fw.ports"
	textFwNoPorts         kittui.TextID = "fw.noports"
	textFwMore            kittui.TextID = "fw.more"
	textFwOriginHost      kittui.TextID = "fw.originhost"
	textFwOriginHostUser  kittui.TextID = "fw.originhostuser"
	textFwOriginContainer kittui.TextID = "fw.origincontainer"
	textFwOriginFirewall  kittui.TextID = "fw.originfirewall"
	textFwKind            kittui.TextID = "fw.kind."
	textFwControlPrefix   kittui.TextID = "fw.control."
	textFwRulesPrefix     kittui.TextID = "fw.rules."
	textFwReach           kittui.TextID = "fw.reach."
	textFwNote            kittui.TextID = "fw.note."
)

func firewallEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageFirewall: "Firewall",
		textAskFirewall:  "Read the firewall and the ports that can be reached? The rules of the firewall are readable for root only.",
		textWhatFirewall: "sudo asks for your password. Nothing is changed.",
		textFwNotRead:    "Not read yet.",
		textFwNeedRoot: "Whether the firewall lets a port through is unknown: its rules can be read as root only. Press R, Qatlas Host shows the exact command, " +
			"sudo qhost host firewall, and runs it only after you confirm. You can run it yourself in another terminal as well. It only reads, nothing is changed.",
		textFwFirewall:        "Firewall",
		textFwControl:         "Who leads it",
		textFwRules:           "Rules",
		textFwDocker:          "Docker uses",
		textFwNoDocker:        "Docker is not installed",
		textFwPorts:           "Ports that can be reached",
		textFwNoPorts:         "No port listens or is published.",
		textFwMore:            "and %d more, qhost host firewall lists all of them",
		textFwOriginHost:      "host: %s",
		textFwOriginHostUser:  "host: %s",
		textFwOriginContainer: "container %s (%s)",
		textFwOriginFirewall:  "open in the firewall, nothing listens",
		textFwKind + "ufw":    "ufw", textFwKind + "firewalld": "firewalld", textFwKind + "nftables": "nftables",
		textFwKind + "iptables": "iptables", textFwKind + "plesk": "Plesk firewall", textFwKind + "none": "none found",
		textFwControlPrefix + "can-lead":    "Qatlas Host can lead it",
		textFwControlPrefix + "assess-only": "Qatlas Host only assesses it",
		textFwControlPrefix + "foreign":     "another tool leads it, Qatlas Host only assesses it",
		textFwRulesPrefix + "read":          "read",
		textFwRulesPrefix + "needs-root":    "not read, they need root",
		textFwRulesPrefix + "unsupported":   "cannot be assessed yet",
		textFwRulesPrefix + "failed":        "could not be read",
		textFwNote + "plesk":                "Plesk leads this firewall: Qatlas Host only assesses it and changes it only after you take it over.",
		textFwNote + "ufw-off":              "ufw is installed but turned off.",
		textFwNote + "none-no-root":         "No firewall service is active. Rules that were loaded by hand are visible to root only.",
		textFwNote + "hand-loaded":          "The rules were loaded by hand or by another tool, no firewall service leads them.",
		textFwNote + "none":                 "No firewall is active.",
		textFwNote + "unsupported":          "Qatlas Host cannot assess the rules of %s yet.",
		textFwNote + "rules-failed":         "The rules of the firewall could not be read, so it is unknown whether it lets a port through.",
		textFwNote + "no-services":          "The deploy services could not be listed, so the ports of containers are not shown: %s",
		textFwNote + "no-deploy":            "No deploy service is set up, so the ports of containers are not shown.",
		textFwNote + "engine-failed":        "The deploy service of the %s engine could not be asked (%s), so its container ports are not shown.",
		textFwNote + "ports-failed":         "The ports of the container %s could not be read (%s).",
		textFwNote + "bare-engines":         "Containers of Docker engines without a deploy service are not read.",
		textFwNote + "containers-inactive":  "The firewall for containers is set up, but its table was not loaded at the start (the unit qhost-firewall-containers.service is not active), so Docker publishes ports past firewalld. Check systemctl status qhost-firewall-containers.service and, with SELinux, the journal.",
		textFwReach + "open":                "let through",
		textFwReach + "blocked":             "blocked",
		textFwReach + "limited":             "open to some only",
		textFwReach + "local":               "this host only",
		textFwReach + "unknown":             "unknown",
	}
}

func firewallGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageFirewall: "Firewall",
		textAskFirewall:  "Die Firewall und die erreichbaren Ports lesen? Die Regeln der Firewall darf nur root lesen.",
		textWhatFirewall: "sudo fragt nach deinem Passwort. Es wird nichts geändert.",
		textFwNotRead:    "Noch nicht gelesen.",
		textFwNeedRoot: "Ob die Firewall einen Port durchlässt, ist unbekannt: Ihre Regeln darf nur root lesen. Drücke R, Qatlas Host zeigt den genauen Befehl, " +
			"sudo qhost host firewall, und führt ihn erst nach deiner Bestätigung aus. Du kannst ihn auch selbst in einem anderen Terminal ausführen. Er liest nur, es wird nichts geändert.",
		textFwFirewall:        "Firewall",
		textFwControl:         "Wer sie führt",
		textFwRules:           "Regeln",
		textFwDocker:          "Docker nutzt",
		textFwNoDocker:        "Docker ist nicht installiert",
		textFwPorts:           "Erreichbare Ports",
		textFwNoPorts:         "Kein Port lauscht oder ist veröffentlicht.",
		textFwMore:            "und %d weitere, qhost host firewall listet alle auf",
		textFwOriginHost:      "Host: %s",
		textFwOriginHostUser:  "Host: %s",
		textFwOriginContainer: "Container %s (%s)",
		textFwOriginFirewall:  "in der Firewall offen, nichts lauscht",
		textFwKind + "ufw":    "ufw", textFwKind + "firewalld": "firewalld", textFwKind + "nftables": "nftables",
		textFwKind + "iptables": "iptables", textFwKind + "plesk": "Plesk-Firewall", textFwKind + "none": "keine gefunden",
		textFwControlPrefix + "can-lead":    "Qatlas Host kann sie führen",
		textFwControlPrefix + "assess-only": "Qatlas Host bewertet sie nur",
		textFwControlPrefix + "foreign":     "ein anderes Werkzeug führt sie, Qatlas Host bewertet sie nur",
		textFwRulesPrefix + "read":          "gelesen",
		textFwRulesPrefix + "needs-root":    "nicht gelesen, sie brauchen root",
		textFwRulesPrefix + "unsupported":   "noch nicht bewertbar",
		textFwRulesPrefix + "failed":        "konnten nicht gelesen werden",
		textFwNote + "plesk":                "Plesk führt diese Firewall: Qatlas Host bewertet sie nur und ändert sie erst, nachdem du sie übernommen hast.",
		textFwNote + "ufw-off":              "ufw ist installiert, aber ausgeschaltet.",
		textFwNote + "none-no-root":         "Kein Firewall-Dienst ist aktiv. Regeln, die von Hand geladen wurden, sieht nur root.",
		textFwNote + "hand-loaded":          "Die Regeln wurden von Hand oder von einem anderen Werkzeug geladen, kein Firewall-Dienst führt sie.",
		textFwNote + "none":                 "Keine Firewall ist aktiv.",
		textFwNote + "unsupported":          "Qatlas Host kann die Regeln von %s noch nicht bewerten.",
		textFwNote + "rules-failed":         "Die Regeln der Firewall konnten nicht gelesen werden, darum ist unbekannt, ob sie einen Port durchlässt.",
		textFwNote + "no-services":          "Die Deploy-Dienste konnten nicht aufgelistet werden, darum fehlen die Ports der Container: %s",
		textFwNote + "no-deploy":            "Kein Deploy-Dienst ist eingerichtet, darum fehlen die Ports der Container.",
		textFwNote + "engine-failed":        "Der Deploy-Dienst der Engine %s konnte nicht gefragt werden (%s), darum fehlen die Ports seiner Container.",
		textFwNote + "ports-failed":         "Die Ports des Containers %s konnten nicht gelesen werden (%s).",
		textFwNote + "bare-engines":         "Container von Docker-Engines ohne Deploy-Dienst werden nicht gelesen.",
		textFwNote + "containers-inactive":  "Die Firewall für Container ist eingerichtet, aber ihre Tabelle wurde beim Start nicht geladen (die Unit qhost-firewall-containers.service ist nicht aktiv), darum veröffentlicht Docker Ports an firewalld vorbei. Prüfe systemctl status qhost-firewall-containers.service und, mit SELinux, das Journal.",
		textFwReach + "open":                "durchgelassen",
		textFwReach + "blocked":             "gesperrt",
		textFwReach + "limited":             "nur für einige offen",
		textFwReach + "local":               "nur dieser Host",
		textFwReach + "unknown":             "unbekannt",
	}
}
