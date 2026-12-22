package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the actions on stacks a coupled host permits this station.
const (
	textKeyCtlContainer         kittui.TextID = "key.ctlcontainer"
	textKeyCtlCheck             kittui.TextID = "key.ctlcheck"
	textTitleCtlStContainer     kittui.TextID = "title.ctlstcontainer"
	textTitleCtlStCheck         kittui.TextID = "title.ctlstcheck"
	textTitleCtlStRunRestart    kittui.TextID = "title.ctlstrunrestart"
	textTitleCtlStRunUpdate     kittui.TextID = "title.ctlstrunupdate"
	textLeadCtlStContainer      kittui.TextID = "lead.ctlstcontainer"
	textLeadCtlStCheck          kittui.TextID = "lead.ctlstcheck"
	textLeadCtlStRunRestart     kittui.TextID = "lead.ctlstrunrestart"
	textLeadCtlStRunUpdate      kittui.TextID = "lead.ctlstrunupdate"
	textFieldCtlContainer       kittui.TextID = "field.ctlcontainer"
	textHintCtlStackChoice      kittui.TextID = "hint.ctlstchoice"
	textAskCtlDirectStRestart   kittui.TextID = "ask.ctlstdirectrestart"
	textAskCtlDirectStUpdate    kittui.TextID = "ask.ctlstdirectupdate"
	textAskCtlDirectStContainer kittui.TextID = "ask.ctlstdirectcontainer"
	textAskCtlDirectStCheck     kittui.TextID = "ask.ctlstdirectcheck"
	textCtlNoContainer          kittui.TextID = "ctld.st.nocontainer"
	textCtlNoCheck              kittui.TextID = "ctld.st.nocheck"
	textCtlStNotPermitted       kittui.TextID = "ctld.st.notpermitted"
	textCtlStUnread             kittui.TextID = "ctld.st.unread"
	textCtlStNothingTitle       kittui.TextID = "ctld.st.nothingtitle"
	textCtlStNothingSent        kittui.TextID = "ctld.st.nothingsent"
	textCtlStRefused            kittui.TextID = "ctld.st.refused"
	textCtlStDirect             kittui.TextID = "ctld.st.direct"
	textCtlStDirectPartly       kittui.TextID = "ctld.st.partly"
	textCtlPermStacksOnly       kittui.TextID = "ctld.stacksonly"
	textCtlStOrdersPartly       kittui.TextID = "ctld.st.orderspartly"
	textCtlStOrdersMore         kittui.TextID = "ctld.st.ordersmore"
	textCtlGrantRestart         kittui.TextID = "ctld.st.restart"
	textCtlGrantContainer       kittui.TextID = "ctld.st.container"
	textCtlGrantCheck           kittui.TextID = "ctld.st.check"
	textCtlGrantUpdate          kittui.TextID = "ctld.st.update"
	textCtlKindContainer        kittui.TextID = "ctld.kind.container"
	textCtlKindCheck            kittui.TextID = "ctld.kind.check"
)

func ctlStackDirectEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlContainer: "restart container", textKeyCtlCheck: "check for updates",
		textTitleCtlStContainer: "Restart a container", textTitleCtlStCheck: "Check a stack for updates",
		textTitleCtlStRunRestart: "Restart a stack", textTitleCtlStRunUpdate: "Update a stack",
		textLeadCtlStContainer: "Restarts one container directly, because the host permits it. There is no proposal for it.",
		textLeadCtlStCheck:     "Checks the registries for a stack again, directly, because the host permits it. There is no proposal for it.",
		textLeadCtlStRunRestart: "Restarts all containers of a stack: directly where the host permits it, else as a proposal. " +
			"The next question says which. The reason only goes with a proposal.",
		textLeadCtlStRunUpdate: "Updates a stack within its update rule: directly where the host permits it, else as a proposal. " +
			"The next question says which. The reason only goes with a proposal.",
		textFieldCtlContainer:       "Container",
		textHintCtlStackChoice:      "What the host permits this station, as it named it.",
		textAskCtlDirectStRestart:   "Restart the stack %s on %s now?",
		textAskCtlDirectStUpdate:    "Update the stack %s on %s now?",
		textAskCtlDirectStContainer: "Restart the container %s of the stack %s on %s now?",
		textAskCtlDirectStCheck:     "Check the stack %s on %s for updates now?",
		textCtlNoContainer:          "That host permits this station no restart of a container. An administrator there has to allow it first.",
		textCtlNoCheck:              "That host permits this station no update check. An administrator there has to allow it first.",
		textCtlStNotPermitted:       "The host does not permit this station this action without an approval.",
		textCtlStUnread:             "What the host permits could not be read.",
		textCtlStNothingTitle:       "Nothing ran on %s.",
		textCtlStNothingSent:        "Nothing was sent. There is no proposal for this action, so an administrator there has to allow it first.",
		textCtlStRefused:            "The host refused it when its turn came: the permission is gone, or a rule or the state refuses it. Nothing was changed.",
		textCtlStDirect:             "direct: %s",
		textCtlStDirectPartly:       "A deploy service did not answer or the list is cut, so permitted actions may be missing.",
		textCtlPermStacksOnly:       "No group of host actions is permitted. Single actions on stacks are, see Stacks above. Everything else becomes a proposal.",
		textCtlStOrdersPartly:       "A deploy service did not answer, so direct actions on its stacks may be missing.",
		textCtlStOrdersMore:         "Older direct actions on stacks are left out.",
		textCtlGrantRestart:         "restart", textCtlGrantContainer: "restart containers", textCtlGrantCheck: "check for updates", textCtlGrantUpdate: "update",
		textCtlKindContainer: "Restart the container %s of the stack %s", textCtlKindCheck: "Check the stack %s for updates",
	}
}

func ctlStackDirectGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyCtlContainer: "Container neu starten", textKeyCtlCheck: "auf Updates prüfen",
		textTitleCtlStContainer: "Container neu starten", textTitleCtlStCheck: "Stack auf Updates prüfen",
		textTitleCtlStRunRestart: "Stack neu starten", textTitleCtlStRunUpdate: "Stack aktualisieren",
		textLeadCtlStContainer: "Startet einen Container direkt neu, weil der Host es erlaubt. Dafür gibt es keinen Vorschlag.",
		textLeadCtlStCheck:     "Prüft die Registries für einen Stack direkt neu, weil der Host es erlaubt. Dafür gibt es keinen Vorschlag.",
		textLeadCtlStRunRestart: "Startet alle Container eines Stacks neu: direkt, wo der Host es erlaubt, sonst als Vorschlag. " +
			"Die nächste Frage sagt, was davon. Der Grund geht nur mit einem Vorschlag mit.",
		textLeadCtlStRunUpdate: "Aktualisiert einen Stack innerhalb seiner Update-Regel: direkt, wo der Host es erlaubt, sonst als Vorschlag. " +
			"Die nächste Frage sagt, was davon. Der Grund geht nur mit einem Vorschlag mit.",
		textFieldCtlContainer:       "Container",
		textHintCtlStackChoice:      "Was der Host dieser Leitstelle erlaubt, so wie er es nennt.",
		textAskCtlDirectStRestart:   "Den Stack %s auf %s jetzt neu starten?",
		textAskCtlDirectStUpdate:    "Den Stack %s auf %s jetzt aktualisieren?",
		textAskCtlDirectStContainer: "Den Container %s des Stacks %s auf %s jetzt neu starten?",
		textAskCtlDirectStCheck:     "Den Stack %s auf %s jetzt auf Updates prüfen?",
		textCtlNoContainer:          "Dieser Host erlaubt dieser Leitstelle keinen Neustart eines Containers. Ein Admin dort muss ihn zuerst erlauben.",
		textCtlNoCheck:              "Dieser Host erlaubt dieser Leitstelle keine Update-Prüfung. Ein Admin dort muss sie zuerst erlauben.",
		textCtlStNotPermitted:       "Der Host erlaubt dieser Leitstelle diese Aktion nicht ohne Genehmigung.",
		textCtlStUnread:             "Was der Host erlaubt, ließ sich nicht lesen.",
		textCtlStNothingTitle:       "Auf %s lief nichts.",
		textCtlStNothingSent:        "Es wurde nichts gesendet. Für diese Aktion gibt es keinen Vorschlag, ein Admin dort muss sie zuerst erlauben.",
		textCtlStRefused:            "Der Host hat sie abgelehnt, als sie an der Reihe war: Das Recht ist weg, oder eine Regel oder der Zustand lässt es nicht zu. Es blieb alles, wie es war.",
		textCtlStDirect:             "direkt: %s",
		textCtlStDirectPartly:       "Ein Deploy-Dienst hat nicht geantwortet oder die Liste ist gekürzt, erlaubte Aktionen können fehlen.",
		textCtlPermStacksOnly:       "Keine Gruppe von Host-Aktionen ist erlaubt. Einzelne Aktionen an Stacks sind es, siehe Stacks oben. Alles andere wird ein Vorschlag.",
		textCtlStOrdersPartly:       "Ein Deploy-Dienst hat nicht geantwortet, direkte Aktionen an seinen Stacks können fehlen.",
		textCtlStOrdersMore:         "Ältere direkte Aktionen an Stacks sind weggelassen.",
		textCtlGrantRestart:         "neu starten", textCtlGrantContainer: "Container neu starten", textCtlGrantCheck: "auf Updates prüfen", textCtlGrantUpdate: "aktualisieren",
		textCtlKindContainer: "Den Container %s des Stacks %s neu starten", textCtlKindCheck: "Den Stack %s auf Updates prüfen",
	}
}
