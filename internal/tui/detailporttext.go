package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the blocked ports of a stack: the detail section, the form and the word in the overview.
const (
	textDetailBlockedPorts  kittui.TextID = "detail.blockedports"
	textBlockedPortLine     kittui.TextID = "blockedport.line"
	textBlockedPortHint     kittui.TextID = "blockedport.hint"
	textKeyOpenPort         kittui.TextID = "key.openport"
	textTitleStackPort      kittui.TextID = "title.stackport"
	textLeadStackPort       kittui.TextID = "lead.stackport"
	textHintStackPort       kittui.TextID = "hint.stackport"
	textAskStackPort        kittui.TextID = "ask.stackport"
	textOvReasonBlockedPort kittui.TextID = "overview.reason.blockedport"
	textOvMorePorts         kittui.TextID = "overview.moreports"
)

func blockedPortEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailBlockedPorts: "Ports the firewall blocks",
		textBlockedPortLine:    "Port %d/tcp: this stack publishes it, but the firewall does not let it through.",
		textBlockedPortHint: "The firewall also decides for the ports that containers publish, so these ports stay closed to the internet " +
			"until they are opened. {openport} opens one in the firewall for everyone, with a reason you give. Nothing changes until you confirm.",
		textKeyOpenPort:    "open port",
		textTitleStackPort: "Open a blocked port",
		textLeadStackPort: "The firewall also covers the ports that containers publish, so this port is closed to the internet until it is opened. " +
			"This adds a rule that lets everyone on the internet reach it, whatever the stack runs on it. The reason is stored with the rule, " +
			"so anyone who reads the firewall later sees why the port is open. Qatlas Host asks once more before it changes anything.",
		textHintStackPort:       "A port this stack publishes that the firewall blocks.",
		textAskStackPort:        "Open port %s (tcp) in the firewall for everyone? Reason: %s",
		textOvReasonBlockedPort: "port %s blocked",
		textOvMorePorts:         " (+%d)",
	}
}

func blockedPortGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailBlockedPorts: "Ports, die die Firewall sperrt",
		textBlockedPortLine:    "Port %d/tcp: Der Stack veröffentlicht ihn, aber die Firewall lässt ihn nicht durch.",
		textBlockedPortHint: "Die Firewall entscheidet auch über die Ports, die Container veröffentlichen. Darum bleiben diese Ports für das Internet zu, " +
			"bis sie freigegeben sind. {openport} gibt einen in der Firewall für jeden frei, mit einem Grund, den du nennst. Nichts ändert sich vor deiner Bestätigung.",
		textKeyOpenPort:    "Port freigeben",
		textTitleStackPort: "Gesperrten Port freigeben",
		textLeadStackPort: "Die Firewall gilt auch für die Ports, die Container veröffentlichen, darum ist dieser Port für das Internet zu, bis er freigegeben ist. " +
			"Das fügt eine Regel hinzu, die jedem im Internet den Zugriff erlaubt, was auch immer der Stack dort betreibt. Der Grund wird mit der Regel gespeichert, " +
			"so sieht jeder, der die Firewall später liest, warum der Port offen ist. Qatlas Host fragt noch einmal, bevor es etwas ändert.",
		textHintStackPort:       "Ein Port, den dieser Stack veröffentlicht und den die Firewall sperrt.",
		textAskStackPort:        "Port %s (tcp) in der Firewall für jeden freigeben? Grund: %s",
		textOvReasonBlockedPort: "Port %s gesperrt",
		textOvMorePorts:         " (+%d)",
	}
}
