package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kind stack-hold.
const (
	textPropKindHold         kittui.TextID = "prop.kind.hold"
	textPropHoldAction       kittui.TextID = "prop.hold.action"
	textPropHoldReason       kittui.TextID = "prop.hold.reason"
	textPropHoldPause        kittui.TextID = "prop.hold.pause"
	textPropHoldUnpause      kittui.TextID = "prop.hold.unpause"
	textPropHoldPin          kittui.TextID = "prop.hold.pin"
	textPropHoldUnpin        kittui.TextID = "prop.hold.unpin"
	textPropHoldResume       kittui.TextID = "prop.hold.resume"
	textPropHoldPaused       kittui.TextID = "prop.hold.paused"
	textPropHoldMoved        kittui.TextID = "prop.hold.moved"
	textAskProposalHold      kittui.TextID = "ask.prophold"
	textWhatProposalHold     kittui.TextID = "what.prophold"
	textWhatProposalHoldSudo kittui.TextID = "what.prophold.sudo"
	textDonePropHold         kittui.TextID = "done.prophold"
)

func proposalHoldEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindHold:    "stack hold",
		textPropHoldAction:  "action: %s",
		textPropHoldReason:  "reason: %s",
		textPropHoldPause:   "Stack %s: the maintenance window starts no more runs of it until someone unpauses it. Manual runs still work.",
		textPropHoldUnpause: "Stack %s: the maintenance window may run it again.",
		textPropHoldPin:     "Stack %s: its image versions are held. The maintenance window and updates do not change them until someone unpins it.",
		textPropHoldUnpin:   "Stack %s: its image versions may change again, by the maintenance window or an update.",
		textPropHoldResume: "Stack %s: the pause after a failed rollback and the halt of the automatic repair are cleared. " +
			"Nothing is started; the failed commit stays marked.",
		textPropHoldPaused:  "The pause was set because: %s (run %s)",
		textPropHoldMoved:   "The stack %s changed since the proposal was submitted. The proposal cannot be approved; reject it.",
		textAskProposalHold: "Approve proposal %s and run %s on the stack %s?",
		textWhatProposalHold: "Yes marks the proposal as approved and then runs the same command as qhost stack does by hand. " +
			"Right before that the proposal and the stack are read again, and nothing is applied if either differs from what you saw. " +
			"The result is kept on the proposal.",
		textWhatProposalHoldSudo: "Yes runs the command shown. It marks the proposal as approved and then runs the same command as qhost stack does by hand. " +
			"It refuses and applies nothing if the proposal is not the one you see. The result is kept on the proposal.",
		textDonePropHold: "%s is done on the stack %s.",
	}
}

func proposalHoldGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindHold:    "Stack halten",
		textPropHoldAction:  "Aktion: %s",
		textPropHoldReason:  "Grund: %s",
		textPropHoldPause:   "Stack %s: Das Wartungsfenster startet keine Läufe mehr dafür, bis jemand die Pause aufhebt. Manuelle Läufe gehen weiter.",
		textPropHoldUnpause: "Stack %s: Das Wartungsfenster darf ihn wieder ausführen.",
		textPropHoldPin:     "Stack %s: Seine Image-Versionen werden festgehalten. Wartungsfenster und Updates ändern sie nicht, bis jemand sie löst.",
		textPropHoldUnpin:   "Stack %s: Seine Image-Versionen dürfen sich wieder ändern, durch das Wartungsfenster oder ein Update.",
		textPropHoldResume: "Stack %s: Die Pause nach einem gescheiterten Rollback und der Stopp der automatischen Reparatur werden aufgehoben. " +
			"Nichts wird gestartet, der gescheiterte Commit bleibt markiert.",
		textPropHoldPaused:  "Die Pause wurde gesetzt, weil: %s (Lauf %s)",
		textPropHoldMoved:   "Der Stack %s hat sich seit dem Einreichen des Vorschlags geändert. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textAskProposalHold: "Vorschlag %s freigeben und %s auf den Stack %s ausführen?",
		textWhatProposalHold: "Ja markiert den Vorschlag als freigegeben und führt dann denselben Befehl aus wie qhost stack von Hand. " +
			"Direkt davor werden der Vorschlag und der Stack neu gelesen, und nichts wird angewendet, wenn eines von beiden vom Gezeigten abweicht. " +
			"Das Ergebnis bleibt am Vorschlag.",
		textWhatProposalHoldSudo: "Ja führt den gezeigten Befehl aus. Er markiert den Vorschlag als freigegeben und führt dann denselben Befehl aus wie qhost stack von Hand. " +
			"Er lehnt ab und wendet nichts an, wenn der Vorschlag nicht der gezeigte ist. Das Ergebnis bleibt am Vorschlag.",
		textDonePropHold: "%s ist auf dem Stack %s ausgeführt.",
	}
}
