package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of the move check of the stack detail. The service names blocks, warnings and unchecked parts by code
// and words them in English only, so the codes have a text of their own in both languages; a code this version
// does not know shows the words of the service.
const (
	textKeyMoveCheck      kittui.TextID = "key.movecheck"
	textTitleMoveCheck    kittui.TextID = "title.movecheck"
	textAskMoveCheck      kittui.TextID = "movecheck.ask"
	textWhatMoveCheck     kittui.TextID = "movecheck.what"
	textHeadMoveVerdict   kittui.TextID = "movecheck.head.verdict"
	textHeadMoveBlocks    kittui.TextID = "movecheck.head.blocks"
	textHeadMoveWarnings  kittui.TextID = "movecheck.head.warnings"
	textMcBlocksNote      kittui.TextID = "movecheck.blocks.note"
	textMcWarningsNote    kittui.TextID = "movecheck.warnings.note"
	textHeadMoveRoutes    kittui.TextID = "movecheck.head.routes"
	textHeadMovePorts     kittui.TextID = "movecheck.head.ports"
	textHeadMoveImages    kittui.TextID = "movecheck.head.images"
	textHeadMoveUnchecked kittui.TextID = "movecheck.head.unchecked"
	textMcExport          kittui.TextID = "movecheck.export"
	textMcImport          kittui.TextID = "movecheck.import"
	textMcExportOK        kittui.TextID = "movecheck.export.ok"
	textMcImportOK        kittui.TextID = "movecheck.import.ok"
	textMcImportOwn       kittui.TextID = "movecheck.import.own"
	textMcBlocked         kittui.TextID = "movecheck.blocked"
	textMcUnclear         kittui.TextID = "movecheck.unclear"
	textMcUnclearNote     kittui.TextID = "movecheck.unclear.note"
	textMcFix             kittui.TextID = "movecheck.fix"
	textMcItems           kittui.TextID = "movecheck.items"
	textMcOnlyExisting    kittui.TextID = "movecheck.onlyexisting"
	textMcRoute           kittui.TextID = "movecheck.route"
	textMcPortClosed      kittui.TextID = "movecheck.port.closed"
	textMcPortUnknown     kittui.TextID = "movecheck.port.unknown"
	textMcPortOpen        kittui.TextID = "movecheck.port.open"
	textMcPortReason      kittui.TextID = "movecheck.port.reason"
	textMcImage           kittui.TextID = "movecheck.image"
	textMcArchUnknown     kittui.TextID = "movecheck.arch.unknown"
	textMcUncheckedBlock  kittui.TextID = "movecheck.unchecked.block"
	textMcUnknown         kittui.TextID = "movecheck.unknown"
)

// moveIssueTexts are the words of each code of StackMoveIssue: the reason and the fix, English then German.
var moveIssueTexts = map[string][4]string{
	control.StackMoveRootStack: {
		"The stack is the whole folder of its source, so it does not fit into a source that already exists on the other host. It can still be imported as a source of its own.",
		"Import it on the other host as a new source.",
		"Der Stack ist der ganze Ordner seiner Quelle und passt deshalb nicht in eine Quelle, die auf dem anderen Host schon besteht. Als eigene Quelle lässt er sich trotzdem importieren.",
		"Importiere ihn auf dem anderen Host als neue Quelle."},
	control.StackMoveRecipe: {
		"The stack belongs to a recipe of qhost, which sets it up on every host by itself.",
		"Install the recipe on the other host instead of moving the stack.",
		"Der Stack gehört zu einem Rezept von qhost, das ihn auf jedem Host selbst einrichtet.",
		"Installiere das Rezept auf dem anderen Host, statt den Stack zu verschieben."},
	control.StackMoveNotSystem: {
		"The stack runs in a rootless engine, and only stacks of the system engine can move.",
		"Move only stacks of the system engine.",
		"Der Stack läuft in einer Rootless-Engine, und nur Stacks der System-Engine lassen sich verschieben.",
		"Verschiebe nur Stacks der System-Engine."},
	control.StackMoveUncommitted: {
		"The stack folder has changes that are not committed, and the move takes only the committed state.",
		"Commit the changes or discard them.",
		"Der Stack-Ordner hat Änderungen, die nicht committet sind, und der Umzug nimmt nur den committeten Stand mit.",
		"Committe die Änderungen oder verwirf sie."},
	control.StackMoveRunActive: {
		"A run of the stack is going on.",
		"Wait until the run has ended, or cancel it.",
		"Ein Lauf des Stacks ist gerade im Gang.",
		"Warte, bis der Lauf zu Ende ist, oder brich ihn ab."},
	control.StackMoveOutsideBind: {
		"A folder or a volume keeps its data outside the stack folder, and what lies there does not move with the stack.",
		"Move the data into the stack folder and mount it in the compose file with a relative path such as ./data.",
		"Ein Ordner oder ein Volume hält seine Daten außerhalb des Stack-Ordners, und was dort liegt, zieht nicht mit um.",
		"Lege die Daten in den Stack-Ordner und binde sie in der Compose-Datei mit einem relativen Pfad wie ./data ein."},
	control.StackMoveOutsideFile: {
		"The compose files need files outside the stack folder, and without them the stack does not start on the other host.",
		"Put the files into the stack folder and name them in the compose file with a relative path.",
		"Die Compose-Dateien brauchen Dateien außerhalb des Stack-Ordners, und ohne sie startet der Stack auf dem anderen Host nicht.",
		"Lege die Dateien in den Stack-Ordner und nenne sie in der Compose-Datei mit einem relativen Pfad."},
	control.StackMoveAbsoluteBind: {
		"A folder inside the stack folder is mounted with an absolute path. That is right on the other host only if the stack folder has the same path there.",
		"Use a relative path such as ./data in the compose file.",
		"Ein Ordner im Stack-Ordner wird mit einem absoluten Pfad eingebunden. Das stimmt auf dem anderen Host nur, wenn der Stack-Ordner dort denselben Pfad hat.",
		"Nimm in der Compose-Datei einen relativen Pfad wie ./data."},
	control.StackMoveSystemPath: {
		"A service mounts a system path of the host, such as the Docker socket or the time zone. The path does not move with the stack, and the other host must have it.",
		"Check that the other host has the path.",
		"Ein Dienst bindet einen Systempfad des Hosts ein, etwa den Docker-Socket oder die Zeitzone. Der Pfad zieht nicht mit um, und der andere Host muss ihn haben.",
		"Prüfe, dass der andere Host den Pfad hat."},
	control.StackMoveUnreadable: {
		"The stack cannot be read, so nothing of it can be checked.",
		"Repair the stack first. The check of the stack names the problem.",
		"Der Stack lässt sich nicht lesen, daher kann nichts an ihm geprüft werden.",
		"Repariere zuerst den Stack. Die Prüfung des Stacks nennt das Problem."},
	control.StackMoveExternalNetwork: {
		"The stack joins networks that are declared external. They are not part of the stack and are not created on the other host.",
		"Create the networks on the other host before the stack starts.",
		"Der Stack tritt Netzen bei, die als extern angelegt sind. Sie gehören nicht zum Stack und werden auf dem anderen Host nicht erstellt.",
		"Lege die Netze auf dem anderen Host an, bevor der Stack startet."},
	control.StackMoveExternalVolume: {
		"The stack uses volumes that are declared external. They are not part of the stack and are not created on the other host.",
		"Create the volumes on the other host, or bring their data yourself.",
		"Der Stack nutzt Volumes, die als extern angelegt sind. Sie gehören nicht zum Stack und werden auf dem anderen Host nicht erstellt.",
		"Lege die Volumes auf dem anderen Host an oder bring ihre Daten selbst mit."},
	control.StackMoveAnonymousVolume: {
		"A service has a volume without a name. It is not saved with the stack folder and is not found again after the move.",
		"Give the volume a name or mount a folder of the stack.",
		"Ein Dienst hat ein Volume ohne Namen. Es wird nicht mit dem Stack-Ordner gesichert und ist nach dem Umzug nicht wiederzufinden.",
		"Gib dem Volume einen Namen oder binde einen Ordner des Stacks ein."},
	control.StackMoveDumpWay: {
		"The database of the stack is saved by a setting of the stack (a command or stopping the container). The setting moves with the stack, and a command then runs on the other host too.",
		"Make sure the command works on the other host.",
		"Die Datenbank des Stacks wird durch eine Einstellung des Stacks gesichert (ein Befehl oder das Anhalten des Containers). Die Einstellung zieht mit um, und ein Befehl läuft dann auch auf dem anderen Host.",
		"Stelle sicher, dass der Befehl auf dem anderen Host funktioniert."},
	control.StackMoveWebhook: {
		"A webhook calls this stack. Its secret address belongs to this host, and the other host needs a new one.",
		"Add a webhook for the stack on the other host and enter its address where the old one was called.",
		"Ein Webhook ruft diesen Stack auf. Seine geheime Adresse gehört zu diesem Host, der andere Host braucht eine neue.",
		"Lege auf dem anderen Host einen Webhook für den Stack an und trage seine Adresse dort ein, wo der alte aufgerufen wurde."},
	control.StackMoveGrants: {
		"Grants name this stack. They belong to this host and do not move.",
		"Add the grants again on the other host.",
		"Freigaben nennen diesen Stack. Sie gehören zu diesem Host und ziehen nicht um.",
		"Lege die Freigaben auf dem anderen Host neu an."},
	control.StackMovePromoteSource: {
		"Other stacks name this stack as the source of a promotion. They cannot take versions over from it once it is gone.",
		"Change the source in the settings of these stacks.",
		"Andere Stacks nennen diesen Stack als Quelle für die Übernahme von Versionen. Sie können nichts mehr von ihm übernehmen, sobald er weg ist.",
		"Ändere die Quelle in den Einstellungen dieser Stacks."},
	control.StackMoveRegistryLogin: {
		"The stack pulls images from registries this host has a login for. Logins belong to the host and do not move.",
		"Store the logins again on the other host.",
		"Der Stack lädt Images von Registries, für die dieser Host eine Anmeldung hat. Anmeldungen gehören zum Host und ziehen nicht um.",
		"Hinterlege die Anmeldungen auf dem anderen Host neu."},
}

// moveUncheckedTexts are the words of each part of StackMoveUnchecked, English then German. The parts in
// moveUncheckedItems end in what stopped them, which the service names after a colon.
var moveUncheckedTexts = map[string][2]string{
	control.StackMoveUncommitted: {"Uncommitted changes: the working copy could not be read.", "Nicht committete Änderungen: Der Arbeitsstand ließ sich nicht lesen."},
	control.StackMoveRunActive:   {"Running work: the state of the runs could not be read.", "Laufende Arbeit: Der Stand der Läufe ließ sich nicht lesen."},
	"unresolved-paths":           {"Paths that depend on a variable without a value, so they are not checked: %s", "Pfade, die von einer Variable ohne Wert abhängen, daher sind sie nicht geprüft: %s"},
	"included-files": {"Files that the compose files include or extend are not followed, so what they bring in is not checked: %s",
		"Dateien, die die Compose-Dateien einbinden oder erweitern, werden nicht verfolgt, daher ist nicht geprüft, was sie mitbringen: %s"},
	"compose-files":           {"Compose files that could not be read: %s", "Compose-Dateien, die sich nicht lesen ließen: %s"},
	"networks":                {"Networks: the compose files could not be read for networks.", "Netze: Die Compose-Dateien ließen sich nicht auf Netze lesen."},
	"grants":                  {"Grants: the grants could not be read.", "Freigaben: Die Freigaben ließen sich nicht lesen."},
	"images":                  {"Images: they could not be read, so their architecture is unknown.", "Images: Sie ließen sich nicht lesen, daher ist ihre Architektur unbekannt."},
	"registry-logins":         {"Registry logins: the stored credentials could not be read.", "Registry-Anmeldungen: Die gespeicherten Zugangsdaten ließen sich nicht lesen."},
	"routes":                  {"Routes: the list of routes could not be read.", "Routen: Die Liste der Routen ließ sich nicht lesen."},
	control.StackMoveFirewall: {"Firewall ports: the list could not be read, or the host has none.", "Firewall-Ports: Die Liste ließ sich nicht lesen, oder der Host hat keine."},
	"webhook":                 {"Webhooks: they could not be read.", "Webhooks: Sie ließen sich nicht lesen."},
}

var moveUncheckedItems = map[string]bool{"unresolved-paths": true, "included-files": true, "compose-files": true}

func moveIssueID(code, part string) kittui.TextID {
	return kittui.TextID("movecheck.issue." + code + "." + part)
}
func moveUncheckedID(what string) kittui.TextID { return kittui.TextID("movecheck.unchecked." + what) }

func moveCheckEnglish() map[kittui.TextID]string {
	t := map[kittui.TextID]string{
		textKeyMoveCheck:      "move check",
		textTitleMoveCheck:    "Move check",
		textAskMoveCheck:      "What does moving the stack %s to another host take along, and what stops it?",
		textWhatMoveCheck:     "This only reads: nothing is changed, copied or started.",
		textHeadMoveVerdict:   "Verdict",
		textHeadMoveBlocks:    "Blocks (%d)",
		textHeadMoveWarnings:  "Warnings (%d)",
		textHeadMoveRoutes:    "Routes that go along (%d)",
		textHeadMovePorts:     "Ports the stack publishes (%d)",
		textHeadMoveImages:    "Images (%d)",
		textHeadMoveUnchecked: "Could not be checked (%d)",
		textMcExport:          "Export to another host",
		textMcImport:          "Import into a source that exists",
		textMcExportOK:        "possible",
		textMcImportOK:        "possible",
		textMcImportOwn:       "only as a source of its own",
		textMcBlocked:         "blocked",
		textMcUnclear:         "not clear yet",
		textMcUnclearNote:     "Something that can block the move could not be checked. Clear the parts under Could not be checked first.",
		textMcBlocksNote:      "The move does not work as long as they stand.",
		textMcWarningsNote:    "The move works, but this stays behind or needs your attention.",
		textMcFix:             "To do: %s",
		textMcItems:           "Concerns: %s",
		textMcOnlyExisting:    "This stops only the import into a source that exists.",
		textMcRoute:           "%s leads to the service %s",
		textMcPortClosed:      "Port %s of the service %s: not open in the firewall",
		textMcPortUnknown:     "Port %s of the service %s: whether the firewall opens it is unknown",
		textMcPortOpen:        "Port %s of the service %s: open in the firewall",
		textMcPortReason:      "Port %s of the service %s: open in the firewall, reason: %s",
		textMcImage:           "%s, architecture: %s",
		textMcArchUnknown:     "unknown",
		textMcUncheckedBlock:  "A block may hide here, so the move is not clear until this is checked.",
		textMcUnknown:         "%s: %s",
	}
	for code, w := range moveIssueTexts {
		t[moveIssueID(code, "reason")], t[moveIssueID(code, "fix")] = w[0], w[1]
	}
	for what, w := range moveUncheckedTexts {
		t[moveUncheckedID(what)] = w[0]
	}
	return t
}

func moveCheckGerman() map[kittui.TextID]string {
	t := map[kittui.TextID]string{
		textKeyMoveCheck:      "Umzugsprüfung",
		textTitleMoveCheck:    "Umzugsprüfung",
		textAskMoveCheck:      "Was nimmt der Umzug des Stacks %s auf einen anderen Host mit, und was hält ihn auf?",
		textWhatMoveCheck:     "Das liest nur: Nichts wird geändert, kopiert oder gestartet.",
		textHeadMoveVerdict:   "Urteil",
		textHeadMoveBlocks:    "Sperren (%d)",
		textHeadMoveWarnings:  "Warnungen (%d)",
		textHeadMoveRoutes:    "Routen, die mitgehen (%d)",
		textHeadMovePorts:     "Ports, die der Stack veröffentlicht (%d)",
		textHeadMoveImages:    "Images (%d)",
		textHeadMoveUnchecked: "Konnte nicht geprüft werden (%d)",
		textMcExport:          "Export auf einen anderen Host",
		textMcImport:          "Import in eine bestehende Quelle",
		textMcExportOK:        "möglich",
		textMcImportOK:        "möglich",
		textMcImportOwn:       "nur als eigene Quelle",
		textMcBlocked:         "gesperrt",
		textMcUnclear:         "noch unklar",
		textMcUnclearNote:     "Etwas, das den Umzug sperren kann, ließ sich nicht prüfen. Kläre zuerst die Teile unter Konnte nicht geprüft werden.",
		textMcBlocksNote:      "Der Umzug geht nicht, solange sie bestehen.",
		textMcWarningsNote:    "Der Umzug geht, aber das bleibt zurück oder braucht deine Aufmerksamkeit.",
		textMcFix:             "Zu tun: %s",
		textMcItems:           "Betrifft: %s",
		textMcOnlyExisting:    "Das sperrt nur den Import in eine bestehende Quelle.",
		textMcRoute:           "%s führt zum Dienst %s",
		textMcPortClosed:      "Port %s des Dienstes %s: in der Firewall nicht offen",
		textMcPortUnknown:     "Port %s des Dienstes %s: ob die Firewall ihn öffnet, ist unbekannt",
		textMcPortOpen:        "Port %s des Dienstes %s: in der Firewall offen",
		textMcPortReason:      "Port %s des Dienstes %s: in der Firewall offen, Grund: %s",
		textMcImage:           "%s, Architektur: %s",
		textMcArchUnknown:     "unbekannt",
		textMcUncheckedBlock:  "Hier kann sich eine Sperre verbergen, der Umzug ist daher erst nach der Prüfung klar.",
		textMcUnknown:         "%s: %s",
	}
	for code, w := range moveIssueTexts {
		t[moveIssueID(code, "reason")], t[moveIssueID(code, "fix")] = w[2], w[3]
	}
	for what, w := range moveUncheckedTexts {
		t[moveUncheckedID(what)] = w[1]
	}
	return t
}
