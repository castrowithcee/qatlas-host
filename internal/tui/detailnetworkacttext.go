package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the changes of the Network section of the stack detail.
const (
	textKeyNetJoin  kittui.TextID = "key.netjoin"
	textKeyNetLeave kittui.TextID = "key.netleave"
	textKeyNetAdopt kittui.TextID = "key.netadopt"

	textTitleNetJoin    kittui.TextID = "title.netjoin"
	textTitleNetLeave   kittui.TextID = "title.netleave"
	textTitleNetAdopt   kittui.TextID = "title.netadopt"
	textTitleNetJoined  kittui.TextID = "title.netjoined"
	textColNetService   kittui.TextID = "col.netservice"
	textColNetNote      kittui.TextID = "col.netnote"
	textNetPickNone     kittui.TextID = "network.pick.none"
	textNetNotJoinable  kittui.TextID = "network.notjoinable"
	textNetNotSelect    kittui.TextID = "network.notselectable"
	textAskNetJoin      kittui.TextID = "ask.netjoin"
	textWhatNetJoin     kittui.TextID = "what.netjoin"
	textAskNetLeave     kittui.TextID = "ask.netleave"
	textAskNetLeaveOne  kittui.TextID = "ask.netleaveone"
	textWhatNetLeaveOne kittui.TextID = "what.netleaveone"
	textDoneNetLeaveOne kittui.TextID = "done.netleaveone"
	textNetLeaveRoutes  kittui.TextID = "network.leaveroutes"
	textNetAllServices  kittui.TextID = "network.allservices"
	textWhatNetLeave    kittui.TextID = "what.netleave"
	textAskNetAdopt     kittui.TextID = "ask.netadopt"
	textWhatNetAdopt    kittui.TextID = "what.netadopt"
	textDoneNetJoin     kittui.TextID = "done.netjoin"
	textDoneNetLeave    kittui.TextID = "done.netleave"
	textDoneNetAdopt    kittui.TextID = "done.netadopt"
	textNetLeftBehind   kittui.TextID = "network.leftbehind"
	textAskNetDeploy    kittui.TextID = "ask.netdeploy"
	textWhatNetDeploy   kittui.TextID = "what.netdeploy"
	textNetNoServiceSet kittui.TextID = "network.noservice"
)

func detailNetworkActEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyNetJoin:      "join network",
		textKeyNetLeave:     "end join",
		textKeyNetAdopt:     "keep join",
		textTitleNetJoin:    "Join the proxy network",
		textTitleNetLeave:   "End the join",
		textTitleNetAdopt:   "Keep the join",
		textTitleNetJoined:  "Join set",
		textColNetService:   "service",
		textColNetNote:      "note",
		textNetPickNone:     "The compose files of this stack define no service.",
		textNetNotJoinable:  "Cannot join: %s",
		textNetNotSelect:    "%s cannot join the network: %s",
		textAskNetJoin:      "Join the service %s of the stack %s to its proxy network?",
		textWhatNetJoin:     "The join takes effect at the next rollout of the stack, the running containers stay as they are until then. The joins of other services stay.",
		textAskNetLeave:     "End the join of the stack %s to its proxy network?",
		textAskNetLeaveOne:  "End the join of the service %s of the stack %s to its proxy network?",
		textWhatNetLeaveOne: "The other services stay joined and the network stays. The service leaves the network at the next rollout of the stack.",
		textDoneNetLeaveOne: "The join of the service %s of the stack %s ends at the next rollout.",
		textNetLeaveRoutes:  "These routes stop answering: %s.",
		textNetAllServices:  "all services",
		textWhatNetLeave:    "The running containers of the stack are disconnected from the network immediately, and the network is removed. The service keeps its other networks.",
		textAskNetAdopt:     "Keep the join of the service %s of the stack %s as the file of Qatlas Host too?",
		textWhatNetAdopt:    "The compose file is not changed. Remove its lines yourself afterwards, and the join stays as the file of Qatlas Host from the next rollout on.",
		textDoneNetJoin:     "The service %s of the stack %s joins the network at the next rollout.",
		textDoneNetLeave:    "The join of the stack %s has ended: its running containers are disconnected from the network.",
		textDoneNetAdopt:    "Qatlas Host keeps the join of the service %s of the stack %s as its own file. Remove the lines from the compose file yourself.",
		textNetLeftBehind:   "Left behind: %s",
		textAskNetDeploy:    "The join of the stack %s takes effect at its next rollout. Roll it out now?",
		textWhatNetDeploy:   "The stack is rolled out like with the deploy key, so the service joins the network now.",
		textNetNoServiceSet: "The join is held by the compose files of the stack. Nothing changes.",
	}
}

func detailNetworkActGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyNetJoin:      "Netz beitreten",
		textKeyNetLeave:     "Beitritt beenden",
		textKeyNetAdopt:     "Beitritt übernehmen",
		textTitleNetJoin:    "Dem Proxy-Netz beitreten",
		textTitleNetLeave:   "Beitritt beenden",
		textTitleNetAdopt:   "Beitritt übernehmen",
		textTitleNetJoined:  "Beitritt gesetzt",
		textColNetService:   "Dienst",
		textColNetNote:      "Hinweis",
		textNetPickNone:     "Die Compose-Dateien dieses Stacks definieren keinen Dienst.",
		textNetNotJoinable:  "Kann nicht beitreten: %s",
		textNetNotSelect:    "%s kann dem Netz nicht beitreten: %s",
		textAskNetJoin:      "Den Dienst %s des Stacks %s seinem Proxy-Netz beitreten lassen?",
		textWhatNetJoin:     "Der Beitritt wirkt mit dem nächsten Rollout des Stacks, bis dahin bleiben die laufenden Container, wie sie sind. Die Beitritte anderer Dienste bleiben.",
		textAskNetLeave:     "Den Beitritt des Stacks %s zu seinem Proxy-Netz beenden?",
		textAskNetLeaveOne:  "Den Beitritt des Dienstes %s des Stacks %s zu seinem Proxy-Netz beenden?",
		textWhatNetLeaveOne: "Die anderen Dienste bleiben beigetreten, und das Netz bleibt. Der Dienst verlässt das Netz mit dem nächsten Rollout des Stacks.",
		textDoneNetLeaveOne: "Der Beitritt des Dienstes %s des Stacks %s endet mit dem nächsten Rollout.",
		textNetLeaveRoutes:  "Diese Routen antworten dann nicht mehr: %s.",
		textNetAllServices:  "alle Dienste",
		textWhatNetLeave:    "Die laufenden Container des Stacks werden sofort vom Netz getrennt, und das Netz wird entfernt. Der Dienst behält seine anderen Netze.",
		textAskNetAdopt:     "Den Beitritt des Dienstes %s des Stacks %s auch als Datei von Qatlas Host halten?",
		textWhatNetAdopt:    "Die Compose-Datei wird nicht geändert. Entferne danach ihre Zeilen selbst, dann bleibt der Beitritt ab dem nächsten Rollout als Datei von Qatlas Host bestehen.",
		textDoneNetJoin:     "Der Dienst %s des Stacks %s tritt mit dem nächsten Rollout dem Netz bei.",
		textDoneNetLeave:    "Der Beitritt des Stacks %s ist beendet: Seine laufenden Container sind vom Netz getrennt.",
		textDoneNetAdopt:    "Qatlas Host hält den Beitritt des Dienstes %s des Stacks %s jetzt als eigene Datei. Entferne die Zeilen aus der Compose-Datei selbst.",
		textNetLeftBehind:   "Verblieben: %s",
		textAskNetDeploy:    "Der Beitritt des Stacks %s wirkt mit seinem nächsten Rollout. Jetzt ausrollen?",
		textWhatNetDeploy:   "Der Stack wird wie mit der Deploy-Taste ausgerollt, damit der Dienst jetzt dem Netz beitritt.",
		textNetNoServiceSet: "Die Compose-Dateien des Stacks halten den Beitritt. Nichts ändert sich.",
	}
}
