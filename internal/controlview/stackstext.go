package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the stacks of a coupled host in Control and of the proposals for them.
const (
	textColCtlFailing     kittui.TextID = "control.col.failing"
	textCtlPanelStacks    kittui.TextID = "control.panel.stacks"
	textCtlStFailing      kittui.TextID = "control.st.failing"
	textCtlStBlocked      kittui.TextID = "control.st.blocked"
	textCtlStBusy         kittui.TextID = "control.st.busy"
	textCtlStUpdateTo     kittui.TextID = "control.st.updateto"
	textCtlStLast         kittui.TextID = "control.st.last"
	textCtlStNoAnswer     kittui.TextID = "control.st.noanswer"
	textCtlStOld          kittui.TextID = "control.st.old"
	textCtlStNone         kittui.TextID = "control.st.none"
	textCtlStUnanswered   kittui.TextID = "control.st.unanswered"
	textCtlStMore         kittui.TextID = "control.st.more"
	textCtlStReadRole     kittui.TextID = "control.st.readrole"
	textKeyCtlStRestart   kittui.TextID = "key.ctlstrestart"
	textKeyCtlStUpdate    kittui.TextID = "key.ctlstupdate"
	textKeyCtlStDeploy    kittui.TextID = "key.ctlstdeploy"
	textTitleCtlStRestart kittui.TextID = "title.ctlstrestart"
	textTitleCtlStUpdate  kittui.TextID = "title.ctlstupdate"
	textTitleCtlStDeploy  kittui.TextID = "title.ctlstdeploy"
	textLeadCtlStRestart  kittui.TextID = "lead.ctlstrestart"
	textLeadCtlStUpdate   kittui.TextID = "lead.ctlstupdate"
	textLeadCtlStDeploy   kittui.TextID = "lead.ctlstdeploy"
	textAskCtlStRestart   kittui.TextID = "ask.ctlstrestart"
	textAskCtlStUpdate    kittui.TextID = "ask.ctlstupdate"
	textAskCtlStDeploy    kittui.TextID = "ask.ctlstdeploy"
	textFieldCtlStack     kittui.TextID = "field.ctlstack"
	textHintCtlStack      kittui.TextID = "hint.ctlstack"
	textCtlNoStack        kittui.TextID = "ctlp.nostack"
	textCtlNoStackUpdate  kittui.TextID = "ctlp.nostackupdate"
	textCtlKindRestart    kittui.TextID = "ctlp.kind.strestart"
	textCtlKindUpdate     kittui.TextID = "ctlp.kind.stupdate"
	textCtlKindDeploy     kittui.TextID = "ctlp.kind.stdeploy"
	textCtlPropNoStacks   kittui.TextID = "ctlp.nostacks"
	textCtlPropStacksMore kittui.TextID = "ctlp.stacksmore"
	textCtlPropStacksPart kittui.TextID = "ctlp.stackspart"
)

func ctlStacksEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColCtlFailing: "Failing", textCtlPanelStacks: "Stacks",
		textCtlStFailing: "failing", textCtlStBlocked: "blocked", textCtlStBusy: "busy",
		textCtlStUpdateTo: "update to %s", textCtlStLast: "last run: %s",
		textCtlStNoAnswer:   "The host did not answer, so its stacks are not known.",
		textCtlStOld:        "This host does not report its stacks. Update Qatlas Host there to see them.",
		textCtlStNone:       "The host reports no stacks.",
		textCtlStUnanswered: "The list is incomplete: a deploy service of the host did not answer or could not be read completely.",
		textCtlStMore:       "The list is cut: the host has more stacks than it reports.",
		textCtlStReadRole:   "This station has the role read and only sees the stacks. Proposing a change needs the role propose, see Proposals below.",

		textKeyCtlStRestart: "restart stack", textKeyCtlStUpdate: "update stack", textKeyCtlStDeploy: "deploy stack",
		textTitleCtlStRestart: "Propose to restart a stack", textTitleCtlStUpdate: "Propose to update a stack", textTitleCtlStDeploy: "Propose to deploy a stack",
		textLeadCtlStRestart: "Proposes to restart all containers of a stack. Nothing happens on the host until an administrator there approves the proposal.",
		textLeadCtlStUpdate: "Proposes to update a stack to the versions its update rule allows. Only stacks with an update are offered. " +
			"Nothing happens on the host until an administrator there approves the proposal.",
		textLeadCtlStDeploy: "Proposes to roll out a stack from its repository. Nothing happens on the host until an administrator there approves the proposal.",
		textAskCtlStRestart: "Propose to %s to restart the stack %s?",
		textAskCtlStUpdate:  "Propose to %s to update the stack %s?",
		textAskCtlStDeploy:  "Propose to %s to deploy the stack %s?",
		textFieldCtlStack:   "Stack", textHintCtlStack: "Stacks the host reported, with their engine when it is not the system one.",
		textCtlNoStack:       "The host reports no stack this can be proposed for.",
		textCtlNoStackUpdate: "The host reports no stack with an update.",
		textCtlKindRestart:   "Restart the stack %s", textCtlKindUpdate: "Update the stack %s", textCtlKindDeploy: "Deploy the stack %s",
		textCtlPropNoStacks:   "This host does not list proposals for stacks. Update Qatlas Host there to see them.",
		textCtlPropStacksMore: "Older proposals for stacks are left out.",
		textCtlPropStacksPart: "The list of proposals for stacks is incomplete: a deploy service of the host did not answer.",
	}
}

func ctlStacksGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColCtlFailing: "Gestört", textCtlPanelStacks: "Stacks",
		textCtlStFailing: "gestört", textCtlStBlocked: "gesperrt", textCtlStBusy: "beschäftigt",
		textCtlStUpdateTo: "Update auf %s", textCtlStLast: "letzter Lauf: %s",
		textCtlStNoAnswer:   "Der Host hat nicht geantwortet, seine Stacks sind daher nicht bekannt.",
		textCtlStOld:        "Dieser Host meldet seine Stacks nicht. Aktualisiere Qatlas Host dort, um sie zu sehen.",
		textCtlStNone:       "Der Host meldet keine Stacks.",
		textCtlStUnanswered: "Die Liste ist unvollständig: Ein Deploy-Dienst des Hosts hat nicht geantwortet oder ließ sich nicht vollständig lesen.",
		textCtlStMore:       "Die Liste ist gekürzt: Der Host hat mehr Stacks, als er meldet.",
		textCtlStReadRole:   "Diese Leitstelle hat die Rolle lesen und sieht die Stacks nur. Für Vorschläge braucht sie die Rolle anfragen, siehe Vorschläge unten.",

		textKeyCtlStRestart: "Stack neu starten", textKeyCtlStUpdate: "Stack aktualisieren", textKeyCtlStDeploy: "Stack ausrollen",
		textTitleCtlStRestart: "Vorschlag: Stack neu starten", textTitleCtlStUpdate: "Vorschlag: Stack aktualisieren", textTitleCtlStDeploy: "Vorschlag: Stack ausrollen",
		textLeadCtlStRestart: "Schlägt vor, alle Container eines Stacks neu zu starten. Auf dem Host geschieht nichts, bis dort ein Admin den Vorschlag freigibt.",
		textLeadCtlStUpdate: "Schlägt vor, einen Stack auf die Versionen zu setzen, die seine Update-Regel erlaubt. Angeboten werden nur Stacks mit einem Update. " +
			"Auf dem Host geschieht nichts, bis dort ein Admin den Vorschlag freigibt.",
		textLeadCtlStDeploy: "Schlägt vor, einen Stack aus seinem Repository auszurollen. Auf dem Host geschieht nichts, bis dort ein Admin den Vorschlag freigibt.",
		textAskCtlStRestart: "Dem Host %s vorschlagen, den Stack %s neu zu starten?",
		textAskCtlStUpdate:  "Dem Host %s vorschlagen, den Stack %s zu aktualisieren?",
		textAskCtlStDeploy:  "Dem Host %s vorschlagen, den Stack %s auszurollen?",
		textFieldCtlStack:   "Stack", textHintCtlStack: "Stacks, die der Host gemeldet hat, mit ihrer Engine, wenn sie nicht system ist.",
		textCtlNoStack:       "Der Host meldet keinen Stack, für den sich das vorschlagen lässt.",
		textCtlNoStackUpdate: "Der Host meldet keinen Stack mit einem Update.",
		textCtlKindRestart:   "Den Stack %s neu starten", textCtlKindUpdate: "Den Stack %s aktualisieren", textCtlKindDeploy: "Den Stack %s ausrollen",
		textCtlPropNoStacks:   "Dieser Host listet keine Vorschläge zu Stacks. Aktualisiere Qatlas Host dort, um sie zu sehen.",
		textCtlPropStacksMore: "Ältere Vorschläge zu Stacks sind weggelassen.",
		textCtlPropStacksPart: "Die Liste der Vorschläge zu Stacks ist unvollständig: Ein Deploy-Dienst des Hosts hat nicht geantwortet.",
	}
}
