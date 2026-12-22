package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the permissions of a coupled host and of the changes that run without an approval.
const (
	textCtlPanelPermissions  kittui.TextID = "control.panel.permissions"
	textCtlPermReading       kittui.TextID = "ctld.reading"
	textCtlPermUnsupported   kittui.TextID = "ctld.unsupported"
	textCtlPermAllProposed   kittui.TextID = "ctld.allproposed"
	textCtlPermNone          kittui.TextID = "ctld.none"
	textCtlPermSome          kittui.TextID = "ctld.some"
	textCtlPermUntil         kittui.TextID = "ctld.until"
	textCtlPermKey           kittui.TextID = "ctld.key"
	textCtlDoRestartService  kittui.TextID = "ctld.do.restartservice"
	textCtlOrders            kittui.TextID = "ctld.orders"
	textCtlOrdersUnsupported kittui.TextID = "ctld.ordersunsupported"
	textCtlOrderRunning      kittui.TextID = "ctld.order.running"
	textCtlOrderDone         kittui.TextID = "ctld.order.done"
	textCtlOrderFailed       kittui.TextID = "ctld.order.failed"
	textCtlOrderUnclear      kittui.TextID = "ctld.order.unclear"

	textTitleCtlDirectService kittui.TextID = "title.ctldirectservice"
	textLeadCtlDirectService  kittui.TextID = "lead.ctldirectservice"
	textAskCtlDirectService   kittui.TextID = "ask.ctldirectservice"
	textWhatCtlDirect         kittui.TextID = "what.ctldirect"
	textAnswerCtlDirect       kittui.TextID = "answer.ctldirect"
	textCtlDirectFailed       kittui.TextID = "ctld.failed"
	textCtlFellBack           kittui.TextID = "ctld.fellback"
	textCtlRanDone            kittui.TextID = "ctld.ran.done"
	textCtlRanFailed          kittui.TextID = "ctld.ran.failed"
	textCtlRanRunning         kittui.TextID = "ctld.ran.running"
	textCtlRanUnclear         kittui.TextID = "ctld.ran.unclear"
	textCtlRanNote            kittui.TextID = "ctld.ran.note"
	textCtlRanFailedNote      kittui.TextID = "ctld.ran.failednote"
	textCtlRanUnclearNote     kittui.TextID = "ctld.ran.unclearnote"
)

func ctlDirectEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCtlPanelPermissions: "Permissions",
		textCtlPermReading:      "Reading the permissions from the host ...",
		textCtlPermUnsupported:  "This host knows no permissions. Every action becomes a proposal.",
		textCtlPermAllProposed:  "Every action becomes a proposal.",
		textCtlPermNone:         "This host permits nothing without an approval. Every action becomes a proposal.",
		textCtlPermSome:         "These run directly, without an approval on the host. Everything else becomes a proposal.",
		textCtlPermUntil:        "until %s",
		textCtlPermKey: "Key of this station, which the administrator of the host enters to turn a group on under " +
			"Host > Control stations > Permissions:",
		textCtlDoRestartService: "restart services", textCtlOrders: "Direct actions:",
		textCtlOrdersUnsupported: "This host does not list direct actions.",
		textCtlOrderRunning:      "running", textCtlOrderDone: "done", textCtlOrderFailed: "failed", textCtlOrderUnclear: "unclear",

		textTitleCtlDirectService: "Restart a service",
		textLeadCtlDirectService:  "Restarts one service directly, because the host permits it. The reason only goes with a proposal.",
		textAskCtlDirectService:   "Restart the service %s on %s now?",
		textWhatCtlDirect:         "It runs directly on %s, without an approval there. It is sent once.",
		textAnswerCtlDirect:       "yes, run it now",
		textCtlDirectFailed:       "The action could not be run.",
		textCtlFellBack:           "Nothing ran directly, because the action needs an approval.",
		textCtlRanDone:            "Done on %s.",
		textCtlRanFailed:          "The action failed on %s.",
		textCtlRanRunning:         "The action is still running on %s.",
		textCtlRanUnclear:         "Outcome unclear on %s.",
		textCtlRanNote:            "The list shows the outcome.",
		textCtlRanFailedNote:      "Why it failed is shown on that host only.",
		textCtlRanUnclearNote:     "It is unclear whether the action ran. Do not send it again before you know.",
	}
}

func ctlDirectGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textCtlPanelPermissions: "Berechtigungen",
		textCtlPermReading:      "Die Berechtigungen werden vom Host gelesen ...",
		textCtlPermUnsupported:  "Dieser Host kennt keine Berechtigungen. Jede Aktion wird ein Vorschlag.",
		textCtlPermAllProposed:  "Jede Aktion wird ein Vorschlag.",
		textCtlPermNone:         "Dieser Host erlaubt nichts ohne Genehmigung. Jede Aktion wird ein Vorschlag.",
		textCtlPermSome:         "Das läuft direkt, ohne Genehmigung auf dem Host. Alles andere wird ein Vorschlag.",
		textCtlPermUntil:        "bis %s",
		textCtlPermKey: "Schlüssel dieser Leitstelle, den der Admin des Hosts zum Einschalten einer Gruppe unter " +
			"Host > Leitstellen > Berechtigungen eingibt:",
		textCtlDoRestartService: "Dienste neu starten", textCtlOrders: "Direkte Aktionen:",
		textCtlOrdersUnsupported: "Dieser Host listet keine direkten Aktionen.",
		textCtlOrderRunning:      "läuft", textCtlOrderDone: "erledigt", textCtlOrderFailed: "fehlgeschlagen", textCtlOrderUnclear: "unklar",

		textTitleCtlDirectService: "Dienst neu starten",
		textLeadCtlDirectService:  "Startet einen Dienst direkt neu, weil der Host es erlaubt. Der Grund geht nur mit einem Vorschlag mit.",
		textAskCtlDirectService:   "Den Dienst %s auf %s jetzt neu starten?",
		textWhatCtlDirect:         "Es läuft direkt auf %s, ohne Genehmigung dort. Es wird genau einmal gesendet.",
		textAnswerCtlDirect:       "ja, jetzt ausführen",
		textCtlDirectFailed:       "Die Aktion konnte nicht ausgeführt werden.",
		textCtlFellBack:           "Nichts lief direkt, weil die Aktion eine Genehmigung braucht.",
		textCtlRanDone:            "Auf %s erledigt.",
		textCtlRanFailed:          "Die Aktion ist auf %s fehlgeschlagen.",
		textCtlRanRunning:         "Die Aktion läuft auf %s noch.",
		textCtlRanUnclear:         "Ausgang auf %s unklar.",
		textCtlRanNote:            "Die Liste zeigt den Ausgang.",
		textCtlRanFailedNote:      "Warum sie fehlschlug, zeigt nur dieser Host.",
		textCtlRanUnclearNote:     "Es ist unklar, ob die Aktion gelaufen ist. Sende sie nicht erneut, bevor du es weißt.",
	}
}
