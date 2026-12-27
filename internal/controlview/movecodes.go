package controlview

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The words of each code a move answers with, English then German.

// moveStepTexts are the steps; %[1]s is the source, %[2]s the target.
var moveStepTexts = map[string]tuiparts.Pair{
	control.MoveStepWaiting:        {"waits for its turn", "wartet, bis er an der Reihe ist"},
	control.MoveStepCheck:          {"%[1]s checks whether it can move", "%[1]s prüft, ob er umziehen kann"},
	control.MoveStepStart:          {"the handover begins", "die Übergabe beginnt"},
	control.MoveStepApproveExport:  {"waits for the approval of the export on %[1]s", "wartet auf die Freigabe des Exports auf %[1]s"},
	control.MoveStepExport:         {"%[1]s exports it", "%[1]s exportiert ihn"},
	control.MoveStepTransfer:       {"the archive goes to %[2]s", "das Archiv geht nach %[2]s"},
	control.MoveStepApproveImport:  {"waits for the approval of the import on %[2]s", "wartet auf die Freigabe des Imports auf %[2]s"},
	control.MoveStepImport:         {"%[2]s imports it", "%[2]s importiert ihn"},
	control.MoveStepApproveRemoval: {"runs on %[2]s, waits for the approval of its removal on %[1]s", "läuft auf %[2]s, wartet auf die Freigabe zum Entfernen auf %[1]s"},
	control.MoveStepRemoval:        {"runs on %[2]s, %[1]s removes it", "läuft auf %[2]s, %[1]s entfernt ihn"},
	control.MoveStepBack:           {"goes back to %[1]s", "geht zurück auf %[1]s"},
	control.MoveStepOver:           {"over", "vorbei"},
}

var moveResultTexts = map[string]tuiparts.Pair{
	control.MoveResultMoved:    {"moved, runs on %[2]s", "umgezogen, läuft auf %[2]s"},
	control.MoveResultStays:    {"stays on %[1]s", "bleibt auf %[1]s"},
	control.MoveResultDecide:   {"needs an administrator to look where it runs", "ein Admin muss nachsehen, wo er läuft"},
	control.MoveResultNotBegun: {"stays on %[1]s, its turn did not come", "bleibt auf %[1]s, er kam nicht mehr an die Reihe"},
}

// moveReasonTexts are the reasons; %s is the host they are about.
var moveReasonTexts = map[string]tuiparts.Pair{
	control.MoveReasonBlocked:       {"The move check of %s blocks it.", "Die Umzugsprüfung von %s sperrt ihn."},
	control.MoveReasonRefused:       {"%s refused a step.", "%s hat einen Schritt abgelehnt."},
	control.MoveReasonRejected:      {"An administrator of %s rejected the proposal.", "Ein Admin von %s hat den Vorschlag abgelehnt."},
	control.MoveReasonFailed:        {"The work on %s failed. The handovers there say why.", "Die Arbeit auf %s ist gescheitert. Die Übergaben dort sagen warum."},
	control.MoveReasonExpired:       {"The handover expired on %s.", "Die Übergabe ist auf %s abgelaufen."},
	control.MoveReasonEnded:         {"The handover was ended on %s.", "Die Übergabe wurde auf %s beendet."},
	control.MoveReasonCancelled:     {"The move was cancelled.", "Der Umzug wurde abgebrochen."},
	control.MoveReasonNoAnswer:      {"%s gave no valid answer for too long.", "%s hat zu lange nicht gültig geantwortet."},
	control.MoveReasonMismatch:      {"The hosts name different keys or archives.", "Die Hosts nennen verschiedene Schlüssel oder Archive."},
	control.MoveReasonImportBroke:   {"The import broke off on %s.", "Der Import auf %s ist abgebrochen."},
	control.MoveReasonForgotten:     {"%s does not know the handover any more.", "%s kennt die Übergabe nicht mehr."},
	control.MoveReasonBoth:          {"It may run on both hosts.", "Er läuft vielleicht auf beiden Hosts."},
	control.MoveReasonNotStarted:    {"%s could not start it again.", "%s konnte ihn nicht wieder starten."},
	control.MoveReasonHeldBack:      {"%s keeps it stopped, because the other host could have it.", "%s hält ihn angehalten, weil ihn der andere Host haben könnte."},
	control.MoveReasonOtherHandover: {"Another handover of it is open on %s.", "Auf %s ist eine andere Übergabe davon offen."},
	control.MoveReasonNotCoupled:    {"This control station is not coupled to both hosts any more.", "Diese Leitstelle ist nicht mehr mit beiden Hosts gekoppelt."},
}

var moveStateTexts = map[string]tuiparts.Pair{
	control.MoveRunning:    {"running", "läuft"},
	control.MoveCancelling: {"being cancelled", "wird abgebrochen"},
	control.MoveOver:       {"over", "beendet"},
}

// moveTodoTexts: dns has the domains, ports source, target and ports, old-copy the engine and the source.
var moveTodoTexts = map[string]tuiparts.Pair{
	control.MoveTodoDNS:     {"Point the DNS records that lead to it at the new host: %s", "Stelle die DNS-Einträge, die zu ihm führen, auf den neuen Host um: %s"},
	control.MoveTodoPorts:   {"Whoever reaches it by an address of %s now uses %s. A firewall in front of it has to let these ports through: %s", "Wer ihn über eine Adresse von %s erreicht, nutzt jetzt %s. Eine Firewall davor muss diese Ports durchlassen: %s"},
	control.MoveTodoOldCopy: {"Remove the old copy in the engine %s on %s by hand.", "Entferne die alte Kopie in der Engine %s auf %s von Hand."},
}

var moveProblemTexts = map[string]tuiparts.Pair{
	control.MoveStackUnknown:  {"the source has no such stack", "die Quelle hat keinen solchen Stack"},
	control.MoveStackNoEngine: {"the source has no such engine for this station", "die Quelle hat keine solche Engine für diese Leitstelle"},
	control.MoveStackFailed:   {"unknown, the source did not answer", "unbekannt, die Quelle hat nicht geantwortet"},
}

// moveIssueWords are the blocks and warnings of a move check, short.
var moveIssueWords = map[string]tuiparts.Pair{
	control.StackMoveRootStack:       {"the stack is the whole folder of its source", "der Stack ist der ganze Ordner seiner Quelle"},
	control.StackMoveRecipe:          {"belongs to a recipe of Qatlas Host", "gehört zu einem Rezept von Qatlas Host"},
	control.StackMoveUncommitted:     {"uncommitted changes in the stack folder", "nicht committete Änderungen im Stack-Ordner"},
	control.StackMoveRunActive:       {"a run is going on", "ein Lauf ist im Gang"},
	control.StackMoveOutsideBind:     {"data lies outside the stack folder", "Daten liegen außerhalb des Stack-Ordners"},
	control.StackMoveOutsideFile:     {"a needed file lies outside the stack folder", "eine nötige Datei liegt außerhalb des Stack-Ordners"},
	control.StackMoveAbsoluteBind:    {"a folder is mounted with an absolute path", "ein Ordner ist mit absolutem Pfad eingebunden"},
	control.StackMoveSystemPath:      {"mounts a system path of the host", "bindet einen Systempfad des Hosts ein"},
	control.StackMoveUnreadable:      {"the stack cannot be read", "der Stack lässt sich nicht lesen"},
	control.StackMoveExternalNetwork: {"external networks", "externe Netze"},
	control.StackMoveExternalVolume:  {"external volumes", "externe Volumes"},
	control.StackMoveAnonymousVolume: {"a volume without a name", "ein Volume ohne Namen"},
	control.StackMoveDumpWay:         {"the database is saved by a setting of the stack", "die Datenbank sichert eine Einstellung des Stacks"},
	control.StackMoveWebhook:         {"a webhook calls it", "ein Webhook ruft ihn auf"},
	control.StackMoveGrants:          {"grants name it", "Freigaben nennen ihn"},
	control.StackMovePromoteSource:   {"other stacks take versions from it", "andere Stacks übernehmen Versionen von ihm"},
	control.StackMoveRegistryLogin:   {"needs a registry login", "braucht eine Registry-Anmeldung"},
}

// moveUncheckedWords are the parts a move check can leave unchecked.
var moveUncheckedWords = map[string]tuiparts.Pair{
	control.StackMoveUncommitted: {"uncommitted changes", "nicht committete Änderungen"},
	control.StackMoveRunActive:   {"running work", "laufende Arbeit"},
	"unresolved-paths":           {"paths that depend on an empty variable", "Pfade, die von einer leeren Variable abhängen"},
	"included-files":             {"included compose files", "eingebundene Compose-Dateien"},
	"compose-files":              {"compose files", "Compose-Dateien"},
	"networks":                   {"networks", "Netze"},
	"grants":                     {"grants", "Freigaben"},
	"images":                     {"images", "Images"},
	"registry-logins":            {"registry logins", "Registry-Anmeldungen"},
	"routes":                     {"routes", "Routen"},
	control.StackMoveFirewall:    {"firewall ports", "Firewall-Ports"},
	"webhook":                    {"webhooks", "Webhooks"},
}

// ruleText is the text of a rule of the comparison with the number of values it takes. place is one more than the
// index of the value that names a MovePlace, engine the index of the engine it then names.
type ruleText struct {
	values, place, engine int
	text                  tuiparts.Pair
}

func rule(values int, en, de string) ruleText {
	return ruleText{values: values, text: tuiparts.Pair{en, de}}
}

// placeRule has a MovePlace at the value place (from one) and the engine at the value engine (from zero).
func placeRule(values, place, engine int, en, de string) ruleText {
	return ruleText{values: values, place: place, engine: engine, text: tuiparts.Pair{en, de}}
}

var movePlaceTexts = map[string]tuiparts.Pair{
	control.MovePlaceFolders: {"the stack folders", "die Stack-Ordner"},
	control.MovePlaceData:    {"the data of the engine %s", "die Daten der Engine %s"},
	control.MovePlaceAll:     {"the stacks of the engine %s", "die Stacks der Engine %s"},
}

var moveFindingTexts = map[string]ruleText{
	"engine-unknown": rule(1, "Whether the target can take stacks into the engine %s is unknown.", "Ob das Ziel Stacks in die Engine %s aufnehmen kann, ist unbekannt."),
	"engine-missing": rule(1, "The target has no engine %s that answers this station.", "Das Ziel hat keine Engine %s, die dieser Leitstelle antwortet."),
	"name-taken":     rule(2, "The target has a stack %s in the engine %s already.", "Das Ziel hat schon einen Stack %s in der Engine %s."),
	"name-unknown":   rule(1, "Whether the target has a stack of the same name already is unknown for %s.", "Ob das Ziel schon einen Stack gleichen Namens hat, ist für %s unbekannt."),
	"load-unknown":   rule(1, "The need for memory and CPU is unknown for %s.", "Der Bedarf an Arbeitsspeicher und CPU ist für %s unbekannt."),
	"memory-unknown": rule(0, "Whether the memory of the target is enough is unknown.", "Ob der Arbeitsspeicher des Ziels reicht, ist unbekannt."),
	"memory": rule(3, "The selection peaked at %s of memory, the target has %s with %s in use now: it may not be enough.",
		"Die Auswahl brauchte in der Spitze %s Arbeitsspeicher, das Ziel hat %s, davon %s belegt: Das reicht vielleicht nicht."),
	"memory-tight": rule(3, "The selection peaked at %s of memory, the target has %s with %s in use now: it fits with little room.",
		"Die Auswahl brauchte in der Spitze %s Arbeitsspeicher, das Ziel hat %s, davon %s belegt: Es passt knapp."),
	"cpu-unknown":       rule(0, "Whether the CPU of the target is enough is unknown.", "Ob die CPU des Ziels reicht, ist unbekannt."),
	"cpu":               rule(2, "The selection peaked at %s cores, the target has %s: it may be too slow at peak.", "Die Auswahl brauchte in der Spitze %s Kerne, das Ziel hat %s: In der Spitze ist es vielleicht zu langsam."),
	"cpu-tight":         rule(2, "The selection peaked at %s cores, the target has %s: it fits with little room.", "Die Auswahl brauchte in der Spitze %s Kerne, das Ziel hat %s: Es passt knapp."),
	"disk-unknown":      rule(1, "The space needed is unknown for %s.", "Der benötigte Platz ist für %s unbekannt."),
	"disk-partial":      rule(1, "%s may need more space than measured.", "%s braucht vielleicht mehr Platz als gemessen."),
	"disk-free-unknown": placeRule(2, 1, 1, "The free space for %s on the target is unknown (engine %s).", "Der freie Platz für %s auf dem Ziel ist unbekannt (Engine %s)."),
	"disk": placeRule(4, 2, 2, "The selection uses %[1]s for %[2]s, the target has %[4]s free there: it may not fit.",
		"Die Auswahl belegt %[1]s für %[2]s, das Ziel hat dort %[4]s frei: Das passt vielleicht nicht."),
	"disk-tight": placeRule(4, 2, 2, "The selection uses %[1]s for %[2]s, the target has %[4]s free there: it nearly fills it.",
		"Die Auswahl belegt %[1]s für %[2]s, das Ziel hat dort %[4]s frei: Das füllt es fast."),
	"ports":                rule(2, "The stack %s publishes %s, which something on the target already uses.", "Der Stack %s veröffentlicht %s, was auf dem Ziel schon belegt ist."),
	"ports-selection":      rule(3, "The stacks %s and %s both publish %s.", "Die Stacks %s und %s veröffentlichen beide %s."),
	"ports-unknown":        rule(1, "The published ports are not all known for %s.", "Die veröffentlichten Ports sind für %s nicht alle bekannt."),
	"ports-target-unknown": rule(1, "The ports in use on the target are not all known for the engine %s.", "Die belegten Ports des Ziels sind für die Engine %s nicht alle bekannt."),
}

var moveFitTexts = map[string]ruleText{
	"engine": rule(1, "Engine %s: the target has it.", "Engine %s: Das Ziel hat sie."),
	"names":  rule(0, "Names: the target has no stack of the same name.", "Namen: Das Ziel hat keinen Stack gleichen Namens."),
	"memory": rule(3, "Memory: the selection peaked at %s, the target has %s with %s in use.", "Arbeitsspeicher: Spitze der Auswahl %s, das Ziel hat %s, davon %s belegt."),
	"cpu":    rule(2, "CPU: the selection peaked at %s cores, the target has %s.", "CPU: Spitze der Auswahl %s Kerne, das Ziel hat %s."),
	"disk":   placeRule(4, 2, 2, "Disk: %[1]s for %[2]s, %[4]s free.", "Platte: %[1]s für %[2]s, %[4]s frei."),
	"ports":  rule(0, "Ports: no published port is in use on the target or twice in the selection.", "Ports: Kein veröffentlichter Port ist auf dem Ziel belegt oder doppelt in der Auswahl."),
}

var moveBasisTexts = map[string]ruleText{
	"engine-silent":  rule(0, "no answer of the target for the engine", "keine Antwort des Ziels für die Engine"),
	"engines":        rule(0, "the engines that answer this station on the target", "die Engines des Ziels, die dieser Leitstelle antworten"),
	"stacks":         rule(0, "the stacks the target lists", "die Stacks, die das Ziel auflistet"),
	"stacks-partly":  rule(0, "an incomplete list of stacks of the target", "eine unvollständige Stack-Liste des Ziels"),
	"no-history":     rule(0, "no load history of these stacks on the source", "keine Lastwerte dieser Stacks auf der Quelle"),
	"no-memory":      rule(0, "no memory reading of the target", "keine Angabe zum Arbeitsspeicher des Ziels"),
	"no-cores":       rule(0, "no core count of the target", "keine Angabe zu den Kernen des Ziels"),
	"no-sizes":       rule(0, "no measurement of these stacks on the source", "keine Messung dieser Stacks auf der Quelle"),
	"sizes-partly":   rule(0, "an incomplete measurement on the source", "eine unvollständige Messung auf der Quelle"),
	"sizes":          rule(0, "data folders, volumes and images as last measured, shared image layers counted twice", "Datenordner, Volumes und Images laut letzter Messung, gemeinsame Image-Schichten doppelt gezählt"),
	"no-file-system": rule(0, "no reading of the file system on the target", "keine Angabe zum Dateisystem des Ziels"),
	"ports":          rule(0, "published ports of the compose files and listening sockets of the target", "veröffentlichte Ports der Compose-Dateien und offene Sockets des Ziels"),
	"ports-declared": rule(0, "published ports of the compose files", "veröffentlichte Ports der Compose-Dateien"),
	"ports-partly":   rule(0, "a compose file that could not be read in full or a silent source", "eine nicht voll lesbare Compose-Datei oder eine stumme Quelle"),
	"no-ports":       rule(0, "no complete port list of the target", "keine vollständige Portliste des Ziels"),
	"peaks":          rule(1, "the peaks of the stacks over up to %s days added up, so the sum is high", "die Spitzen der Stacks aus bis zu %s Tagen, addiert, die Summe liegt daher hoch"),
}
