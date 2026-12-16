package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// The texts of the routes and ports in the preview of an import.
const (
	textHeadImportSetup    kittui.TextID = "stackimport.setup.head"
	textSetupNote          kittui.TextID = "stackimport.setup.note"
	textSetupRoute         kittui.TextID = "stackimport.setup.route"
	textSetupPort          kittui.TextID = "stackimport.setup.port"
	textSetupPortReason    kittui.TextID = "stackimport.setup.portreason"
	textSetupCommand       kittui.TextID = "stackimport.setup.command"
	textSetupStateSetUp    kittui.TextID = "stackimport.setup.state.setup"
	textSetupStateThere    kittui.TextID = "stackimport.setup.state.there"
	textSetupStateConflict kittui.TextID = "stackimport.setup.state.conflict"
	textSetupStateNot      kittui.TextID = "stackimport.setup.state.not"
	textSetupStateUnsure   kittui.TextID = "stackimport.setup.state.unchecked"
	textSetupStateClosed   kittui.TextID = "stackimport.setup.state.closed"
	textSetupDNSHere       kittui.TextID = "stackimport.setup.dns.here"
	textSetupDNSElsewhere  kittui.TextID = "stackimport.setup.dns.elsewhere"
	textSetupDNSNone       kittui.TextID = "stackimport.setup.dns.none"
	textSetupDNSFailed     kittui.TextID = "stackimport.setup.dns.failed"
)

var (
	importStateTexts = map[string]kittui.TextID{
		stackimport.StateSetUp: textSetupStateSetUp, stackimport.StateThere: textSetupStateThere, stackimport.StateConflict: textSetupStateConflict,
		stackimport.StateNotPossible: textSetupStateNot, stackimport.StateUnchecked: textSetupStateUnsure, stackimport.StateClosed: textSetupStateClosed,
	}
	importDNSTexts = map[netshow.DNSState]kittui.TextID{
		netshow.DNSHere: textSetupDNSHere, netshow.DNSElsewhere: textSetupDNSElsewhere, netshow.DNSNone: textSetupDNSNone, netshow.DNSFailed: textSetupDNSFailed,
	}
)

var importSetupTexts = map[kittui.TextID][2]string{
	textHeadImportSetup: {"Routes and ports of the old host (%d)", "Routen und Ports des alten Hosts (%d)"},
	textSetupNote: {
		"They are set up once the stack runs. If one fails, the import stands, and the result names it with the command.",
		"Sie werden eingerichtet, sobald der Stack läuft. Scheitert etwas davon, bleibt der Import bestehen, und das Ergebnis nennt es mit dem Befehl.",
	},
	textSetupRoute:         {"Route %s to the service %s: %s", "Route %s zum Dienst %s: %s"},
	textSetupPort:          {"Port %d of %s: %s", "Port %d von %s: %s"},
	textSetupPortReason:    {"Port %d of %s, reason \"%s\": %s", "Port %d von %s, Begründung „%s“: %s"},
	textSetupCommand:       {"By hand: %s", "Von Hand: %s"},
	textSetupStateSetUp:    {"is set up", "wird eingerichtet"},
	textSetupStateThere:    {"there already", "schon vorhanden"},
	textSetupStateConflict: {"CONFLICT, is not set up", "KONFLIKT, wird nicht eingerichtet"},
	textSetupStateNot:      {"cannot be set up", "nicht einrichtbar"},
	textSetupStateUnsure:   {"not checked yet", "noch nicht geprüft"},
	textSetupStateClosed:   {"stays closed", "bleibt geschlossen"},
	textSetupDNSHere:       {"Its DNS record points to this host.", "Ihr DNS-Eintrag zeigt auf diesen Host."},
	textSetupDNSElsewhere: {
		"Its DNS record points to %s, which is no known address of this host. The certificate succeeds only once it points here. qhost sets no DNS records.",
		"Ihr DNS-Eintrag zeigt auf %s, keine bekannte Adresse dieses Hosts. Das Zertifikat gelingt erst, wenn er hierher zeigt. qhost setzt keine DNS-Einträge.",
	},
	textSetupDNSNone: {
		"The domain has no DNS record. The certificate succeeds only once one points to this host. qhost sets no DNS records.",
		"Die Domain hat keinen DNS-Eintrag. Das Zertifikat gelingt erst, wenn einer auf diesen Host zeigt. qhost setzt keine DNS-Einträge.",
	},
	textSetupDNSFailed: {
		"Its DNS record could not be looked up. The certificate succeeds only once it points to this host. qhost sets no DNS records.",
		"Ihr DNS-Eintrag ließ sich nicht nachschlagen. Das Zertifikat gelingt erst, wenn er auf diesen Host zeigt. qhost setzt keine DNS-Einträge.",
	},
}

// importOutcomeTexts are the words of each code of a route or a port: why and what to do, English then German. Without
// anything to do the second is empty.
var importOutcomeTexts = map[string][4]string{
	stackimport.RouteThere: {
		"This host has the same route already.",
		"If the domain does not reach the stack, remove the route and add it again.",
		"Dieser Host hat dieselbe Route schon.",
		"Führt die Domain nicht zum Stack, entferne die Route und füge sie neu hinzu."},
	stackimport.RouteTaken: {
		"The domain has another route on this host.",
		"Remove that route or give it another domain, then add this one.",
		"Die Domain hat auf diesem Host schon eine andere Route.",
		"Entferne diese Route oder gib ihr eine andere Domain, dann füge die neue hinzu."},
	stackimport.RouteLabels: {
		"The labels of another stack or container on this host lead the domain elsewhere.",
		"Remove the labels, then add the route.",
		"Die Labels eines anderen Stacks oder Containers auf diesem Host führen die Domain woandershin.",
		"Entferne die Labels, dann füge die Route hinzu."},
	stackimport.RouteInvalid: {
		"The archive names no usable domain, service, port or certificate for it.",
		"Look at the route on the old host and add it by hand with 'sudo qhost route add'.",
		"Das Archiv nennt dafür keine brauchbare Domain, keinen brauchbaren Dienst, Port oder kein brauchbares Zertifikat.",
		"Sieh dir die Route auf dem alten Host an und füge sie von Hand mit 'sudo qhost route add' hinzu."},
	stackimport.RouteNoPort: {
		"The archive does not name the port or the certificate of the route.",
		"Look them up on the old host with 'qhost route list', then add the route with its port.",
		"Das Archiv nennt den Port oder das Zertifikat der Route nicht.",
		"Sieh beides auf dem alten Host mit 'qhost route list' nach, dann füge die Route mit ihrem Port hinzu."},
	stackimport.RouteService: {
		"The compose files of the stack have no such service.",
		"Add a route to a service the stack has with 'sudo qhost route add'.",
		"Die Compose-Dateien des Stacks haben keinen solchen Dienst.",
		"Füge mit 'sudo qhost route add' eine Route zu einem Dienst hinzu, den der Stack hat."},
	stackimport.RouteNoProxy: {
		"This host has no reverse proxy of qhost.",
		"Install one with 'sudo qhost software install traefik' or 'sudo qhost software install caddy', before the import or after it, then add the route.",
		"Dieser Host hat keinen Reverse Proxy von qhost.",
		"Installiere einen mit 'sudo qhost software install traefik' oder 'sudo qhost software install caddy', vor dem Import oder danach, dann füge die Route hinzu."},
	stackimport.RouteSecond: {
		"qhost joins only one service of a stack to the network with the proxy, and another route leads to one already.",
		"Let one service of the stack answer all its domains, or publish the port of this one and add a route to the host.",
		"qhost verbindet nur einen Dienst eines Stacks mit dem Netz des Proxys, und eine andere Route führt schon zu einem.",
		"Lass einen Dienst des Stacks alle seine Domains beantworten, oder veröffentliche den Port dieses Dienstes und füge eine Route zum Host hinzu."},
	stackimport.RouteUnreadable: {
		"The list of routes of this host cannot be read, so nobody can tell whether the domain is free. The import looks again as root before it adds the route.", "",
		"Die Liste der Routen dieses Hosts lässt sich nicht lesen, darum lässt sich nicht sagen, ob die Domain frei ist. Der Import sieht als root noch einmal nach, bevor er die Route hinzufügt.", ""},
	stackimport.PortThere: {"The firewall of this host has the port open already.", "", "Die Firewall dieses Hosts hat den Port schon offen.", ""},
	stackimport.PortClosed: {
		"The firewall of the old host did not have it open.", "",
		"Die Firewall des alten Hosts hatte ihn nicht offen.", ""},
	stackimport.PortUnknown: {
		"The export could not read whether the firewall of the old host had it open.",
		"Open the port by hand if it has to be reached from outside.",
		"Der Export konnte nicht lesen, ob die Firewall des alten Hosts ihn offen hatte.",
		"Öffne den Port von Hand, wenn er von außen erreichbar sein muss."},
	stackimport.PortNotPublished: {
		"The compose files do not publish this port to the outside, and only ports of the stack are opened.",
		"Check on the old host what the port is for.",
		"Die Compose-Dateien veröffentlichen diesen Port nicht nach außen, und nur Ports des Stacks werden geöffnet.",
		"Prüfe auf dem alten Host, wofür der Port da ist."},
	stackimport.PortNoFirewall: {
		"qhost does not lead the firewall of this host.",
		"Turn on ufw with 'sudo qhost host apply firewall.enable --confirm', or open the port in the firewall you use.",
		"qhost führt die Firewall dieses Hosts nicht.",
		"Schalte ufw mit 'sudo qhost host apply firewall.enable --confirm' ein oder öffne den Port in der Firewall, die du nutzt."},
	stackimport.PortUnreadable: {
		"The ports the firewall has open cannot be read. The import looks again as root before it opens the port.", "",
		"Die offenen Ports der Firewall lassen sich nicht lesen. Der Import sieht als root noch einmal nach, bevor er den Port öffnet.", ""},
}

func importOutcomeID(code, part string) kittui.TextID {
	return kittui.TextID("stackimport.setup." + code + "." + part)
}

// importSetupWords are the texts of this file in the language lang, 0 English and 1 German.
func importSetupWords(lang int) map[kittui.TextID]string {
	t := pickTexts(importSetupTexts, lang)
	for code, w := range importOutcomeTexts {
		t[importOutcomeID(code, "why")] = w[2*lang]
		if w[2*lang+1] != "" {
			t[importOutcomeID(code, "fix")] = w[2*lang+1]
		}
	}
	return t
}
