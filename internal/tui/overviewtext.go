package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

const (
	textAreaOverview kittui.TextID = "area.overview"

	textOvAreaMonitoring kittui.TextID = "overview.area.monitoring"
	textUsageLoading     kittui.TextID = "usage.loading"
	textUsageCPU         kittui.TextID = "usage.cpu"
	textUsageLoad        kittui.TextID = "usage.load"
	textUsageCores       kittui.TextID = "usage.cores"
	textUsageMemory      kittui.TextID = "usage.memory"
	textUsageSwap        kittui.TextID = "usage.swap"
	textUsageNoStream    kittui.TextID = "usage.nostream"
	textUsageStreamsBusy kittui.TextID = "usage.streamsbusy"
	textUsageUnreachable kittui.TextID = "usage.unreachable"
	textUsageStale       kittui.TextID = "usage.stale"
	textUsageNoSource    kittui.TextID = "usage.nosource"

	textOvKeyOpen           kittui.TextID = "overview.key.open"
	textOvCardRunning       kittui.TextID = "overview.card.running"
	textOvCardStopped       kittui.TextID = "overview.card.stopped"
	textOvCardPaused        kittui.TextID = "overview.card.paused"
	textOvCardFindings      kittui.TextID = "overview.card.findings"
	textOvCardUpdates       kittui.TextID = "overview.card.updates"
	textOvCardUnhealthy     kittui.TextID = "overview.card.unhealthy"
	textOvCardProposals     kittui.TextID = "overview.card.proposals"
	textOvTitleServices     kittui.TextID = "overview.services"
	textOvTitleAttention    kittui.TextID = "overview.attention"
	textOvTitleRuns         kittui.TextID = "overview.runs"
	textOvNoAttention       kittui.TextID = "overview.noattention"
	textOvNoRuns            kittui.TextID = "overview.noruns"
	textOvServiceHost       kittui.TextID = "overview.service.host"
	textOvServiceDeploy     kittui.TextID = "overview.service.deploy"
	textOvStateReachable    kittui.TextID = "overview.state.reachable"
	textOvStateUnreachable  kittui.TextID = "overview.state.unreachable"
	textOvStateMissing      kittui.TextID = "overview.state.missing"
	textOvReasonFailed      kittui.TextID = "overview.reason.failed"
	textOvReasonRollback    kittui.TextID = "overview.reason.rollback"
	textOvReasonData        kittui.TextID = "overview.reason.data"
	textOvReasonUnreadable  kittui.TextID = "overview.reason.unreadable"
	textOvReasonContainer   kittui.TextID = "overview.reason.container"
	textOvReasonHalted      kittui.TextID = "overview.reason.halted"
	textOvReasonFindings    kittui.TextID = "overview.reason.findings"
	textOvReasonWarnings    kittui.TextID = "overview.reason.warnings"
	textOvReasonLimitNear   kittui.TextID = "overview.reason.limitnear"
	textOvReasonUncommitted kittui.TextID = "overview.reason.uncommitted"
	textOvReasonNotReady    kittui.TextID = "overview.reason.notready"
	textOvBreakIn           kittui.TextID = "overview.breakin"
	textOvBreakInWho        kittui.TextID = "overview.breakin.who"
	textOvBreakInMore       kittui.TextID = "overview.breakin.more"
	textOvFindings          kittui.TextID = "overview.findings"
)

func overviewEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaOverview:     "Overview",
		textOvAreaMonitoring: "Monitoring",
		textUsageLoading:     "Reading the load of the host ...",
		textUsageCPU:         "CPU",
		textUsageLoad:        "Load",
		textUsageCores:       "%d cores",
		textUsageMemory:      "Memory",
		textUsageSwap:        "Swap",
		textUsageNoStream:    "Read every %d s: the host service has no live stream.",
		textUsageStreamsBusy: "Read every %d s: all live streams of the host service are in use.",
		textUsageUnreachable: "The host service cannot be reached. %s",
		textUsageStale:       "The values are not current. %s",
		textUsageNoSource:    "The load of the host cannot be read.",

		textOvKeyOpen:           "open",
		textOvRestore:           "A restore of this host is not finished",
		textOvRestoreGo:         "continue",
		textOvCardRunning:       "Running",
		textOvCardStopped:       "Stopped",
		textOvCardPaused:        "Paused",
		textOvCardFindings:      "Findings",
		textOvCardUpdates:       "Updates",
		textOvCardUnhealthy:     "Unhealthy",
		textOvCardProposals:     "Proposals",
		textOvTitleServices:     "Services",
		textOvTitleAttention:    "Attention",
		textOvTitleRuns:         "Recent runs",
		textOvNoAttention:       "Nothing needs attention.",
		textOvNoRuns:            "No runs yet. A commit or a deploy starts one.",
		textOvServiceHost:       "Host service",
		textOvServiceDeploy:     "Deploy service",
		textOvStateReachable:    "reachable",
		textOvStateUnreachable:  "unreachable",
		textOvStateMissing:      "missing",
		textOvReasonFailed:      "failed",
		textOvReasonRollback:    "rollback",
		textOvReasonData:        "data",
		textOvReasonUnreadable:  "unreadable",
		textOvReasonContainer:   "container",
		textOvReasonHalted:      "halted",
		textOvReasonFindings:    "findings",
		textOvReasonWarnings:    "warnings",
		textOvReasonLimitNear:   "near a limit, see the stack",
		textOvReasonUncommitted: "uncommitted",
		textOvReasonNotReady:    "not ready",
		textOvBreakIn:           "Break-in suspected",
		textOvBreakInWho:        "%s from %s",
		textOvBreakInMore:       "%d more",
		textOvFindings:          "Open findings",
	}
}

func overviewGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaOverview:     "Übersicht",
		textOvAreaMonitoring: "Überwachung",
		textUsageLoading:     "Die Auslastung des Hosts wird gelesen ...",
		textUsageCPU:         "CPU",
		textUsageLoad:        "Last",
		textUsageCores:       "%d Kerne",
		textUsageMemory:      "Arbeitsspeicher",
		textUsageSwap:        "Swap",
		textUsageNoStream:    "Alle %d s gelesen: Der Host-Dienst hat keinen Live-Stream.",
		textUsageStreamsBusy: "Alle %d s gelesen: Der Host-Dienst hat keinen freien Live-Stream mehr.",
		textUsageUnreachable: "Der Host-Dienst ist nicht erreichbar. %s",
		textUsageStale:       "Die Werte sind nicht aktuell. %s",
		textUsageNoSource:    "Die Auslastung des Hosts kann nicht gelesen werden.",

		textOvKeyOpen:           "öffnen",
		textOvRestore:           "Wiederherstellung dieses Hosts ist nicht fertig",
		textOvRestoreGo:         "weitermachen",
		textOvCardRunning:       "Laufend",
		textOvCardStopped:       "Gestoppt",
		textOvCardPaused:        "Pausiert",
		textOvCardFindings:      "Befunde",
		textOvCardUpdates:       "Updates",
		textOvCardUnhealthy:     "Nicht gesund",
		textOvCardProposals:     "Vorschläge",
		textOvTitleServices:     "Dienste",
		textOvTitleAttention:    "Hinweise",
		textOvTitleRuns:         "Letzte Läufe",
		textOvNoAttention:       "Nichts braucht Aufmerksamkeit.",
		textOvNoRuns:            "Noch keine Läufe. Ein Commit oder Deploy startet einen.",
		textOvServiceHost:       "Host-Dienst",
		textOvServiceDeploy:     "Deploy-Dienst",
		textOvStateReachable:    "erreichbar",
		textOvStateUnreachable:  "unerreichbar",
		textOvStateMissing:      "fehlt",
		textOvReasonFailed:      "fehlgeschlagen",
		textOvReasonRollback:    "Rollback",
		textOvReasonData:        "Datenordner",
		textOvReasonUnreadable:  "unlesbar",
		textOvReasonContainer:   "Container",
		textOvReasonHalted:      "angehalten",
		textOvReasonFindings:    "Befunde",
		textOvReasonWarnings:    "Warnungen",
		textOvReasonLimitNear:   "nahe am Limit, siehe Stack",
		textOvReasonUncommitted: "nicht committet",
		textOvReasonNotReady:    "nicht bereit",
		textOvBreakIn:           "Einbruchsverdacht",
		textOvBreakInWho:        "%s von %s",
		textOvBreakInMore:       "%d weitere",
		textOvFindings:          "Offene Funde",
	}
}
