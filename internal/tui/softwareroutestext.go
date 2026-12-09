package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Routes page of the Software area.
const (
	textPageRecipes    kittui.TextID = "page.recipes"
	textPageRoutes     kittui.TextID = "page.routes"
	textColRtDomain    kittui.TextID = "routes.col.domain"
	textColRtTarget    kittui.TextID = "routes.col.target"
	textColRtCert      kittui.TextID = "routes.col.cert"
	textRtEmpty        kittui.TextID = "routes.empty"
	textRtReading      kittui.TextID = "routes.reading"
	textRtFailed       kittui.TextID = "routes.failed"
	textRtCertACME     kittui.TextID = "routes.cert.acme"
	textRtCertInternal kittui.TextID = "routes.cert.internal"
	textRtTargetStack  kittui.TextID = "routes.target.stack"
	textRtTargetHost   kittui.TextID = "routes.target.host"
	textRtFoundTitle   kittui.TextID = "routes.found.title"
	textRtFoundNote    kittui.TextID = "routes.found.note"
	textRtFoundRule    kittui.TextID = "routes.found.rule"
	textRtFoundEnable  kittui.TextID = "routes.found.enable"
	textRtInCompose    kittui.TextID = "routes.in.compose"
	textRtInContainer  kittui.TextID = "routes.in.container"
	textRtInBoth       kittui.TextID = "routes.in.both"
	textRtExplain      kittui.TextID = "routes.explain"
	textKeyRtAdd       kittui.TextID = "key.rtadd"
	textKeyRtRemove    kittui.TextID = "key.rtremove"
	textTitleRoute     kittui.TextID = "title.route"
	textLeadRoute      kittui.TextID = "lead.route"
	textFieldRtDomain  kittui.TextID = "field.rtdomain"
	textHintRtDomain   kittui.TextID = "hint.rtdomain"
	textFieldRtStack   kittui.TextID = "field.rtstack"
	textHintRtStack    kittui.TextID = "hint.rtstack"
	textFieldRtService kittui.TextID = "field.rtservice"
	textHintRtService  kittui.TextID = "hint.rtservice"
	textFieldRtPort    kittui.TextID = "field.rtport"
	textHintRtPort     kittui.TextID = "hint.rtport"
	textFieldRtCert    kittui.TextID = "field.rtcert"
	textHintRtCert     kittui.TextID = "hint.rtcert"
	textProblemRtPort  kittui.TextID = "problem.rtport"
	textAskRtAdd       kittui.TextID = "ask.rtadd"
	textAskRtRemove    kittui.TextID = "ask.rtremove"
	textRtAddNote      kittui.TextID = "routes.note.add"
	textRtRemoveNote   kittui.TextID = "routes.note.remove"
)

func routesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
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
		textRtFoundTitle:   "Found labels",
		textRtFoundNote:    "shown only, never changed",
		textRtFoundRule:    "%s: %s (%s)",
		textRtFoundEnable:  "%s: traefik.enable=%s, no rule (%s)",
		textRtInCompose:    "compose file",
		textRtInContainer:  "running container %s",
		textRtInBoth:       "compose file and running container %s",
		textRtExplain: "qhost writes one file per route for Traefik, the proxy of the Traefik recipe, and keeps the list in the stacks repository. " +
			"Your compose files are never changed. The labels above belong to stacks and containers that already tell Traefik what to do themselves: " +
			"qhost shows them and leaves them alone.",
		textKeyRtAdd:    "add route",
		textKeyRtRemove: "remove route",
		textTitleRoute:  "Add a route",
		textLeadRoute: "This sends the requests for the domain over HTTPS to one service of one stack. The service gets a network of its own with the proxy, " +
			"so no other app can reach it through the proxy. The domain must point at this host.",
		textFieldRtDomain:  "Domain",
		textHintRtDomain:   "For example app.example.org. Plain ASCII, no wildcard.",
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
		textRtAddNote: "qhost adds the route to its list, writes the file for Traefik and lets the deploy service commit both. Traefik reads the file by itself. " +
			"The stack %[1]s joins the network %[2]s with the proxy, which takes effect only at the next rollout of the stack and of the proxy. Nothing in your compose files or the firewall changes.",
		textRtRemoveNote: "qhost removes the route from its list and the file it wrote for Traefik. When it was the last route to the stack %[1]s, " +
			"the proxy leaves the network %[2]s at its next rollout. The app and its network stay.",
	}
}

func routesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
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
		textRtFoundTitle:   "Gefundene Labels",
		textRtFoundNote:    "nur angezeigt, nie geändert",
		textRtFoundRule:    "%s: %s (%s)",
		textRtFoundEnable:  "%s: traefik.enable=%s, keine Regel (%s)",
		textRtInCompose:    "Compose-Datei",
		textRtInContainer:  "laufender Container %s",
		textRtInBoth:       "Compose-Datei und laufender Container %s",
		textRtExplain: "qhost schreibt je Route eine Datei für Traefik, den Proxy des Rezepts Traefik, und führt die Liste im Repository der Stacks. " +
			"Deine Compose-Dateien ändert es nie. Die Labels oben gehören zu Stacks und Containern, die Traefik schon selbst sagen, was zu tun ist: " +
			"qhost zeigt sie an und lässt sie in Ruhe.",
		textKeyRtAdd:    "Route anlegen",
		textKeyRtRemove: "Route entfernen",
		textTitleRoute:  "Route anlegen",
		textLeadRoute: "Die Anfragen für die Domain gehen über HTTPS an einen Dienst eines Stacks. Der Dienst bekommt ein eigenes Netz mit dem Proxy, " +
			"damit keine andere App ihn über den Proxy erreicht. Die Domain muss auf diesen Host zeigen.",
		textFieldRtDomain:  "Domain",
		textHintRtDomain:   "Zum Beispiel app.example.org. Nur ASCII, kein Platzhalter.",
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
		textRtAddNote: "qhost nimmt die Route in seine Liste auf, schreibt die Datei für Traefik und lässt den Deploy-Dienst beides committen. Traefik liest die Datei selbst. " +
			"Der Stack %[1]s tritt dem Netz %[2]s mit dem Proxy bei, das wirkt erst beim nächsten Rollout des Stacks und des Proxys. An deinen Compose-Dateien und der Firewall ändert sich nichts.",
		textRtRemoveNote: "qhost entfernt die Route aus seiner Liste und die Datei, die es für Traefik geschrieben hat. War es die letzte Route zum Stack %[1]s, " +
			"verlässt der Proxy das Netz %[2]s bei seinem nächsten Rollout. Die App und ihr Netz bleiben.",
	}
}
