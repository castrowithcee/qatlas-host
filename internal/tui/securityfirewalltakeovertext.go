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
)

func firewallTakeoverEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwTakeover:    "Taking the firewall over into ufw",
		textFwTakeReady:   "every rule can be taken over",
		textFwTakeBlocked: "cannot be taken over",
		textFwTakeUnclear: "cannot be taken over: %s",
		textFwTakeAbort: "qhost does not take this firewall over, because it would have to guess what the rules above mean. Nothing was changed. " +
			"Change those rules yourself, or keep the firewall as it is: qhost then only assesses it.",
		textFwTakeHow: "Press N to take %s over in two steps, each with its own question. Step 1 turns ufw on with the rules above while %s stays on. " +
			"Step 2 turns %s off. If you do not log in anew and confirm within %s, qhost takes the step back. Each step can also be undone on Host > Changes.",
		textFwTakePlesk: "Plesk leads this firewall now. After the takeover qhost leads it through ufw, and the firewall of Plesk must not be used any more, " +
			"because what it sets up would come on top of ufw.",
		textKeyFwTakeover:  "take over firewall",
		textAskFwTakeSetup: "Take over the firewall from %s, step 1 of 2: turn ufw on with the rules shown?",
		textAskFwTakeSetupWhat: "qhost turns ufw on with the rules of %s as ufw rules, each for everyone, over IPv4 and IPv6, with the comment \"taken over from ...\". " +
			"%s stays on, so for now a connection must pass both firewalls. Nothing is turned off yet.",
		textAskFwTakeBack: "Before the time is up, log in anew from another terminal and run sudo qhost host confirm <id> (the Overview lists it), " +
			"or qhost takes this step back. The deadline is %s.",
		textAskFwTakeOff:     "Take over the firewall from %s, step 2 of 2: turn %s off?",
		textAskFwTakeOffDone: "Step 1 is done: ufw is on next to %s. Open another terminal now and check that you can still log in.",
		textAskFwTakeOffWhat: "qhost deletes the rules of %s for incoming connections and keeps its services from loading them at the next start. " +
			"From then on ufw alone decides which connections come in. Answer no to keep both firewalls on; step 2 then waits: run sudo qhost host apply firewall.takeover-other-off later.",
	}
}

func firewallTakeoverGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwTakeover:    "Firewall nach ufw übernehmen",
		textFwTakeReady:   "jede Regel lässt sich übernehmen",
		textFwTakeBlocked: "nicht übernehmbar",
		textFwTakeUnclear: "nicht übernehmbar: %s",
		textFwTakeAbort: "qhost übernimmt diese Firewall nicht, weil es raten müsste, was die Regeln oben bedeuten. Es wurde nichts geändert. " +
			"Ändere diese Regeln selbst oder lass die Firewall, wie sie ist: qhost bewertet sie dann nur.",
		textFwTakeHow: "Drücke N, um %s in zwei Schritten zu übernehmen, jeder mit eigener Rückfrage. Schritt 1 schaltet ufw mit den Regeln oben ein, während %s an bleibt. " +
			"Schritt 2 schaltet %s ab. Meldest du dich nicht neu an und bestätigst innerhalb von %s, nimmt qhost den Schritt zurück. Jeden Schritt kannst du auch unter Host > Änderungen rückgängig machen.",
		textFwTakePlesk: "Plesk führt diese Firewall jetzt. Nach der Übernahme führt qhost sie über ufw, und die Firewall von Plesk darf nicht mehr genutzt werden, " +
			"weil das, was sie einrichtet, zu ufw hinzukäme.",
		textKeyFwTakeover:  "Firewall übernehmen",
		textAskFwTakeSetup: "Firewall von %s übernehmen, Schritt 1 von 2: ufw mit den gezeigten Regeln einschalten?",
		textAskFwTakeSetupWhat: "qhost schaltet ufw ein und legt die Regeln von %s als ufw-Regeln an, je für alle, über IPv4 und IPv6, mit dem Kommentar \"taken over from ...\". " +
			"%s bleibt an, darum muss eine Verbindung vorerst beide Firewalls passieren. Noch wird nichts abgeschaltet.",
		textAskFwTakeBack: "Melde dich vor Ablauf der Frist aus einem anderen Terminal neu an und führe sudo qhost host confirm <id> aus (die Übersicht nennt sie), " +
			"sonst nimmt qhost diesen Schritt zurück. Die Frist beträgt %s.",
		textAskFwTakeOff:     "Firewall von %s übernehmen, Schritt 2 von 2: %s abschalten?",
		textAskFwTakeOffDone: "Schritt 1 ist erledigt: ufw ist neben %s an. Öffne jetzt ein weiteres Terminal und prüfe, dass du dich noch anmelden kannst.",
		textAskFwTakeOffWhat: "qhost löscht die Regeln von %s für eingehende Verbindungen und verhindert, dass seine Dienste sie beim nächsten Start laden. " +
			"Danach entscheidet allein ufw, welche Verbindungen hereinkommen. Antworte mit Nein, um beide Firewalls an zu lassen: Schritt 2 wartet dann, führe später sudo qhost host apply firewall.takeover-other-off aus.",
	}
}
