package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Control area: the list of the coupled hosts and the view of one host.
const (
	TextArea kittui.TextID = "area.control"

	textColCtlHost    kittui.TextID = "control.col.host"
	textColCtlState   kittui.TextID = "control.col.state"
	textColCtlVersion kittui.TextID = "control.col.version"
	textColCtlCPU     kittui.TextID = "control.col.cpu"
	textColCtlMemory  kittui.TextID = "control.col.memory"
	textColCtlDisk    kittui.TextID = "control.col.disk"
	textColCtlAlerts  kittui.TextID = "control.col.alerts"
	textColCtlBackup  kittui.TextID = "control.col.backup"
	textColCtlUpdates kittui.TextID = "control.col.updates"
	textColCtlChecked kittui.TextID = "control.col.checked"

	textCtlReachable   kittui.TextID = "control.state.reachable"
	textCtlNotChecked  kittui.TextID = "control.state.notchecked"
	textCtlWaiting     kittui.TextID = "control.state.waiting"
	textCtlUnreachable kittui.TextID = "control.state.unreachable"
	textCtlNever       kittui.TextID = "control.never"
	textCtlNotAvail    kittui.TextID = "control.notavailable"

	textCtlShortNoConn  kittui.TextID = "control.short.noconnection"
	textCtlShortHostKey kittui.TextID = "control.short.hostkey"
	textCtlShortReject  kittui.TextID = "control.short.rejected"
	textCtlShortInvalid kittui.TextID = "control.short.invalid"
	textCtlShortTimeout kittui.TextID = "control.short.timeout"
	textCtlShortOther   kittui.TextID = "control.short.other"

	textCtlWhyNoConn   kittui.TextID = "control.why.noconnection"
	textCtlWhyHostKey  kittui.TextID = "control.why.hostkey"
	textCtlWhyReject   kittui.TextID = "control.why.rejected"
	textCtlWhyInvalid  kittui.TextID = "control.why.invalid"
	textCtlWhyTimeout  kittui.TextID = "control.why.timeout"
	textCtlWhyOther    kittui.TextID = "control.why.other"
	textCtlNextNoConn  kittui.TextID = "control.next.noconnection"
	textCtlNextHostKey kittui.TextID = "control.next.hostkey"
	textCtlNextReject  kittui.TextID = "control.next.rejected"
	textCtlNextInvalid kittui.TextID = "control.next.invalid"
	textCtlNextTimeout kittui.TextID = "control.next.timeout"

	textCtlReading    kittui.TextID = "control.reading"
	textCtlAsking     kittui.TextID = "control.asking"
	textCtlEmpty      kittui.TextID = "control.empty"
	textCtlBackground kittui.TextID = "control.background"
	textCtlNoChannel  kittui.TextID = "control.nochannel"
	textCtlFailed     kittui.TextID = "control.failed"
	textCtlStale      kittui.TextID = "control.stale"

	textCtlPanelState   kittui.TextID = "control.panel.state"
	textCtlPanelReading kittui.TextID = "control.panel.readings"
	textCtlPanelPairing kittui.TextID = "control.panel.pairing"
	textCtlPanelDisks   kittui.TextID = "control.panel.disks"
	textCtlPanelAlerts  kittui.TextID = "control.panel.alerts"
	textCtlNextStep     kittui.TextID = "control.nextstep"
	textCtlNoReadings   kittui.TextID = "control.noreadings"
	textCtlGone         kittui.TextID = "control.gone"

	textCtlFAddress kittui.TextID = "control.f.address"
	textCtlFPort    kittui.TextID = "control.f.port"
	textCtlFKeyType kittui.TextID = "control.f.keytype"
	textCtlFPrint   kittui.TextID = "control.f.fingerprint"
	textCtlFStation kittui.TextID = "control.f.station"
	textCtlFRole    kittui.TextID = "control.f.role"
	textCtlFPaired  kittui.TextID = "control.f.paired"
	textCtlFState   kittui.TextID = "control.f.state"
	textCtlFChecked kittui.TextID = "control.f.checked"
	textCtlFCores   kittui.TextID = "control.f.cores"
	textCtlFLoad    kittui.TextID = "control.f.load"
	textCtlFSwap    kittui.TextID = "control.f.swap"
)

func controlEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		TextArea: "Control",

		textColCtlHost: "Host", textColCtlState: "State", textColCtlVersion: "Version", textColCtlCPU: "CPU",
		textColCtlMemory: "Memory", textColCtlDisk: "Disk /", textColCtlAlerts: "Alerts", textColCtlBackup: "Last backup",
		textColCtlUpdates: "Open updates", textColCtlChecked: "Checked",

		textCtlReachable: "reachable", textCtlNotChecked: "not checked yet", textCtlWaiting: "waiting for admission", textCtlUnreachable: "unreachable",
		textCtlNever: "never", textCtlNotAvail: "not available",

		textCtlShortNoConn: "no connection", textCtlShortHostKey: "host key changed", textCtlShortReject: "access refused",
		textCtlShortInvalid: "invalid answer", textCtlShortTimeout: "no answer in time", textCtlShortOther: "unknown cause",

		textCtlWhyNoConn: "No connection to the address and port could be made. The host may be off, the address or port may be wrong, or a firewall may block this host.",
		textCtlWhyHostKey: "The host key the host showed is not the one saved when it was paired. Nothing was sent: the connection ended before this host logged in. " +
			"The host may have been reinstalled, or someone sits in between.",
		textCtlWhyReject:  "The host did not accept the key of this host. It has removed the access of this control station, or the pairing is gone on its side.",
		textCtlWhyInvalid: "The host answered, but not with a valid answer to the question. It may run another version of Qatlas Host.",
		textCtlWhyTimeout: "The host did not answer in time. It may be off, overloaded or behind a connection that drops packets.",
		textCtlWhyOther:   "The host service named a cause this version of Qatlas Host does not know: %s.",

		textCtlNextNoConn:  "Check that the host runs and that its SSH port is open to this host, then press {reload}.",
		textCtlNextHostKey: "Find out why the key changed. If you trust the change, pair the host again under Host > Control stations. If not, do not use the host until you know.",
		textCtlNextReject:  "Ask the admin of the host to invite this control station again, then pair again under Host > Control stations.",
		textCtlNextInvalid: "Check the version of Qatlas Host on the host, then press {reload}.",
		textCtlNextTimeout: "Check that the host is up, then press {reload}.",

		textCtlReading: "Reading the hosts from the host service ...",
		textCtlAsking:  "Asking the hosts now. This can take a while, and the list stays usable.",
		textCtlEmpty: "No host is coupled to this control station. To couple one, open Host > Control stations and choose 'pair with a host' there. " +
			"The host gives you an invitation to paste there. If another control station of yours is coupled already, {ctldevice} brings its hosts here.",
		textCtlBackground: "This host logs in to each host in the list over SSH every 5 minutes with its own key and asks only fixed read questions: version, load, alerts, last backup, open updates, stacks and the encrypted backup keys this station may keep. " +
			"It changes nothing on the hosts by itself: a proposal is sent only when you send one from the view of a host. Press {reload} to ask them now.",
		textCtlNoChannel: "The hosts cannot be read here: the interface does not reach the host service.",
		textCtlFailed:    "The hosts cannot be read: %s",
		textCtlStale:     "The last read failed. The list shows what was read before.",

		textCtlPanelState: "State", textCtlPanelReading: "Readings", textCtlPanelPairing: "Pairing", textCtlPanelDisks: "File systems",
		textCtlPanelAlerts: "Alerts: out of memory, last 24 h",
		textCtlNextStep:    "Next step: %s",
		textCtlNoReadings:  "The host has not answered yet, so there are no readings.",
		textCtlGone:        "This host is no longer in the list. Press {back} to go back.",

		textCtlFAddress: "Address", textCtlFPort: "Port", textCtlFKeyType: "Host key type", textCtlFPrint: "Host key fingerprint",
		textCtlFStation: "ID of this station on the host", textCtlFRole: "Role", textCtlFPaired: "Paired since",
		textCtlFState: "State", textCtlFChecked: "Last checked", textCtlFCores: "Cores", textCtlFLoad: "Load 1/5/15 min",
		textCtlFSwap: "Swap",
	}
}

func controlGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		TextArea: "Leitstelle",

		textColCtlHost: "Host", textColCtlState: "Zustand", textColCtlVersion: "Version", textColCtlCPU: "CPU",
		textColCtlMemory: "Speicher", textColCtlDisk: "Platte /", textColCtlAlerts: "Alarme", textColCtlBackup: "Letztes Backup",
		textColCtlUpdates: "Offene Updates", textColCtlChecked: "Abgefragt",

		textCtlReachable: "erreichbar", textCtlNotChecked: "noch nicht abgefragt", textCtlWaiting: "wartet auf Zulassung", textCtlUnreachable: "nicht erreichbar",
		textCtlNever: "nie", textCtlNotAvail: "nicht verfügbar",

		textCtlShortNoConn: "keine Verbindung", textCtlShortHostKey: "Host-Key geändert", textCtlShortReject: "Zugang abgewiesen",
		textCtlShortInvalid: "ungültige Antwort", textCtlShortTimeout: "keine Antwort", textCtlShortOther: "unbekannte Ursache",

		textCtlWhyNoConn: "Zu Adresse und Port kam keine Verbindung zustande. Der Host kann aus sein, Adresse oder Port können falsch sein, oder eine Firewall sperrt diesen Host.",
		textCtlWhyHostKey: "Der Host-Key, den der Host gezeigt hat, ist nicht der, der beim Koppeln gespeichert wurde. Es wurde nichts gesendet: Die Verbindung endete, bevor sich dieser Host angemeldet hat. " +
			"Der Host kann neu installiert worden sein, oder jemand sitzt dazwischen.",
		textCtlWhyReject:  "Der Host hat den Schlüssel dieses Hosts nicht angenommen. Er hat den Zugang dieser Leitstelle entfernt, oder die Kopplung ist auf seiner Seite weg.",
		textCtlWhyInvalid: "Der Host hat geantwortet, aber nicht mit einer gültigen Antwort auf die Frage. Er kann eine andere Version von Qatlas Host laufen lassen.",
		textCtlWhyTimeout: "Der Host hat nicht rechtzeitig geantwortet. Er kann aus oder überlastet sein, oder die Verbindung verliert Pakete.",
		textCtlWhyOther:   "Der Host-Dienst nannte eine Ursache, die diese Version von Qatlas Host nicht kennt: %s.",

		textCtlNextNoConn:  "Prüfe, ob der Host läuft und sein SSH-Port für diesen Host offen ist, und drücke dann {reload}.",
		textCtlNextHostKey: "Finde heraus, warum sich der Schlüssel geändert hat. Traust du der Änderung, koppele den Host unter Host > Leitstellen neu. Wenn nicht, nutze den Host nicht, bis du es weißt.",
		textCtlNextReject:  "Bitte den Admin des Hosts, diese Leitstelle neu einzuladen, und koppele dann unter Host > Leitstellen neu.",
		textCtlNextInvalid: "Prüfe die Version von Qatlas Host auf dem Host und drücke dann {reload}.",
		textCtlNextTimeout: "Prüfe, ob der Host läuft, und drücke dann {reload}.",

		textCtlReading: "Die Hosts werden vom Host-Dienst gelesen ...",
		textCtlAsking:  "Die Hosts werden jetzt abgefragt. Das kann dauern, die Liste bleibt bedienbar.",
		textCtlEmpty: "Keine Hosts mit dieser Leitstelle gekoppelt. Zum Koppeln öffne Host > Leitstellen und wähle dort 'mit Host koppeln'. " +
			"Den Einladungstext gibt dir der Host, du fügst ihn dort ein. Ist eine andere deiner Leitstellen schon gekoppelt, bringt {ctldevice} deren Hosts hierher.",
		textCtlBackground: "Dieser Host meldet sich bei jedem Host der Liste alle 5 Minuten per SSH mit seinem eigenen Schlüssel an und stellt nur feste Lesefragen: Version, Auslastung, Alarme, letztes Backup, offene Updates, Stacks und die verschlüsselten Backup-Schlüssel, die diese Leitstelle verwahren darf. " +
			"Er ändert von sich aus nichts auf den Hosts: Ein Vorschlag geht nur raus, wenn du ihn in der Ansicht eines Hosts sendest. Mit {reload} fragst du sie sofort ab.",
		textCtlNoChannel: "Die Hosts lassen sich hier nicht lesen: Die Oberfläche erreicht den Host-Dienst nicht.",
		textCtlFailed:    "Die Hosts lassen sich nicht lesen: %s",
		textCtlStale:     "Das letzte Lesen ist fehlgeschlagen. Die Liste zeigt, was vorher gelesen wurde.",

		textCtlPanelState: "Zustand", textCtlPanelReading: "Messwerte", textCtlPanelPairing: "Kopplung", textCtlPanelDisks: "Dateisysteme",
		textCtlPanelAlerts: "Alarme: Speicher voll, letzte 24 h",
		textCtlNextStep:    "Nächster Schritt: %s",
		textCtlNoReadings:  "Der Host hat noch nicht geantwortet, darum gibt es keine Messwerte.",
		textCtlGone:        "Dieser Host steht nicht mehr in der Liste. Drücke {back}, um zurückzugehen.",

		textCtlFAddress: "Adresse", textCtlFPort: "Port", textCtlFKeyType: "Typ des Host-Keys", textCtlFPrint: "Fingerabdruck des Host-Keys",
		textCtlFStation: "Kennung dieser Leitstelle auf dem Host", textCtlFRole: "Rolle", textCtlFPaired: "Gekoppelt seit",
		textCtlFState: "Zustand", textCtlFChecked: "Zuletzt abgefragt", textCtlFCores: "Kerne", textCtlFLoad: "Last 1/5/15 min",
		textCtlFSwap: "Swap",
	}
}
