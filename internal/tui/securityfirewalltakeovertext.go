package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the takeover of a firewall that another tool leads, on the Firewall page.
const (
	textFwTakeover         kittui.TextID = "fw.takeover"
	textFwTakeReady        kittui.TextID = "fw.take.ready"
	textFwTakeBlocked      kittui.TextID = "fw.take.blocked"
	textFwTakeUnclear      kittui.TextID = "fw.take.unclear"
	textFwTakeAbort        kittui.TextID = "fw.take.abort"
	textFwTakeHow          kittui.TextID = "fw.take.how"
	textFwTakePlesk        kittui.TextID = "fw.take.plesk"
	textKeyFwTakeover      kittui.TextID = "key.fwtakeover"
	textAskFwTakeSetup     kittui.TextID = "ask.fwtakesetup"
	textAskFwTakeSetupWhat kittui.TextID = "ask.fwtakesetupwhat"
	textAskFwTakeBack      kittui.TextID = "ask.fwtakeback"
	textAskFwTakeOff       kittui.TextID = "ask.fwtakeoff"
	textAskFwTakeOffDone   kittui.TextID = "ask.fwtakeoffdone"
	textAskFwTakeOffWhat   kittui.TextID = "ask.fwtakeoffwhat"
	// textFwTakeCode is the prefix of the note or reason of a rule, followed by its code.
	textFwTakeCode kittui.TextID = "fw.take.code."
)

// takeCodeEnglish and takeCodeGerman are the notes and reasons of the rules by their code; a code that is not here
// shows the English text of the report.
var takeCodeEnglish = map[string]string{
	"unread":           "Qatlas Host cannot read this rule to the end, such as a jump to another chain or a match it does not know",
	"scoped":           "it holds for some senders or network interfaces only, and Qatlas Host takes over rules for everyone only",
	"all-ports":        "it lets in every port of a protocol, or more than tcp and udp, and Qatlas Host takes over rules for named tcp and udp ports only",
	"limit":            "it lets connections in at a limited rate only, which the ufw rules of Qatlas Host do not do",
	"shadow":           "a rule before it blocks some of the same ports, which ufw rules for everyone cannot follow",
	"open":             "the default lets in every port that no rule blocks, but ufw lets in only the ports of its rules",
	"blocked":          "not needed: ufw blocks this by default, as no ufw rule lets it in",
	"closed":           "not needed: it blocks everything no rule before it let in, which ufw does by default",
	"policy":           "not needed: ufw blocks incoming connections by default too",
	"kept":             "left as it is: it belongs to fail2ban or CrowdSec, which work next to ufw",
	"skip-lo":          "not needed: traffic of the host to itself, which ufw lets through itself",
	"skip-established": "not needed: answers to connections already open, which ufw lets through itself",
	"skip-invalid":     "not needed: ufw drops broken packets itself",
	"skip-icmp":        "not needed: ICMP such as ping, whose needed kinds ufw lets through itself",
	"skip-other":       "not needed: it decides nothing about new connections to a port",
}

var takeCodeGerman = map[string]string{
	"unread":           "Qatlas Host kann diese Regel nicht bis zum Ende lesen, etwa einen Sprung in eine andere Kette oder eine Bedingung, die es nicht kennt",
	"scoped":           "sie gilt nur für bestimmte Absender oder Netzwerkschnittstellen, und Qatlas Host übernimmt nur Regeln für alle",
	"all-ports":        "sie lässt jeden Port eines Protokolls oder mehr als tcp und udp durch, und Qatlas Host übernimmt nur Regeln für benannte tcp- und udp-Ports",
	"limit":            "sie lässt Verbindungen nur mit begrenzter Rate durch, was die ufw-Regeln von Qatlas Host nicht können",
	"shadow":           "eine Regel davor sperrt einen Teil derselben Ports, was ufw-Regeln für alle nicht abbilden können",
	"open":             "die Voreinstellung lässt jeden Port durch, den keine Regel sperrt, ufw aber lässt nur die Ports seiner Regeln durch",
	"blocked":          "nicht nötig: ufw sperrt das von sich aus, weil keine ufw-Regel es durchlässt",
	"closed":           "nicht nötig: sie sperrt alles, was keine Regel davor durchließ, wie es ufw von sich aus tut",
	"policy":           "nicht nötig: ufw sperrt eingehende Verbindungen von sich aus auch",
	"kept":             "bleibt, wie sie ist: sie gehört zu fail2ban oder CrowdSec, die neben ufw arbeiten",
	"skip-lo":          "nicht nötig: Verkehr des Hosts zu sich selbst, den ufw selbst durchlässt",
	"skip-established": "nicht nötig: Antworten auf bereits offene Verbindungen, die ufw selbst durchlässt",
	"skip-invalid":     "nicht nötig: ufw verwirft kaputte Pakete selbst",
	"skip-icmp":        "nicht nötig: ICMP wie Ping, dessen nötige Arten ufw selbst durchlässt",
	"skip-other":       "nicht nötig: sie entscheidet nichts über neue Verbindungen zu einem Port",
}

func firewallTakeoverEnglish() map[kittui.TextID]string {
	return withTakeCodes(takeCodeEnglish, map[kittui.TextID]string{
		textFwTakeover:    "Taking the firewall over into ufw",
		textFwTakeReady:   "every rule can be taken over",
		textFwTakeBlocked: "cannot be taken over",
		textFwTakeUnclear: "cannot be taken over: %s",
		textFwTakeAbort: "Qatlas Host does not take this firewall over, because it would have to guess what the rules above mean. Nothing was changed. " +
			"Change those rules yourself, or keep the firewall as it is: Qatlas Host then only assesses it.",
		textFwTakeHow: "Press N to take %s over in two steps, each with its own question. Step 1 turns ufw on with the rules above while %s stays on. " +
			"Step 2 turns %s off. If you do not log in anew and confirm within %s, Qatlas Host takes the step back. Each step can also be undone on Host > Changes.",
		textFwTakePlesk: "Plesk leads this firewall now. After the takeover Qatlas Host leads it through ufw, and the firewall of Plesk must not be used any more, " +
			"because what it sets up would come on top of ufw.",
		textKeyFwTakeover:  "take over firewall",
		textAskFwTakeSetup: "Take over the firewall from %s, step 1 of 2: turn ufw on with the rules shown?",
		textAskFwTakeSetupWhat: "Qatlas Host turns ufw on with the rules of %s as ufw rules, each for everyone, over IPv4 and IPv6, with the comment \"taken over from ...\". " +
			"%s stays on, so for now a connection must pass both firewalls. Nothing is turned off yet.",
		textAskFwTakeBack: "Before the time is up, log in anew from another terminal and run sudo qhost host confirm <id> (the Overview lists it), " +
			"or Qatlas Host takes this step back. The deadline is %s.",
		textAskFwTakeOff:     "Take over the firewall from %s, step 2 of 2: turn %s off?",
		textAskFwTakeOffDone: "Step 1 is done: ufw is on next to %s. Open another terminal now and check that you can still log in.",
		textAskFwTakeOffWhat: "Qatlas Host deletes the rules of %s for incoming connections and keeps its services from loading them at the next start. " +
			"From then on ufw alone decides which connections come in. Answer no to keep both firewalls on. Step 2 then waits: run sudo qhost host apply firewall.takeover-other-off later.",
	})
}

func firewallTakeoverGerman() map[kittui.TextID]string {
	return withTakeCodes(takeCodeGerman, map[kittui.TextID]string{
		textFwTakeover:    "Firewall nach ufw übernehmen",
		textFwTakeReady:   "jede Regel lässt sich übernehmen",
		textFwTakeBlocked: "nicht übernehmbar",
		textFwTakeUnclear: "nicht übernehmbar: %s",
		textFwTakeAbort: "Qatlas Host übernimmt diese Firewall nicht, weil es raten müsste, was die Regeln oben bedeuten. Es wurde nichts geändert. " +
			"Ändere diese Regeln selbst oder lass die Firewall, wie sie ist: Qatlas Host bewertet sie dann nur.",
		textFwTakeHow: "Drücke N, um %s in zwei Schritten zu übernehmen, jeder mit eigener Rückfrage. Schritt 1 schaltet ufw mit den Regeln oben ein, während %s an bleibt. " +
			"Schritt 2 schaltet %s ab. Meldest du dich nicht neu an und bestätigst innerhalb von %s, nimmt Qatlas Host den Schritt zurück. Jeden Schritt kannst du auch unter Host > Änderungen rückgängig machen.",
		textFwTakePlesk: "Plesk führt diese Firewall jetzt. Nach der Übernahme führt Qatlas Host sie über ufw, und die Firewall von Plesk darf nicht mehr genutzt werden, " +
			"weil das, was sie einrichtet, zu ufw hinzukäme.",
		textKeyFwTakeover:  "Firewall übernehmen",
		textAskFwTakeSetup: "Firewall von %s übernehmen, Schritt 1 von 2: ufw mit den gezeigten Regeln einschalten?",
		textAskFwTakeSetupWhat: "Qatlas Host schaltet ufw ein und legt die Regeln von %s als ufw-Regeln an, je für alle, über IPv4 und IPv6, mit dem Kommentar \"taken over from ...\". " +
			"%s bleibt an, darum muss eine Verbindung vorerst beide Firewalls passieren. Noch wird nichts abgeschaltet.",
		textAskFwTakeBack: "Melde dich vor Ablauf der Frist aus einem anderen Terminal neu an und führe sudo qhost host confirm <id> aus (die Übersicht nennt sie), " +
			"sonst nimmt Qatlas Host diesen Schritt zurück. Die Frist beträgt %s.",
		textAskFwTakeOff:     "Firewall von %s übernehmen, Schritt 2 von 2: %s abschalten?",
		textAskFwTakeOffDone: "Schritt 1 ist erledigt: ufw ist neben %s an. Öffne jetzt ein weiteres Terminal und prüfe, dass du dich noch anmelden kannst.",
		textAskFwTakeOffWhat: "Qatlas Host löscht die Regeln von %s für eingehende Verbindungen und verhindert, dass seine Dienste sie beim nächsten Start laden. " +
			"Danach entscheidet allein ufw, welche Verbindungen hereinkommen. Antworte mit Nein, um beide Firewalls an zu lassen: Schritt 2 wartet dann, führe später sudo qhost host apply firewall.takeover-other-off aus.",
	})
}

func withTakeCodes(codes map[string]string, texts map[kittui.TextID]string) map[kittui.TextID]string {
	for code, text := range codes {
		texts[textFwTakeCode+kittui.TextID(code)] = text
	}
	return texts
}
