package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Containers area and of the container section of the stack detail. Docker names are never
// part of a catalog text; they come in as arguments and are escaped where they are drawn.
const (
	textAreaContainers kittui.TextID = "area.containers"

	textColImage         kittui.TextID = "col.image"
	textColUptime        kittui.TextID = "col.uptime"
	textColRestarts      kittui.TextID = "col.restarts"
	textColQhostRestarts kittui.TextID = "col.qhostrestarts"

	textCtOK         kittui.TextID = "ct.state.ok"
	textCtUnhealthy  kittui.TextID = "ct.state.unhealthy"
	textCtRestarting kittui.TextID = "ct.state.restarting"
	textCtStopped    kittui.TextID = "ct.state.stopped"
	textCtStarting   kittui.TextID = "ct.state.starting"
	textCtRunning    kittui.TextID = "ct.state.running"
	textCtFinished   kittui.TextID = "ct.state.finished"

	textCtGroupOwn      kittui.TextID = "ct.group.own"
	textCtGroupForeign  kittui.TextID = "ct.group.foreign"
	textCtGroupConflict kittui.TextID = "ct.group.conflict"
	textCtGroupSingle   kittui.TextID = "ct.group.single"
	textCtKindSingle    kittui.TextID = "ct.kind.single"

	textCtLoading        kittui.TextID = "ct.loading"
	textCtEmpty          kittui.TextID = "ct.empty"
	textCtNoneOfStack    kittui.TextID = "ct.noneofstack"
	textCtNone           kittui.TextID = "ct.none"
	textCtReadOnly       kittui.TextID = "ct.readonly"
	textCtEngineReadOnly kittui.TextID = "ct.engine.readonly"
	textCtReadOnlyNote   kittui.TextID = "ct.engine.readonlynote"
	textCtEngineEmpty    kittui.TextID = "ct.engine.empty"
	textCtNoSudo         kittui.TextID = "ct.nosudo"

	textCtFieldGroup         kittui.TextID = "ct.field.group"
	textCtFieldState         kittui.TextID = "ct.field.state"
	textCtFieldImage         kittui.TextID = "ct.field.image"
	textCtFieldUptime        kittui.TextID = "ct.field.uptime"
	textCtFieldRestarts      kittui.TextID = "ct.field.restarts"
	textCtFieldQhostRestarts kittui.TextID = "ct.field.qhostrestarts"
	textCtFieldHealth        kittui.TextID = "ct.field.health"

	textCtPorts    kittui.TextID = "ct.ports"
	textCtMounts   kittui.TextID = "ct.mounts"
	textCtNetworks kittui.TextID = "ct.networks"
	textCtLabels   kittui.TextID = "ct.labels"
	textCtEnvNames kittui.TextID = "ct.envnames"

	textCtHealth     kittui.TextID = "ct.health"
	textCtNoHealth   kittui.TextID = "ct.health.none"
	textCtHcShell    kittui.TextID = "ct.health.shell"
	textCtHcExec     kittui.TextID = "ct.health.exec"
	textCtHcParams   kittui.TextID = "ct.health.params"
	textCtHcDefault  kittui.TextID = "ct.health.default"
	textCtHcResult   kittui.TextID = "ct.health.result"
	textCtHcNoResult kittui.TextID = "ct.health.noresult"
	textCtHcCut      kittui.TextID = "ct.health.cut"

	textDetailContainers kittui.TextID = "detail.containers"

	textCtFieldDir     kittui.TextID = "ct.field.dir"
	textCtComposeFiles kittui.TextID = "ct.composefiles"
	textCtEnvFiles     kittui.TextID = "ct.envfiles"

	textKeyAdopt          kittui.TextID = "key.adopt"
	textTitleAdopt        kittui.TextID = "title.adopt"
	textAskAdoptRejected  kittui.TextID = "ask.adoptrejected"
	textHeadForeign       kittui.TextID = "head.foreign"
	textHeadWarning       kittui.TextID = "head.warning"
	textAdoptProject      kittui.TextID = "adopt.project"
	textAdoptComposeFiles kittui.TextID = "adopt.composefiles"
	textAdoptEnvFiles     kittui.TextID = "adopt.envfiles"
	textAdoptWarnProject  kittui.TextID = "adopt.warn.project"
	textAdoptWarnCompose  kittui.TextID = "adopt.warn.compose"
	textAdoptWarnEnv      kittui.TextID = "adopt.warn.env"
	textAdoptEnvImplicit  kittui.TextID = "adopt.envimplicit"
	textAdoptWarnEffect   kittui.TextID = "adopt.warn.effect"
	textAdoptNoDir        kittui.TextID = "adopt.nodir"
	textAdoptDirRelative  kittui.TextID = "adopt.dirrelative"
	textAdoptOutside      kittui.TextID = "adopt.outside"
	textAdoptStacks       kittui.TextID = "adopt.stacks"
	textAdoptNotRoot      kittui.TextID = "adopt.notroot"

	textErrDockerUnreachable kittui.TextID = "error.dockerunreachable"
	textErrDockerPermission  kittui.TextID = "error.dockerpermission"
	textErrDockerTimeout     kittui.TextID = "error.dockertimeout"
	textErrContainersSlow    kittui.TextID = "error.containersslow"

	textCtKindOwn     kittui.TextID = "ct.kind.own"
	textCtKindForeign kittui.TextID = "ct.kind.foreign"

	textAskCtStart     kittui.TextID = "ask.ctstart"
	textAskCtStop      kittui.TextID = "ask.ctstop"
	textAskCtRestart   kittui.TextID = "ask.ctrestart"
	textWhatCtStart    kittui.TextID = "what.ctstart"
	textWhatCtStop     kittui.TextID = "what.ctstop"
	textWhatCtStopOwn  kittui.TextID = "what.ctstopown"
	textWhatCtRestart  kittui.TextID = "what.ctrestart"
	textCtStateBefore  kittui.TextID = "ct.act.statebefore"
	textCtStateAfter   kittui.TextID = "ct.act.stateafter"
	textDoneCtStart    kittui.TextID = "done.ctstart"
	textDoneCtStop     kittui.TextID = "done.ctstop"
	textDoneCtRestart  kittui.TextID = "done.ctrestart"
	textDoneCtNotReady kittui.TextID = "done.ctnotready"
	textSummaryNoteCt  kittui.TextID = "summary.notect"

	textCtNotReadyExited     kittui.TextID = "ct.notready.exited"
	textCtNotReadyRestarting kittui.TextID = "ct.notready.restarting"
	textCtNotReadyNotRunning kittui.TextID = "ct.notready.notrunning"
	textCtNotReadyUnhealthy  kittui.TextID = "ct.notready.unhealthy"
	textCtNotReadyStarting   kittui.TextID = "ct.notready.starting"

	textErrCtGone        kittui.TextID = "error.ctact.gone"
	textErrCtUnreachable kittui.TextID = "error.ctact.unreachable"
	textErrCtPermission  kittui.TextID = "error.ctact.permission"
	textErrCtEngineSlow  kittui.TextID = "error.ctact.engineslow"
	textErrCtSlow        kittui.TextID = "error.ctact.slow"

	textCtLogStack     kittui.TextID = "ct.log.stack"
	textSvcLogTitle    kittui.TextID = "svclog.title"
	textSvcLogLevelAll kittui.TextID = "svclog.level.all"
	textSvcLogLevel    kittui.TextID = "svclog.level"
	textKeySvcLog      kittui.TextID = "key.svclog"
	textKeyLogLevel    kittui.TextID = "key.loglevel"
	textKeySaveLog     kittui.TextID = "key.savelog"
	textLogSaved       kittui.TextID = "log.saved"
	textLogSaveFailed  kittui.TextID = "log.savefailed"
	textKeyDiagnose    kittui.TextID = "key.diagnose"
	textDiagBusy       kittui.TextID = "diagnose.busy"
	textDiagSaved      kittui.TextID = "diagnose.saved"
	textDiagPartial    kittui.TextID = "diagnose.partial"
	textDiagFailed     kittui.TextID = "diagnose.failed"
	textErrCtLogGone   kittui.TextID = "error.ctlog.gone"
	textErrCtLogStack  kittui.TextID = "error.ctlog.stack"
	textErrCtLogSlow   kittui.TextID = "error.ctlog.slow"
)

func containerEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaContainers: "Containers",

		textColImage:         "image",
		textColUptime:        "uptime",
		textColRestarts:      "restarts",
		textColQhostRestarts: "by Qatlas Host, 7 d",

		textCtOK:         "ok",
		textCtUnhealthy:  "unhealthy",
		textCtRestarting: "restarting",
		textCtStopped:    "stopped",
		textCtStarting:   "starting",
		textCtRunning:    "running",
		textCtFinished:   "finished",

		textCtGroupOwn:      "own stack %s",
		textCtGroupForeign:  "foreign project %s",
		textCtGroupConflict: "foreign project %s [conflict: name of a stack, other folder]",
		textCtGroupSingle:   "single containers",
		textCtKindSingle:    "single container",

		textCtLoading:        "Reading the containers…",
		textCtEmpty:          "No containers on this host. Deploying a stack creates them.",
		textCtNoneOfStack:    "No containers of this stack. Deploying it creates them.",
		textCtNone:           "none",
		textCtReadOnly:       "read-only",
		textCtEngineReadOnly: "Engine %s, read-only",
		textCtReadOnlyNote:   "This engine has no deploy service: its containers are only shown, and no key acts on them.",
		textCtEngineEmpty:    "No containers in this engine. Deploying a stack creates them.",
		textCtNoSudo:         "Engines without a deploy service are shown only with sudo.",

		textCtFieldGroup:         "group",
		textCtFieldState:         "state",
		textCtFieldImage:         "image",
		textCtFieldUptime:        "uptime",
		textCtFieldRestarts:      "restarts",
		textCtFieldQhostRestarts: "restarts by Qatlas Host (7 days)",
		textCtFieldHealth:        "health",

		textCtPorts:    "Ports",
		textCtMounts:   "Mounts",
		textCtNetworks: "Networks",
		textCtLabels:   "Labels",
		textCtEnvNames: "Environment variables (names only)",

		textCtHealth:     "Health check",
		textCtNoHealth:   "no health check",
		textCtHcShell:    "shell command: %s",
		textCtHcExec:     "command: %s",
		textCtHcParams:   "every %s, timeout %s, retries %s",
		textCtHcDefault:  "default",
		textCtHcResult:   "last result %s, exit code %d",
		textCtHcNoResult: "no result yet",
		textCtHcCut:      "[output shortened]",

		textDetailContainers: "Containers",

		textCtFieldDir:     "folder",
		textCtComposeFiles: "Compose files",
		textCtEnvFiles:     "Env files",

		textKeyAdopt:          "adopt",
		textTitleAdopt:        "Adopt a foreign project",
		textAskAdoptRejected:  "The project %s cannot be taken over.",
		textHeadForeign:       "Foreign project",
		textHeadWarning:       "Warning",
		textAdoptProject:      "project: %s",
		textAdoptComposeFiles: "compose files (labels): %s",
		textAdoptEnvFiles:     "env files (labels): %s",
		textAdoptWarnProject:  "project name: the running containers belong to %s, a deploy would use %s",
		textAdoptWarnCompose:  "compose files: the running containers use %s, a deploy would pass %s",
		textAdoptEnvImplicit:  "none. Compose reads the file .env of the folder if it exists",
		textAdoptWarnEnv:      "env files: the running containers use %s, a deploy would pass %s",
		textAdoptWarnEffect:   "The first deploy would create new containers instead of taking over the running ones.",
		textAdoptNoDir:        "the containers carry no working directory, so there is no folder to take over",
		textAdoptDirRelative:  "the working directory %s is not an absolute path",
		textAdoptOutside:      "%s lies outside the working directory %s. A stack folder holds all files of its stack",
		textAdoptStacks:       "the folder must hold exactly one stack, the inspection found %d",
		textAdoptNotRoot:      "the compose file must lie directly in the folder, not in its subfolder %s",

		textErrDockerUnreachable: "the container engine is not reachable. Start it, then press {reload}",
		textErrDockerPermission:  "the service may not use the container engine. Give its user access to the engine socket, then press {reload}",
		textErrDockerTimeout:     "the container engine did not answer in time. Check that it is healthy, then press {reload}",
		textErrContainersSlow:    "the service did not answer in time. The next refresh tries again",

		textCtKindOwn:     "own stack %s",
		textCtKindForeign: "foreign project %s",

		textAskCtStart:     "Start container %s (%s)?",
		textAskCtStop:      "Stop container %s (%s)?",
		textAskCtRestart:   "Restart container %s (%s)?",
		textWhatCtStart:    "Starts the container and waits up to a minute until it runs and, if it has a health check, is healthy. A container that already runs is left as it is.",
		textWhatCtStop:     "Signals the container to end and kills it after %d seconds. Whatever it serves is unavailable until it is started again. A container that is already stopped is left as it is.",
		textWhatCtStopOwn:  "Signals the container to end and kills it after %d seconds. Whatever it serves is unavailable until it is started again. The stack is not marked as stopped: a run of the stack (deploy, update or the maintenance window) can start the container again.",
		textWhatCtRestart:  "Stops the container as stop does, starts it again and waits up to a minute until it runs and, if it has a health check, is healthy. Whatever it serves is unavailable meanwhile.",
		textCtStateBefore:  "State: %s",
		textCtStateAfter:   "State afterwards: %s",
		textDoneCtStart:    "started",
		textDoneCtStop:     "stopped",
		textDoneCtRestart:  "restarted",
		textDoneCtNotReady: "%s, but the container is not ready: %s",
		textSummaryNoteCt:  "The result for the container.",

		textCtNotReadyExited:     "it exited",
		textCtNotReadyRestarting: "it keeps restarting",
		textCtNotReadyNotRunning: "it is not running",
		textCtNotReadyUnhealthy:  "its health check fails",
		textCtNotReadyStarting:   "its health check has not passed yet",

		textErrCtGone:        "this container no longer exists",
		textErrCtUnreachable: "the container engine is not reachable. Start it and try again",
		textErrCtPermission:  "the service may not use the container engine. Give its user access to the engine socket",
		textErrCtEngineSlow:  "the container engine did not answer in time. Check the state of the container before you try again",
		textErrCtSlow:        "the service did not answer in time. Check the state of the container before you try again",

		textCtLogStack:     "all containers",
		textSvcLogTitle:    "Service log",
		textSvcLogLevelAll: "all levels",
		textSvcLogLevel:    "level from",
		textKeySvcLog:      "service log",
		textKeyLogLevel:    "level",
		textKeySaveLog:     "save log",
		textLogSaved:       "Log saved to %s",
		textLogSaveFailed:  "The log was not saved: %s",
		textKeyDiagnose:    "diagnose",
		textDiagBusy:       "Collecting the diagnostic package is still running",
		textDiagSaved:      "Diagnostic package saved to %s. It holds the host name and paths: check it before you pass it on.",
		textDiagPartial:    "Diagnostic package saved to %s, but %d parts have a problem. Their reasons are in the package. It holds the host name and paths: check it before you pass it on.",
		textDiagFailed:     "The diagnostic package was not saved: %s",
		textErrCtLogGone:   "this container no longer exists. Press {back} to leave the log",
		textErrCtLogStack:  "this stack is not known to the service. Press {back} to leave the log",
		textErrCtLogSlow:   "the service did not answer in time. Press {reload} to try again",
	}
}

func containerGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textAreaContainers: "Container",

		textColImage:         "Image",
		textColUptime:        "Laufzeit",
		textColRestarts:      "Neustarts",
		textColQhostRestarts: "durch Qatlas Host, 7 T.",

		textCtOK:         "ok",
		textCtUnhealthy:  "ungesund",
		textCtRestarting: "Neustart",
		textCtStopped:    "gestoppt",
		textCtStarting:   "startet",
		textCtRunning:    "läuft",
		textCtFinished:   "fertig",

		textCtGroupOwn:      "eigener Stack %s",
		textCtGroupForeign:  "fremdes Projekt %s",
		textCtGroupConflict: "fremdes Projekt %s [Konflikt: Name eines Stacks, anderer Ordner]",
		textCtGroupSingle:   "einzelne Container",
		textCtKindSingle:    "einzelner Container",

		textCtLoading:        "Container werden gelesen…",
		textCtEmpty:          "Keine Container auf diesem Host. Ein Deploy eines Stacks legt sie an.",
		textCtNoneOfStack:    "Keine Container dieses Stacks. Sein Deploy legt sie an.",
		textCtNone:           "keine",
		textCtReadOnly:       "nur lesend",
		textCtEngineReadOnly: "Engine %s, nur lesen",
		textCtReadOnlyNote:   "Diese Engine hat keinen Deploy-Dienst: Ihre Container werden nur gezeigt, keine Taste wirkt auf sie.",
		textCtEngineEmpty:    "Keine Container in dieser Engine. Ein Deploy eines Stacks legt sie an.",
		textCtNoSudo:         "Engines ohne Deploy-Dienst werden nur mit sudo gezeigt.",

		textCtFieldGroup:         "Gruppe",
		textCtFieldState:         "Zustand",
		textCtFieldImage:         "Image",
		textCtFieldUptime:        "Laufzeit",
		textCtFieldRestarts:      "Neustarts",
		textCtFieldQhostRestarts: "Neustarts durch Qatlas Host (7 Tage)",
		textCtFieldHealth:        "Gesundheit",

		textCtPorts:    "Ports",
		textCtMounts:   "Mounts",
		textCtNetworks: "Netze",
		textCtLabels:   "Labels",
		textCtEnvNames: "Umgebungsvariablen (nur Namen)",

		textCtHealth:     "Healthcheck",
		textCtNoHealth:   "kein Healthcheck",
		textCtHcShell:    "Shell-Kommando: %s",
		textCtHcExec:     "Kommando: %s",
		textCtHcParams:   "alle %s, Timeout %s, Wiederholungen %s",
		textCtHcDefault:  "Standard",
		textCtHcResult:   "letztes Ergebnis %s, Exit-Code %d",
		textCtHcNoResult: "noch kein Ergebnis",
		textCtHcCut:      "[Ausgabe gekürzt]",

		textDetailContainers: "Container",

		textCtFieldDir:     "Ordner",
		textCtComposeFiles: "Compose-Dateien",
		textCtEnvFiles:     "Env-Dateien",

		textKeyAdopt:          "übernehmen",
		textTitleAdopt:        "Fremdes Projekt übernehmen",
		textAskAdoptRejected:  "Das Projekt %s kann nicht übernommen werden.",
		textHeadForeign:       "Fremdes Projekt",
		textHeadWarning:       "Warnung",
		textAdoptProject:      "Projekt: %s",
		textAdoptComposeFiles: "Compose-Dateien (Labels): %s",
		textAdoptEnvFiles:     "Env-Dateien (Labels): %s",
		textAdoptWarnProject:  "Projektname: Die laufenden Container gehören zu %s, ein Deploy nähme %s",
		textAdoptWarnCompose:  "Compose-Dateien: Die laufenden Container nutzen %s, ein Deploy übergäbe %s",
		textAdoptEnvImplicit:  "keine. Compose liest die Datei .env des Ordners, wenn sie existiert",
		textAdoptWarnEnv:      "Env-Dateien: Die laufenden Container nutzen %s, ein Deploy übergäbe %s",
		textAdoptWarnEffect:   "Der erste Deploy legte neue Container an, statt die laufenden zu übernehmen.",
		textAdoptNoDir:        "die Container tragen kein Arbeitsverzeichnis, es gibt also keinen Ordner zum Übernehmen",
		textAdoptDirRelative:  "das Arbeitsverzeichnis %s ist kein absoluter Pfad",
		textAdoptOutside:      "%s liegt außerhalb des Arbeitsverzeichnisses %s. Ein Stack-Ordner enthält alle Dateien seines Stacks",
		textAdoptStacks:       "der Ordner muss genau einen Stack enthalten, die Inspektion fand %d",
		textAdoptNotRoot:      "die Compose-Datei muss direkt im Ordner liegen, nicht im Unterordner %s",

		textErrDockerUnreachable: "die Container-Engine ist nicht erreichbar. Starte sie und drücke dann {reload}",
		textErrDockerPermission:  "der Dienst darf die Container-Engine nicht nutzen. Gib seinem Benutzer Zugriff auf den Socket der Engine und drücke dann {reload}",
		textErrDockerTimeout:     "die Container-Engine hat nicht rechtzeitig geantwortet. Prüfe ihren Zustand und drücke dann {reload}",
		textErrContainersSlow:    "der Dienst hat nicht rechtzeitig geantwortet. Die nächste Aktualisierung versucht es erneut",

		textCtKindOwn:     "eigener Stack %s",
		textCtKindForeign: "fremdes Projekt %s",

		textAskCtStart:     "Container %s (%s) starten (start)?",
		textAskCtStop:      "Container %s (%s) stoppen (stop)?",
		textAskCtRestart:   "Container %s (%s) neu starten (restart)?",
		textWhatCtStart:    "Startet den Container und wartet bis zu eine Minute, bis er läuft und, falls er einen Health-Check hat, gesund ist. Ein Container, der schon läuft, bleibt unverändert.",
		textWhatCtStop:     "Signalisiert dem Container das Ende und beendet ihn nach %d Sekunden gewaltsam. Was er bereitstellt, ist nicht erreichbar, bis er wieder gestartet wird. Ein bereits gestoppter Container bleibt unverändert.",
		textWhatCtStopOwn:  "Signalisiert dem Container das Ende und beendet ihn nach %d Sekunden gewaltsam. Was er bereitstellt, ist nicht erreichbar, bis er wieder gestartet wird. Der Stack wird nicht als gestoppt markiert: ein Lauf des Stacks (deploy, update oder das Wartungsfenster) kann den Container wieder starten.",
		textWhatCtRestart:  "Stoppt den Container wie stop, startet ihn wieder und wartet bis zu eine Minute, bis er läuft und, falls er einen Health-Check hat, gesund ist. Was er bereitstellt, ist solange nicht erreichbar.",
		textCtStateBefore:  "Zustand: %s",
		textCtStateAfter:   "Zustand danach: %s",
		textDoneCtStart:    "gestartet",
		textDoneCtStop:     "gestoppt",
		textDoneCtRestart:  "neu gestartet",
		textDoneCtNotReady: "%s, aber der Container ist nicht bereit: %s",
		textSummaryNoteCt:  "Das Ergebnis für den Container.",

		textCtNotReadyExited:     "er wurde beendet",
		textCtNotReadyRestarting: "er startet dauernd neu",
		textCtNotReadyNotRunning: "er läuft nicht",
		textCtNotReadyUnhealthy:  "sein Health-Check schlägt fehl",
		textCtNotReadyStarting:   "sein Health-Check ist noch nicht bestanden",

		textErrCtGone:        "diesen Container gibt es nicht mehr",
		textErrCtUnreachable: "die Container-Engine ist nicht erreichbar. Starte sie und versuche es erneut",
		textErrCtPermission:  "der Dienst darf die Container-Engine nicht nutzen. Gib seinem Benutzer Zugriff auf den Socket der Engine",
		textErrCtEngineSlow:  "die Container-Engine hat nicht rechtzeitig geantwortet. Prüfe den Zustand des Containers, bevor du es erneut versuchst",
		textErrCtSlow:        "der Dienst hat nicht rechtzeitig geantwortet. Prüfe den Zustand des Containers, bevor du es erneut versuchst",

		textCtLogStack:     "alle Container",
		textSvcLogTitle:    "Dienstlog",
		textSvcLogLevelAll: "alle Stufen",
		textSvcLogLevel:    "Stufe ab",
		textKeySvcLog:      "Dienstlog",
		textKeyLogLevel:    "Stufe",
		textKeySaveLog:     "Log speichern",
		textLogSaved:       "Log gespeichert unter %s",
		textLogSaveFailed:  "Das Log wurde nicht gespeichert: %s",
		textKeyDiagnose:    "Diagnose",
		textDiagBusy:       "Das Diagnosepaket wird noch gesammelt",
		textDiagSaved:      "Diagnosepaket gespeichert unter %s. Es enthält Hostnamen und Pfade: prüfe es, bevor du es weitergibst.",
		textDiagPartial:    "Diagnosepaket gespeichert unter %s, aber %d Bestandteile haben ein Problem. Die Gründe stehen im Paket. Es enthält Hostnamen und Pfade: prüfe es, bevor du es weitergibst.",
		textDiagFailed:     "Das Diagnosepaket wurde nicht gespeichert: %s",
		textErrCtLogGone:   "diesen Container gibt es nicht mehr. Verlasse das Log mit {back}",
		textErrCtLogStack:  "der Dienst kennt diesen Stack nicht. Verlasse das Log mit {back}",
		textErrCtLogSlow:   "der Dienst hat nicht rechtzeitig geantwortet. Drücke {reload}, um es erneut zu versuchen",
	}
}
