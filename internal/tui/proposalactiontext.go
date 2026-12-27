package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the proposal kind stack-action. The question, the consequence and the labels of the content are
// those of stack-hold.
const (
	textPropKindAction     kittui.TextID = "prop.kind.action"
	textPropActionStart    kittui.TextID = "prop.action.start"
	textPropActionStop     kittui.TextID = "prop.action.stop"
	textPropActionRestart  kittui.TextID = "prop.action.restart"
	textPropActionDeploy   kittui.TextID = "prop.action.deploy"
	textPropActionCancel   kittui.TextID = "prop.action.cancel"
	textPropActionUpdate   kittui.TextID = "prop.action.update"
	textPropActionNoUpdate kittui.TextID = "prop.action.noupdate"
	textDonePropAction     kittui.TextID = "done.propaction"
)

func proposalActionEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindAction: "stack action",
		textPropActionStart: "Stack %s: its stopped containers are started, the stopped mark is cleared and the check of the stack runs. " +
			"Missing containers are created from the last rollout. If a network of the stopped stack is gone, network and containers are created anew, and volumes and data stay. A stack that was never deployed fails.",
		textPropActionStop: "Stack %s: its containers are stopped but not removed, and it is marked stopped. " +
			"It is offline until someone starts it, and new commits, the maintenance window and updates leave it stopped.",
		textPropActionRestart: "Stack %s: its containers are restarted, so it is briefly unavailable, and the check of the stack runs. " +
			"A stack stopped through Qatlas Host is refused. It needs a start.",
		textPropActionDeploy: "Stack %s: a run starts at the commit of the working copy. The images are pulled while the stack keeps running. " +
			"A deployed stack with backup rules is then stopped and its data backed up, which takes it offline for that time. " +
			"The new version is started and checked. If a step fails, the run is rolled back and the data restored from the backup of the run.",
		textPropActionCancel: "Warning, stack %s: the run in progress ends. A run still waiting or pulling images ends failed and the stack runs unchanged. " +
			"A run that already stopped the stack or went further is ROLLED BACK: its data is restored from the backup of the run, " +
			"and a commit that puts the stack folder back is pushed to the branch. That commit counts as failed, " +
			"so no automatic run starts for it until someone deploys. Without a run in progress the command is refused.",
		textPropActionUpdate: "Stack %s: updated within its update rule, one step per version. Each step pulls the new version, stops the stack and backs it up if it has backup rules, " +
			"commits and pushes the change of the .env file, then starts and checks the stack. A failed step is rolled back. Versions now offered by the stored check:",
		textPropActionNoUpdate: "The stored update check offers no update within the rule of the stack any more. The proposal cannot be approved. Reject it.",
		textDonePropAction:     "Ran %s on the stack %s.",
	}
}

func proposalActionGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPropKindAction: "Stack-Aktion",
		textPropActionStart: "Stack %s: Seine gestoppten Container werden gestartet, die Stopp-Markierung wird gelöscht und die Prüfung des Stacks läuft. " +
			"Fehlende Container werden aus dem letzten Rollout angelegt. Fehlt ein Netzwerk des gestoppten Stacks, werden Netzwerk und Container neu erzeugt, Volumes und Daten bleiben. Ein Stack, der nie ausgerollt wurde, schlägt fehl.",
		textPropActionStop: "Stack %s: Seine Container werden gestoppt, aber nicht entfernt, und er wird als gestoppt markiert. " +
			"Er ist offline, bis jemand ihn startet, und neue Commits, das Wartungsfenster und Updates lassen ihn gestoppt.",
		textPropActionRestart: "Stack %s: Seine Container werden neu gestartet, er ist also kurz nicht erreichbar, und die Prüfung des Stacks läuft. " +
			"Ein über Qatlas Host gestoppter Stack wird abgelehnt. Er braucht einen Start.",
		textPropActionDeploy: "Stack %s: Ein Lauf startet beim Commit der Arbeitskopie. Die Images werden geladen, während der Stack weiterläuft. " +
			"Ein ausgerollter Stack mit Backup-Regeln wird danach gestoppt und seine Daten werden gesichert, dadurch ist er in dieser Zeit offline. " +
			"Die neue Version wird gestartet und geprüft. Scheitert ein Schritt, wird der Lauf zurückgerollt und die Daten aus dem Backup des Laufs wiederhergestellt.",
		textPropActionCancel: "Achtung, Stack %s: Der laufende Lauf wird beendet. Ein Lauf, der noch wartet oder Images lädt, endet als gescheitert und der Stack läuft unverändert weiter. " +
			"Ein Lauf, der den Stack schon gestoppt hat oder weiter ist, wird ZURÜCKGEROLLT: Seine Daten werden aus dem Backup des Laufs wiederhergestellt, " +
			"und ein Commit, der den Stack-Ordner zurücksetzt, wird in den Branch gepusht. Dieser Commit gilt als gescheitert, " +
			"darum startet dafür kein automatischer Lauf, bis jemand ausrollt. Ohne laufenden Lauf wird der Befehl abgelehnt.",
		textPropActionUpdate: "Stack %s: Update innerhalb seiner Update-Regel, ein Schritt je Version. Jeder Schritt holt die neue Version, stoppt den Stack und sichert ihn, wenn er Backup-Regeln hat, " +
			"committet und pusht die Änderung der .env-Datei, startet und prüft dann den Stack. Ein gescheiterter Schritt wird zurückgerollt. Versionen, die die gespeicherte Prüfung jetzt anbietet:",
		textPropActionNoUpdate: "Die gespeicherte Update-Prüfung bietet innerhalb der Regel des Stacks kein Update mehr an. Der Vorschlag kann nicht freigegeben werden, lehne ihn ab.",
		textDonePropAction:     "%s auf dem Stack %s ausgeführt.",
	}
}
