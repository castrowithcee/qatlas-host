package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Routes page of the Software area.
const (
	textPageRecipes      kittui.TextID = "page.recipes"
	textPageRoutes       kittui.TextID = "page.routes"
	textColRtDomain      kittui.TextID = "routes.col.domain"
	textColRtTarget      kittui.TextID = "routes.col.target"
	textColRtCert        kittui.TextID = "routes.col.cert"
	textRtEmpty          kittui.TextID = "routes.empty"
	textRtReading        kittui.TextID = "routes.reading"
	textRtFailed         kittui.TextID = "routes.failed"
	textRtCertACME       kittui.TextID = "routes.cert.acme"
	textRtCertInternal   kittui.TextID = "routes.cert.internal"
	textRtTargetStack    kittui.TextID = "routes.target.stack"
	textRtTargetHost     kittui.TextID = "routes.target.host"
	textColRtState       kittui.TextID = "routes.col.state"
	textRtTargetLabels   kittui.TextID = "routes.target.labels"
	textRtTargetCaddy    kittui.TextID = "routes.target.caddy"
	textRtNoDomain       kittui.TextID = "routes.nodomain"
	textRtActive         kittui.TextID = "routes.state.active"
	textRtInactive       kittui.TextID = "routes.state.inactive"
	textRtUnknown        kittui.TextID = "routes.state.unknown"
	textRtReplaced       kittui.TextID = "routes.state.replaced"
	textRtBlocked        kittui.TextID = "routes.state.blocked"
	textRtDetailSource   kittui.TextID = "routes.detail.source"
	textRtDetailRule     kittui.TextID = "routes.detail.rule"
	textRtDetailActive   kittui.TextID = "routes.detail.active"
	textRtDetailCaddy    kittui.TextID = "routes.detail.caddy"
	textRtDetailInstead  kittui.TextID = "routes.detail.instead"
	textRtDetailReplaced kittui.TextID = "routes.detail.replaced"
	textRtDetailBlocked  kittui.TextID = "routes.detail.blocked"
	textRtWarnReplaced   kittui.TextID = "routes.warn.replaced"
	textRtWarnBlocked    kittui.TextID = "routes.warn.blocked"
	textRtWarnServing    kittui.TextID = "routes.warn.serving"
	textRtWarnCaddy      kittui.TextID = "routes.warn.caddy"
	textRtWarnCaddyOpen  kittui.TextID = "routes.warn.caddyopen"
	textRtWarnUnread     kittui.TextID = "routes.warn.unread"
	textRtInCompose      kittui.TextID = "routes.in.compose"
	textRtInContainer    kittui.TextID = "routes.in.container"
	textRtInBoth         kittui.TextID = "routes.in.both"
	textRtExplain        kittui.TextID = "routes.explain"
	textKeyRtAdd         kittui.TextID = "key.rtadd"
	textKeyRtRemove      kittui.TextID = "key.rtremove"
	textKeyRtInstead     kittui.TextID = "key.rtinstead"
	textTitleRoute       kittui.TextID = "title.route"
	textLeadRoute        kittui.TextID = "lead.route"
	textFieldRtDomain    kittui.TextID = "field.rtdomain"
	textHintRtDomain     kittui.TextID = "hint.rtdomain"
	textFieldRtTarget    kittui.TextID = "field.rttarget"
	textHintRtTarget     kittui.TextID = "hint.rttarget"
	textRtChoiceStack    kittui.TextID = "routes.choice.stack"
	textRtChoiceHost     kittui.TextID = "routes.choice.host"
	textAskRtAddHost     kittui.TextID = "ask.rtaddhost"
	textRtAddHostNote    kittui.TextID = "routes.note.addhost"
	textRtRemoveHostNote kittui.TextID = "routes.note.removehost"
	textFieldRtStack     kittui.TextID = "field.rtstack"
	textHintRtStack      kittui.TextID = "hint.rtstack"
	textFieldRtService   kittui.TextID = "field.rtservice"
	textHintRtService    kittui.TextID = "hint.rtservice"
	textFieldRtPort      kittui.TextID = "field.rtport"
	textHintRtPort       kittui.TextID = "hint.rtport"
	textFieldRtCert      kittui.TextID = "field.rtcert"
	textHintRtCert       kittui.TextID = "hint.rtcert"
	textProblemRtPort    kittui.TextID = "problem.rtport"
	textAskRtAdd         kittui.TextID = "ask.rtadd"
	textAskRtRemove      kittui.TextID = "ask.rtremove"
	textRtAddNote        kittui.TextID = "routes.note.add"
	textRtRemoveNote     kittui.TextID = "routes.note.remove"
)

func routesEnglish() map[kittui.TextID]string {
	return withTexts(routesLabelsEnglish(), reasonEnglish(), map[kittui.TextID]string{
		textPageRecipes:    "Recipes",
		textPageRoutes:     "Routes",
		textColRtDomain:    "Domain",
		textColRtTarget:    "Goes to",
		textColRtCert:      "Certificate",
		textRtEmpty:        "No routes yet. A route sends the requests for a domain to one app.",
		textRtReading:      "Reading the routes and looking for Traefik labels…",
		textRtFailed:       "The routes could not be read: %s",
		textRtCertACME:     "Let's Encrypt",
		textRtCertInternal: "made by the proxy",
		textRtTargetStack:  "service %s of stack %s, port %d",
		textRtTargetHost:   "port %d on this host",
		textRtExplain: "Qatlas Host writes one file per route for Traefik, the proxy of the Traefik recipe, and keeps the list in the stacks repository. " +
			"Your compose files are never changed. Routes from labels come from stacks and containers themselves: Qatlas Host shows them and leaves them alone.",
		textKeyRtAdd:     "add route",
		textKeyRtRemove:  "remove route",
		textKeyRtInstead: "route instead",
		textTitleRoute:   "Add a route",
		textLeadRoute: "This sends the requests for the domain over HTTPS to one service of one stack, or to a port on this host. A stack service gets a network of its own with the proxy, " +
			"so no other app can reach it through the proxy. The domain must point at this host.",
		textFieldRtDomain: "Domain",
		textHintRtDomain:  "For example app.example.org. Plain ASCII, no wildcard.",
		textFieldRtTarget: "Goes to",
		textHintRtTarget:  "A service of a stack, or a program that runs on this host itself. For the host, stack and service stay empty.",
		textRtChoiceStack: "a service of a stack",
		textRtChoiceHost:  "a port on this host",
		textAskRtAddHost:  "Send the requests for %s to port %s on this host?",
		textRtAddHostNote: "Qatlas Host adds the route to its list, writes the file for Traefik and lets the deploy service commit both. The proxy reaches the host on %[1]s, " +
			"the address of the host in the network %[2]s of the proxy stack. For that Qatlas Host opens port %[3]s (tcp) in the firewall (ufw or firewalld) for the network %[2]s only, " +
			"with the reason \"reverse proxy route to <domain>\", so the port stays closed to everyone else. It needs ufw or firewalld to be turned on, and the program must listen on that address or on all addresses.",
		textRtRemoveHostNote: "Qatlas Host removes the route from its list and the file it wrote for Traefik. When no other route uses port %[2]d on the host, " +
			"it also deletes the firewall rule that let the network %[1]s in on that port.",
		textFieldRtStack:   "Stack",
		textHintRtStack:    "The name of the stack, as in the list of stacks.",
		textFieldRtService: "Service",
		textHintRtService:  "The service in the compose file of the stack.",
		textFieldRtPort:    "Port",
		textHintRtPort:     "The port the service listens on inside its container.",
		textFieldRtCert:    "Certificate",
		textHintRtCert:     "Let's Encrypt needs the domain to point at this host and port 80 to be reachable. \"made by the proxy\" suits a host without a public name, browsers will warn.",
		textProblemRtPort:  "Enter a port number from 1 to 65535.",
		textAskRtAdd:       "Send the requests for %s to service %s of stack %s, port %s?",
		textAskRtRemove:    "Remove the route for %s?",
		textRtAddNote: "Qatlas Host adds the route to its list, writes the file for Traefik and lets the deploy service commit both. Traefik reads the file by itself. " +
			"The stack %[1]s joins the network %[2]s with the proxy, which takes effect only at the next rollout of the stack and of the proxy. Nothing in your compose files or the firewall changes.",
		textRtRemoveNote: "Qatlas Host removes the route from its list and the file it wrote for Traefik. When it was the last route to the stack %[1]s, " +
			"the proxy leaves the network %[2]s at its next rollout. The app and its network stay.",
	})
}

func routesGerman() map[kittui.TextID]string {
	return withTexts(routesLabelsGerman(), reasonGerman, map[kittui.TextID]string{
		textPageRecipes:    "Rezepte",
		textPageRoutes:     "Routen",
		textColRtDomain:    "Domain",
		textColRtTarget:    "Ziel",
		textColRtCert:      "Zertifikat",
		textRtEmpty:        "Noch keine Routen. Eine Route schickt die Anfragen für eine Domain an genau eine App.",
		textRtReading:      "Die Routen werden gelesen, und es wird nach Traefik-Labels gesucht…",
		textRtFailed:       "Die Routen konnten nicht gelesen werden: %s",
		textRtCertACME:     "Let's Encrypt",
		textRtCertInternal: "vom Proxy erzeugt",
		textRtTargetStack:  "Dienst %s von Stack %s, Port %d",
		textRtTargetHost:   "Port %d auf diesem Host",
		textRtExplain: "Qatlas Host schreibt je Route eine Datei für Traefik, den Proxy des Rezepts Traefik, und führt die Liste im Repository der Stacks. " +
			"Deine Compose-Dateien ändert es nie. Routen aus Labels stammen von den Stacks und Containern selbst: Qatlas Host zeigt sie an und lässt sie in Ruhe.",
		textKeyRtAdd:     "Route anlegen",
		textKeyRtRemove:  "Route entfernen",
		textKeyRtInstead: "Route stattdessen",
		textTitleRoute:   "Route anlegen",
		textLeadRoute: "Die Anfragen für die Domain gehen über HTTPS an einen Dienst eines Stacks oder an einen Port auf diesem Host. Ein Dienst eines Stacks bekommt ein eigenes Netz mit dem Proxy, " +
			"damit keine andere App ihn über den Proxy erreicht. Die Domain muss auf diesen Host zeigen.",
		textFieldRtDomain: "Domain",
		textHintRtDomain:  "Zum Beispiel app.example.org. Nur ASCII, kein Platzhalter.",
		textFieldRtTarget: "Ziel",
		textHintRtTarget:  "Ein Dienst eines Stacks oder ein Programm, das auf diesem Host selbst läuft. Beim Host bleiben Stack und Dienst leer.",
		textRtChoiceStack: "ein Dienst eines Stacks",
		textRtChoiceHost:  "ein Port auf diesem Host",
		textAskRtAddHost:  "Die Anfragen für %s an Port %s auf diesem Host schicken?",
		textRtAddHostNote: "Qatlas Host nimmt die Route in seine Liste auf, schreibt die Datei für Traefik und lässt den Deploy-Dienst beides committen. Der Proxy erreicht den Host unter %[1]s, " +
			"der Adresse des Hosts im Netz %[2]s des Proxy-Stacks. Dafür öffnet Qatlas Host Port %[3]s (tcp) in der Firewall (ufw oder firewalld) nur für das Netz %[2]s, " +
			"mit der Begründung „reverse proxy route to <Domain>“, der Port bleibt für alle anderen zu. ufw oder firewalld muss eingeschaltet sein, und das Programm muss auf dieser Adresse oder auf allen Adressen lauschen.",
		textRtRemoveHostNote: "Qatlas Host entfernt die Route aus seiner Liste und die Datei, die es für Traefik geschrieben hat. Nutzt keine andere Route Port %[2]d auf dem Host, " +
			"löscht es auch die Regel der Firewall, die das Netz %[1]s auf diesem Port eingelassen hat.",
		textFieldRtStack:   "Stack",
		textHintRtStack:    "Der Name des Stacks, wie in der Liste der Stacks.",
		textFieldRtService: "Dienst",
		textHintRtService:  "Der Dienst in der Compose-Datei des Stacks.",
		textFieldRtPort:    "Port",
		textHintRtPort:     "Der Port, auf dem der Dienst in seinem Container lauscht.",
		textFieldRtCert:    "Zertifikat",
		textHintRtCert:     "Let's Encrypt braucht eine Domain, die auf diesen Host zeigt, und einen erreichbaren Port 80. „vom Proxy erzeugt“ passt für einen Host ohne öffentlichen Namen, Browser warnen dann.",
		textProblemRtPort:  "Gib eine Portnummer von 1 bis 65535 ein.",
		textAskRtAdd:       "Die Anfragen für %s an Dienst %s von Stack %s, Port %s schicken?",
		textAskRtRemove:    "Die Route für %s entfernen?",
		textRtAddNote: "Qatlas Host nimmt die Route in seine Liste auf, schreibt die Datei für Traefik und lässt den Deploy-Dienst beides committen. Traefik liest die Datei selbst. " +
			"Der Stack %[1]s tritt dem Netz %[2]s mit dem Proxy bei, das wirkt erst beim nächsten Rollout des Stacks und des Proxys. An deinen Compose-Dateien und der Firewall ändert sich nichts.",
		textRtRemoveNote: "Qatlas Host entfernt die Route aus seiner Liste und die Datei, die es für Traefik geschrieben hat. War es die letzte Route zum Stack %[1]s, " +
			"verlässt der Proxy das Netz %[2]s bei seinem nächsten Rollout. Die App und ihr Netz bleiben.",
	})
}
