package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// The texts of the engine of a stack that is restored from a backup or imported from an archive: the choice of the
// engine, the ranges of the owners and the blocks and notes only a rootless engine has.
const (
	textFieldBkrEngine     kittui.TextID = "bkr.fieldengine"
	textHintBkrEngine      kittui.TextID = "bkr.hintengine"
	textBkrEngineAuto      kittui.TextID = "bkr.engineauto"
	textBkrEngineSeveral   kittui.TextID = "bkr.engineseveral"
	textBkrStackEngine     kittui.TextID = "bkr.stackengine"
	textFieldImportEngine  kittui.TextID = "stackimport.fieldengine"
	textHintImportEngine   kittui.TextID = "stackimport.hintengine"
	textImportEngineAuto   kittui.TextID = "stackimport.engineauto"
	textImportIntoEngine   kittui.TextID = "stackimport.intoengine"
	textImportEngine       kittui.TextID = "stackimport.engine"
	textImportOwners       kittui.TextID = "stackimport.owners"
	textImportLowPorts     kittui.TextID = "stackimport.lowports"
	textAskImportRootless  kittui.TextID = "stackimport.askrootless"
	importUncheckedLowPort               = "low-ports"
)

func init() {
	for id, p := range rootlessMoveTexts {
		backupRegularTexts[id] = p
	}
	importIssueTexts[stackimport.BlockEngine] = [4]string{
		"No engine of this host takes the archive: a stack of a rootless engine goes only into a rootless engine, one of the system engine only into the system engine, and the engine needs a deploy service.",
		"Choose the engine in the form. A rootless engine needs rootless Docker for its user and the deploy service for it: 'sudo qhost deploy-service setup --rootless <user>'.",
		"Keine Engine dieses Hosts nimmt das Archiv: Ein Stack einer rootless Engine geht nur in eine rootless Engine, einer der System-Engine nur in die System-Engine, und die Engine braucht einen Deploy-Dienst.",
		"Wähle die Engine im Formular. Eine rootless Engine braucht rootless Docker für ihren Benutzer und den Deploy-Dienst dafür: 'sudo qhost deploy-service setup --rootless <Benutzer>'.",
	}
	importIssueTexts[stackimport.BlockOwners] = [4]string{
		"Files of the archive belong to numbers that have no place in the range of the new engine, or lie outside the range of the old one.",
		"Give the user of the new engine a range as large as the old one in /etc/subuid and /etc/subgid, or give the files another owner on the old host and export the stack again.",
		"Dateien des Archivs gehören Nummern, die im Bereich der neuen Engine keinen Platz haben oder außerhalb des Bereichs der alten liegen.",
		"Gib dem Benutzer der neuen Engine einen ebenso großen Bereich wie der alten in /etc/subuid und /etc/subgid, oder gib den Dateien auf dem alten Host einen anderen Besitzer und exportiere den Stack erneut.",
	}
	importDetailCodes[stackimport.BlockEngine] = true
	importDetailCodes[stackimport.BlockOwners] = true
	importOutcomeTexts[stackimport.RouteRootless] = [4]string{
		"The stack goes into a rootless engine, which the reverse proxy reaches only through a port of the host.",
		"Add the route to the port by hand once the stack runs.",
		"Der Stack geht in eine rootless Engine, die der Reverse Proxy nur über einen Port des Hosts erreicht.",
		"Füge die Route zum Port von Hand hinzu, sobald der Stack läuft.",
	}
}

var rootlessMoveTexts = map[kittui.TextID][2]string{
	textFieldBkrEngine: {"Engine", "Engine"},
	textHintBkrEngine: {
		"Automatic takes the only engine that has a stack of that name. Choose one when several have it.",
		"Automatisch nimmt die einzige Engine, die einen Stack dieses Namens hat. Wähle eine, wenn mehrere ihn haben.",
	},
	textBkrEngineAuto: {"automatic (the engine that has the stack)", "automatisch (die Engine, die den Stack hat)"},
	textBkrEngineSeveral: {
		"Several engines have a stack %s: %s.",
		"Mehrere Engines haben einen Stack %s: %s.",
	},
	textBkrStackEngine: {
		"The stack belongs to the rootless engine %s, with the user IDs %s and the group IDs %s (inside:outside:count). Every file keeps its owner as the number it has in this range here, and the restore changes nothing outside it.",
		"Der Stack gehört zur rootless Engine %s, mit den Benutzer-IDs %s und den Gruppen-IDs %s (innen:außen:Anzahl). Jede Datei behält ihren Besitzer als die Nummer, die er in diesem Bereich hier hat, und die Wiederherstellung ändert nichts außerhalb davon.",
	},
	textFieldImportEngine: {"Engine", "Engine"},
	textHintImportEngine: {
		"Automatic follows the archive: a stack of the system engine goes into the system engine, one of a rootless engine into the only rootless engine of this host. Choose one when several fit.",
		"Automatisch folgt dem Archiv: Ein Stack der System-Engine geht in die System-Engine, ein Stack einer rootless Engine in die einzige rootless Engine dieses Hosts. Wähle eine, wenn mehrere passen.",
	},
	textImportEngineAuto: {"automatic (as the archive says)", "automatisch (wie das Archiv es sagt)"},
	textImportIntoEngine: {"%s, engine %s", "%s, Engine %s"},
	textImportEngine:     {"Engine %s", "Engine %s"},
	textImportOwners: {
		"The owners of the files move from the old range (user IDs %s, group IDs %s) to the range of this engine (user IDs %s, group IDs %s), all as inside:outside:count. ACLs move too, and nothing is set outside the new range.",
		"Die Besitzer der Dateien wechseln vom alten Bereich (Benutzer-IDs %s, Gruppen-IDs %s) in den Bereich dieser Engine (Benutzer-IDs %s, Gruppen-IDs %s), jeweils als innen:außen:Anzahl. ACLs wechseln mit, und außerhalb des neuen Bereichs wird nichts gesetzt.",
	},
	textImportLowPorts: {
		"This host lets users listen only on ports from %s on, so the rootless engine may not be able to publish: %s",
		"Dieser Host lässt Benutzer nur auf Ports ab %s lauschen, darum kann die rootless Engine womöglich nicht veröffentlichen: %s",
	},
	textAskImportRootless: {
		"The stack goes into the rootless engine %s, and the files get the owners of its range.",
		"Der Stack geht in die rootless Engine %s, und die Dateien bekommen die Besitzer ihres Bereichs.",
	},
}
