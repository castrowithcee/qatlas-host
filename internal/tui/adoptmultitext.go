package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of taking over several foreign projects at once. Paths, names and the reasons the command gives come in as
// arguments and are escaped where they are drawn.
const (
	textKeyMultiOpen     kittui.TextID = "key.multi.open"
	textKeyMultiAll      kittui.TextID = "key.multi.all"
	textKeyMultiRun      kittui.TextID = "key.multi.run"
	textKeyMultiPreview  kittui.TextID = "key.multi.preview"
	textTitleMulti       kittui.TextID = "multi.title"
	textFieldMultiTarget kittui.TextID = "multi.field"
	textHintMultiTarget  kittui.TextID = "multi.hint"
	textMultiNone        kittui.TextID = "multi.none"
	textMultiNoTarget    kittui.TextID = "multi.notarget"
	textMultiNoneTicked  kittui.TextID = "multi.noneticked"
	textMultiLocked      kittui.TextID = "multi.locked"
	textMultiEmpty       kittui.TextID = "multi.empty"
	textMultiInto        kittui.TextID = "multi.into"
	textColMultiFolder   kittui.TextID = "multi.col.folder"
	textColMultiEngine   kittui.TextID = "multi.col.engine"
	textColMultiRunning  kittui.TextID = "multi.col.running"
	textMultiMovable     kittui.TextID = "multi.movable"
	textMultiDowntime    kittui.TextID = "multi.downtime"
	textMultiBlocked     kittui.TextID = "multi.blocked"
	textMultiNo          kittui.TextID = "multi.no"
	textMultiOtherEngine kittui.TextID = "multi.otherengine"
	textMultiReadOnly    kittui.TextID = "multi.readonly"
	textMultiSameName    kittui.TextID = "multi.samename"
	textMultiNotChecked  kittui.TextID = "multi.notchecked"
	textAskMulti         kittui.TextID = "multi.ask"
	textWhatMulti        kittui.TextID = "multi.what"
	textMultiLine        kittui.TextID = "multi.line"
	textMultiDown        kittui.TextID = "multi.down"
	textMultiNoDown      kittui.TextID = "multi.nodown"
	textMultiLeftOut     kittui.TextID = "multi.leftout"
	textMultiDone        kittui.TextID = "multi.done"
	textMultiHalted      kittui.TextID = "multi.halted"
	textMultiNotAll      kittui.TextID = "multi.notall"
	textMultiMoved       kittui.TextID = "multi.moved"
	textMultiRolledBack  kittui.TextID = "multi.rolledback"
	textMultiSkipped     kittui.TextID = "multi.skipped"
	textMultiNotTried    kittui.TextID = "multi.nottried"
	textMultiIncomplete  kittui.TextID = "multi.incomplete"
)

var multiTexts = map[kittui.TextID][2]string{
	textKeyMultiOpen:     {"adopt several", "mehrere übernehmen"},
	textKeyMultiAll:      {"tick movable", "bewegliche markieren"},
	textKeyMultiRun:      {"move ticked", "markierte verschieben"},
	textKeyMultiPreview:  {"preview", "Vorschau"},
	textTitleMulti:       {"Move projects into a source", "Projekte in eine Quelle verschieben"},
	textFieldMultiTarget: {"Move into", "Verschieben nach"},
	textHintMultiTarget:  {"the source that takes every ticked project; the table then shows which projects can go there", "die Quelle, die jedes markierte Projekt aufnimmt; die Tabelle zeigt dann, welche Projekte dorthin können"},
	textMultiNone:        {"No foreign project was found.", "Es wurde kein fremdes Projekt gefunden."},
	textMultiNoTarget:    {"No stack folder can take a project: add an empty one under Stacks > Add a stack folder.", "Kein Stack-Ordner kann ein Projekt aufnehmen: lege unter Stacks > Stack-Ordner hinzufügen einen leeren an."},
	textMultiNoneTicked:  {"Tick at least one project that can move.", "Markiere mindestens ein Projekt, das verschoben werden kann."},
	textMultiLocked:      {"A project that cannot move into this source cannot be ticked.", "Ein Projekt, das nicht in diese Quelle kann, lässt sich nicht markieren."},
	textMultiEmpty:       {"No foreign project is left.", "Es ist kein fremdes Projekt mehr übrig."},
	textMultiInto:        {"Target source: %s", "Zielquelle: %s"},
	textColMultiFolder:   {"folder", "Ordner"},
	textColMultiEngine:   {"engine", "Engine"},
	textColMultiRunning:  {"running", "laufend"},
	textMultiMovable:     {"movable", "beweglich"},
	textMultiDowntime:    {"movable, downtime", "beweglich, Ausfallzeit"},
	textMultiBlocked:     {"%s: %s Fix: %s", "%s: %s Zu ändern: %s"},
	textMultiNo:          {"not possible: %s", "nicht möglich: %s"},
	textMultiOtherEngine: {"it runs in the engine %s, the source is in %s: choose a source of that engine", "es läuft in der Engine %s, die Quelle liegt in %s: wähle eine Quelle dieser Engine"},
	textMultiReadOnly:    {"its engine has no deploy service, so nothing can take it over", "seine Engine hat keinen Deploy-Dienst, darum kann es nichts übernehmen"},
	textMultiSameName:    {"the folder %s has the same name, and both would end in the same target folder: move one of them on its own", "der Ordner %s hat denselben Namen, beide kämen in denselben Zielordner: verschiebe einen für sich"},
	textMultiNotChecked:  {"the preview did not cover it: reopen the view", "die Vorschau umfasste es nicht: öffne die Ansicht neu"},
	textAskMulti:         {"Move %d projects into the source %s, one after the other?", "%d Projekte nacheinander in die Quelle %s verschieben?"},
	textWhatMulti: {
		"Each project goes down, its folder is renamed into the source on the same file system, committed (and pushed when the source has a remote) and deployed there. The preview is taken again before each project, and a project that is blocked by then is skipped. A project that fails is taken back, and the next one follows; a way back that does not finish stops the rest. Data is never copied or deleted.",
		"Jedes Projekt wird heruntergefahren, sein Ordner im selben Dateisystem in die Quelle umbenannt, committet (und gepusht, wenn die Quelle ein Remote hat) und dort deployt. Vor jedem Projekt wird die Vorschau neu genommen, ein dann gesperrtes Projekt wird übersprungen. Ein gescheitertes Projekt wird zurückgenommen, das nächste folgt; ein Rückweg, der nicht fertig wird, hält den Rest an. Daten werden nie kopiert oder gelöscht.",
	},
	textMultiLine:       {"%s -> %s (%s)", "%s -> %s (%s)"},
	textMultiDown:       {"down while it moves", "während des Umzugs aus"},
	textMultiNoDown:     {"no container is running", "kein Container läuft"},
	textMultiLeftOut:    {"left out: %s", "ausgelassen: %s"},
	textMultiDone:       {"%d of %d projects are moved and deployed.", "%d von %d Projekten sind verschoben und deployt."},
	textMultiNotAll:     {"%d of %d projects are moved; see what happened to each.", "%d von %d Projekten sind verschoben; was mit jedem geschah, steht unten."},
	textMultiHalted:     {"The way back of %s did not finish, so the rest was not attempted. Finish it by hand as listed, then move the remaining projects again.", "Der Rückweg von %s wurde nicht fertig, darum wurde der Rest nicht versucht. Schließe ihn von Hand ab, wie aufgelistet, und verschiebe die übrigen Projekte dann erneut."},
	textMultiMoved:      {"moved: %s -> %s", "verschoben: %s -> %s"},
	textMultiRolledBack: {"taken back: %s (%s)", "zurückgenommen: %s (%s)"},
	textMultiSkipped:    {"skipped: %s (%s)", "übersprungen: %s (%s)"},
	textMultiNotTried:   {"not attempted: %s", "nicht versucht: %s"},
	textMultiIncomplete: {"way back not finished: %s (%s)", "Rückweg nicht fertig: %s (%s)"},
}

func multiEnglish() map[kittui.TextID]string { return pickTexts(multiTexts, 0) }
func multiGerman() map[kittui.TextID]string  { return pickTexts(multiTexts, 1) }
