package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of removing a stack for good.
const (
	textKeyStackRemove       kittui.TextID = "key.stackremove"
	textTitleStackRemove     kittui.TextID = "title.stackremove"
	textAskStackRemovePlan   kittui.TextID = "ask.stackremoveplan"
	textWhatStackRemovePlan  kittui.TextID = "what.stackremoveplan"
	textAskStackRemoveBlock  kittui.TextID = "ask.stackremoveblock"
	textAskStackRemoveSheet  kittui.TextID = "ask.stackremovesheet"
	textWhatStackRemoveSheet kittui.TextID = "what.stackremovesheet"
	textLeadStackRemove      kittui.TextID = "lead.stackremove"
	textFieldStackRemove     kittui.TextID = "field.stackremove"
	textHintStackRemove      kittui.TextID = "hint.stackremove"
	textHintStackRemovePort  kittui.TextID = "hint.stackremoveport"
	textProblemStackRemove   kittui.TextID = "problem.stackremove"
	textAskStackRemove       kittui.TextID = "ask.stackremove"
	textWhatStackRemove      kittui.TextID = "what.stackremove"
	textDetailRmClose        kittui.TextID = "detail.rmclose"
	textDoneStackRemove      kittui.TextID = "done.stackremove"
	textAskStackRemoveOpen   kittui.TextID = "ask.stackremoveopen"
	textWhatStackRemoveOpen  kittui.TextID = "what.stackremoveopen"
	textStackRemoveRootless  kittui.TextID = "stackremove.rootless"
	textStackRemoveNothing   kittui.TextID = "stackremove.nothing"
	textRmGoes               kittui.TextID = "rm.goes"
	textRmLost               kittui.TextID = "rm.lost"
	textRmMore               kittui.TextID = "rm.more"
	textRmStays              kittui.TextID = "rm.stays"
	textRmPorts              kittui.TextID = "rm.ports"
	textRmPortAsk            kittui.TextID = "rm.portask"
	textRmPortStays          kittui.TextID = "rm.portstays"
	textRmWarnings           kittui.TextID = "rm.warnings"
	textRmContainers         kittui.TextID = "rm.containers"
	textRmVolumes            kittui.TextID = "rm.volumes"
	textRmAnonymous          kittui.TextID = "rm.anonymous"
	textRmNetworks           kittui.TextID = "rm.networks"
	textRmProxy              kittui.TextID = "rm.proxy"
	textRmFolder             kittui.TextID = "rm.folder"
	textRmFolderRoot         kittui.TextID = "rm.folderroot"
	textRmSettings           kittui.TextID = "rm.settings"
	textRmCommit             kittui.TextID = "rm.commit"
	textRmRoutes             kittui.TextID = "rm.routes"
	textRmWebhooks           kittui.TextID = "rm.webhooks"
	textRmGrants             kittui.TextID = "rm.grants"
	textRmPromote            kittui.TextID = "rm.promote"
	textRmBackups            kittui.TextID = "rm.backups"
	textRmDumps              kittui.TextID = "rm.dumps"
	textRmKept               kittui.TextID = "rm.kept"
	textRmPart               kittui.TextID = "rm.part"
)

// stackKeptTexts name the kinds of what stays, as the plan of the command names them.
var stackKeptTexts = map[string]kittui.TextID{
	control.StackKeptVolume: "rm.keptvolume", control.StackKeptNetwork: "rm.keptnetwork",
	control.StackKeptBind: "rm.keptbind", control.StackKeptFile: "rm.keptfile",
}

// stackKeptAlways tell what stays of every stack; the plan names no object for them.
var stackKeptAlways = map[string]kittui.TextID{
	control.StackKeptRuns: "rm.keepsruns", control.StackKeptGitHistory: "rm.keepsgit", control.StackKeptTargets: "rm.keepstargets",
	control.StackKeptImages: "rm.keepsimages",
}

var stackRemoveTexts = map[kittui.TextID][2]string{
	textKeyStackRemove:   {"remove stack", "Stack entfernen"},
	textTitleStackRemove: {"Remove a stack", "Einen Stack entfernen"},
	textAskStackRemovePlan: {"Read what removing the stack %s would delete?",
		"Lesen, was das Entfernen des Stacks %s löschen würde?"},
	textWhatStackRemovePlan: {"This only reads the plan and changes nothing.", "Das liest nur den Plan und ändert nichts."},
	textAskStackRemoveBlock: {"The stack %s cannot be removed now.", "Der Stack %s lässt sich jetzt nicht entfernen."},
	textAskStackRemoveSheet: {"Remove the stack %s for good?", "Den Stack %s endgültig entfernen?"},
	textWhatStackRemoveSheet: {
		"This cannot be undone: the data, the volumes and the backups before updates of the stack are deleted. Its runs and the Git history stay.",
		"Das lässt sich nicht rückgängig machen: Die Daten, die Volumes und die Backups vor Updates des Stacks werden gelöscht. Seine Läufe und die Git-Historie bleiben."},
	textLeadStackRemove: {
		"Remove the stack %s. Type its name to confirm. Choose below which of its open ports the firewall closes. Each is closed only when you choose it.",
		"Den Stack %s entfernen. Tippe zur Bestätigung seinen Namen. Wähle unten, welche seiner offenen Ports die Firewall schließt. Jeder wird nur geschlossen, wenn du ihn wählst."},
	textFieldStackRemove:    {"Name of the stack", "Name des Stacks"},
	textHintStackRemove:     {"type the name in full", "den Namen vollständig tippen"},
	textHintStackRemovePort: {"close this port in the firewall", "diesen Port in der Firewall schließen"},
	textProblemStackRemove:  {"This is not the name of the stack.", "Das ist nicht der Name des Stacks."},
	textAskStackRemove:      {"Remove the stack %s for good, with its data?", "Den Stack %s endgültig mit seinen Daten entfernen?"},
	textWhatStackRemove: {
		"This cannot be undone. The plan you read is carried out. If something of the stack changed since, it is refused and nothing is removed.",
		"Das lässt sich nicht rückgängig machen. Der gelesene Plan wird ausgeführt. Hat sich seither etwas am Stack geändert, wird er abgelehnt und nichts entfernt."},
	textDetailRmClose:   {"Closes port %s in the firewall", "Schließt Port %s in der Firewall"},
	textDoneStackRemove: {"The stack %s is removed.", "Der Stack %s ist entfernt."},
	textAskStackRemoveOpen: {"The stack %s is not completely removed. Not done: %s. Run the removal again?",
		"Der Stack %s ist nicht vollständig entfernt. Offen: %s. Das Entfernen noch einmal ausführen?"},
	textWhatStackRemoveOpen: {"It plans what is left and does only that.", "Es plant, was noch übrig ist, und tut nur das."},
	textStackRemoveRootless: {"The stack %s belongs to the engine %s. Only stacks of the system engine can be removed.",
		"Der Stack %s gehört zur Engine %s. Nur Stacks der System-Engine lassen sich entfernen."},
	textStackRemoveNothing: {"Nothing is left of the stack %s.", "Vom Stack %s ist nichts mehr übrig."},
	textRmGoes:             {"Goes:", "Wird entfernt:"},
	textRmLost:             {"Uncommitted changes that are lost:", "Nicht committete Änderungen, die verloren gehen:"},
	textRmMore:             {"and %d more", "und %d weitere"},
	textRmStays:            {"Stays:", "Bleibt:"},
	textRmPorts:            {"Open ports:", "Offene Ports:"},
	textRmPortAsk:          {"%s: stays open unless you choose to close it", "%s: bleibt offen, wenn du ihn nicht zum Schließen wählst"},
	textRmPortStays:        {"%s: stays open, %s", "%s: bleibt offen, %s"},
	textRmWarnings:         {"Warnings:", "Hinweise:"},
	textRmContainers:       {"containers: %s", "Container: %s"},
	textRmVolumes:          {"volumes: %s", "Volumes: %s"},
	textRmAnonymous:        {"%d anonymous volumes with their containers", "%d anonyme Volumes mit ihren Containern"},
	textRmNetworks:         {"networks: %s", "Netzwerke: %s"},
	textRmProxy:            {"network with the reverse proxy: %s", "Netzwerk mit dem Reverse-Proxy: %s"},
	textRmFolder:           {"folder with its data and secrets.env: %s (%d entries)", "Ordner mit Daten und secrets.env: %s (%d Einträge)"},
	textRmFolderRoot:       {"the content of the folder %s. But .git, .qatlas and the binding of the source stay", "der Inhalt des Ordners %s. .git, .qatlas und die Bindung der Quelle bleiben"},
	textRmSettings:         {"settings file: %s", "Einstellungsdatei: %s"},
	textRmCommit:           {"one commit deletes %s and is pushed to %s", "ein Commit löscht %s und wird nach %s gepusht"},
	textRmRoutes:           {"routes: %s", "Routen: %s"},
	textRmWebhooks:         {"webhooks: %s", "Webhooks: %s"},
	textRmGrants:           {"grants: %s", "Freigaben: %s"},
	textRmPromote:          {"update.promote_source of the stacks: %s", "update.promote_source der Stacks: %s"},
	textRmBackups:          {"%d backups before updates", "%d Backups vor Updates"},
	textRmDumps:            {"the dumps of its databases", "die Dumps seiner Datenbanken"},
	textRmKept:             {"%s %s: %s", "%s %s: %s"},
	textRmPart:             {"%s (%s)", "%s (%s)"},
	"rm.keepsruns":         {"the runs with their logs, the action log and the entry of the stack as removed", "die Läufe mit ihren Logs, das Protokoll und der Eintrag des Stacks als entfernt"},
	"rm.keepsgit":          {"every commit and tag, so the files of the stack and any secret ever committed stay in the Git history", "jeder Commit und Tag: Die Dateien des Stacks und jedes je committete Secret bleiben in der Git-Historie"},
	"rm.keepstargets":      {"the states on the backup targets, until their own retention removes them", "die Stände auf den Backup-Zielen, bis deren eigene Aufbewahrung sie entfernt"},
	"rm.keepsimages":       {"the images on the engine", "die Images in der Engine"},
	"rm.keptvolume":        {"volume", "Volume"},
	"rm.keptnetwork":       {"network", "Netzwerk"},
	"rm.keptbind":          {"host path", "Hostpfad"},
	"rm.keptfile":          {"file", "Datei"},
}

func stackRemoveEnglish() map[kittui.TextID]string { return pickTexts(stackRemoveTexts, 0) }
func stackRemoveGerman() map[kittui.TextID]string  { return pickTexts(stackRemoveTexts, 1) }
