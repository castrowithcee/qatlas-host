package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the tab Addresses of the Network area: interfaces, routes, the public address and the domains with
// their checks, and what the Overview says about a domain that is not as it should be.
const (
	textNetTabAddresses kittui.TextID = "network.tab.addresses"
	textNSReading       kittui.TextID = "netshow.reading"
	textNSFailed        kittui.TextID = "netshow.failed"
	textNSStale         kittui.TextID = "netshow.stale"
	textNSIfaces        kittui.TextID = "netshow.ifaces"
	textNSIfaceUp       kittui.TextID = "netshow.iface.up"
	textNSIfaceDown     kittui.TextID = "netshow.iface.down"
	textNSNoAddr        kittui.TextID = "netshow.noaddr"
	textNSRoutes        kittui.TextID = "netshow.routes"
	textNSRouteDefault  kittui.TextID = "netshow.route.default"
	textNSRoute         kittui.TextID = "netshow.route"
	textNSPublic        kittui.TextID = "netshow.public"
	textNSPublicOff     kittui.TextID = "netshow.public.off"
	textNSPublicOn      kittui.TextID = "netshow.public.on"
	textNSPublicFailed  kittui.TextID = "netshow.public.failed"
	textNSStOff         kittui.TextID = "netshow.public.stoff"
	textNSStOn          kittui.TextID = "netshow.public.ston"
	textNSDomains       kittui.TextID = "netshow.domains"
	textNSDomainsNote   kittui.TextID = "netshow.domains.note"
	textNSEmpty         kittui.TextID = "netshow.domains.empty"
	textNSColDomain     kittui.TextID = "netshow.col.domain"
	textNSColSource     kittui.TextID = "netshow.col.source"
	textNSColDNS        kittui.TextID = "netshow.col.dns"
	textNSColCert       kittui.TextID = "netshow.col.cert"
	textNSSrcRoute      kittui.TextID = "netshow.src.route"
	textNSSrcManual     kittui.TextID = "netshow.src.manual"
	textNSChecking      kittui.TextID = "netshow.checking"
	textNSDNSHere       kittui.TextID = "netshow.dns.here"
	textNSDNSElsewhere  kittui.TextID = "netshow.dns.elsewhere"
	textNSDNSNone       kittui.TextID = "netshow.dns.none"
	textNSDNSFailed     kittui.TextID = "netshow.dns.failed"
	textNSCertOK        kittui.TextID = "netshow.cert.ok"
	textNSCertExpired   kittui.TextID = "netshow.cert.expired"
	textNSCertOther     kittui.TextID = "netshow.cert.other"
	textNSCertNone      kittui.TextID = "netshow.cert.none"
	textNSExplain       kittui.TextID = "netshow.explain"
	textKeyNSAdd        kittui.TextID = "key.netshowadd"
	textKeyNSRemove     kittui.TextID = "key.netshowremove"
	textKeyNSPublicOn   kittui.TextID = "key.netshowpublicon"
	textKeyNSPublicOff  kittui.TextID = "key.netshowpublicoff"
	textTitleNSDomain   kittui.TextID = "title.netshowdomain"
	textLeadNSDomain    kittui.TextID = "lead.netshowdomain"
	textFieldNSDomain   kittui.TextID = "field.netshowdomain"
	textHintNSDomain    kittui.TextID = "hint.netshowdomain"
	textAskNSAdd        kittui.TextID = "ask.netshowadd"
	textAskNSRemove     kittui.TextID = "ask.netshowremove"
	textAskNSPublicOn   kittui.TextID = "ask.netshowpublicon"
	textAskNSPublicOff  kittui.TextID = "ask.netshowpublicoff"
	textNSPublicNote    kittui.TextID = "netshow.public.note"
	textNSOvElsewhere   kittui.TextID = "overview.net.elsewhere"
	textNSOvNone        kittui.TextID = "overview.net.none"
	textNSOvFailed      kittui.TextID = "overview.net.failed"
	textNSOvExpired     kittui.TextID = "overview.net.expired"
	textNSOvSoon        kittui.TextID = "overview.net.soon"
	textNSOvOther       kittui.TextID = "overview.net.other"
	textNSOvNoCert      kittui.TextID = "overview.net.nocert"
)

var netShowTexts = map[kittui.TextID][2]string{
	textNetTabAddresses: {"Addresses", "Adressen"},
	textNSReading:       {"Reading the network and checking the domains…", "Das Netzwerk wird gelesen und die Domains werden geprüft…"},
	textNSFailed:        {"The network could not be read: %s", "Das Netzwerk ließ sich nicht lesen: %s"},
	textNSStale: {"The network could not be read just now. The values below are from the last time it worked.",
		"Das Netzwerk ließ sich gerade nicht lesen. Die Werte unten stammen vom letzten erfolgreichen Lesen."},
	textNSIfaces:       {"Interfaces and addresses", "Schnittstellen und Adressen"},
	textNSIfaceUp:      {"up", "oben"},
	textNSIfaceDown:    {"down", "unten"},
	textNSNoAddr:       {"no address", "keine Adresse"},
	textNSRoutes:       {"Routes", "Routen"},
	textNSRouteDefault: {"everything else goes via %s on %s", "alles andere geht über %s auf %s"},
	textNSRoute:        {"%s on %s", "%s auf %s"},
	textNSPublic:       {"Public address", "Öffentliche Adresse"},
	textNSStOff:        {"not asked", "nicht abgefragt"},
	textNSStOn:         {"asked", "abgefragt"},
	textNSPublicOff: {
		"Qatlas Host does not ask for the public address, so nothing leaves this host for it. The DNS check then compares the records with the addresses of the interfaces only, " +
			"which is not enough behind a router with NAT. The key below turns the lookup on after a question.",
		"Qatlas Host fragt die öffentliche Adresse nicht ab, dafür verlässt also nichts diesen Host. Die DNS-Prüfung vergleicht die Einträge dann nur mit den Adressen der Schnittstellen, " +
			"was hinter einem Router mit NAT nicht reicht. Die Taste unten schaltet die Abfrage nach einer Rückfrage ein."},
	textNSPublicOn: {"%s, as %s sees it. Each reading of this page asks that service, which learns the address of this host.",
		"%s, so wie %s sie sieht. Jedes Lesen dieser Seite fragt diesen Dienst, der damit die Adresse dieses Hosts erfährt."},
	textNSPublicFailed: {"The service %s gave no address: %s. The lookup is on, so each reading asks it again.",
		"Der Dienst %s hat keine Adresse genannt: %s. Die Abfrage ist an, jedes Lesen fragt ihn also erneut."},
	textNSDomains:     {"Domains", "Domains"},
	textNSDomainsNote: {"routes and by hand", "Routen und von Hand"},
	textNSEmpty: {"No domains yet. Routes of the reverse proxy appear here by themselves, and the key below adds a domain by hand.",
		"Noch keine Domains. Routen des Reverse Proxys erscheinen hier von selbst, und die Taste unten trägt eine Domain von Hand ein."},
	textNSColDomain:    {"DOMAIN", "DOMAIN"},
	textNSColSource:    {"FROM", "AUS"},
	textNSColDNS:       {"DNS RECORD", "DNS-EINTRAG"},
	textNSColCert:      {"CERTIFICATE", "ZERTIFIKAT"},
	textNSSrcRoute:     {"route", "Route"},
	textNSSrcManual:    {"by hand", "von Hand"},
	textNSChecking:     {"being checked…", "wird geprüft…"},
	textNSDNSHere:      {"points here", "zeigt hierher"},
	textNSDNSElsewhere: {"points elsewhere", "zeigt woandershin"},
	textNSDNSNone:      {"no record", "kein Eintrag"},
	textNSDNSFailed:    {"lookup failed", "Abfrage gescheitert"},
	textNSCertOK:       {"valid until %s", "gültig bis %s"},
	textNSCertExpired:  {"expired on %s", "abgelaufen am %s"},
	textNSCertOther:    {"for another name", "für einen anderen Namen"},
	textNSCertNone:     {"none served", "keines geliefert"},
	textNSExplain: {
		"For each domain Qatlas Host looks up the A and AAAA records through the DNS of this host and says whether one is an address of this host. It also opens a TLS connection " +
			"to port 443 of this host, asks for the domain and reads the certificate that is served, without trusting it. Qatlas Host changes no network setting and sets no DNS record.",
		"Für jede Domain fragt Qatlas Host die A- und AAAA-Einträge über das DNS dieses Hosts ab und sagt, ob einer davon eine Adresse dieses Hosts ist. Außerdem öffnet es eine TLS-Verbindung " +
			"zu Port 443 dieses Hosts, fragt nach der Domain und liest das gelieferte Zertifikat, ohne ihm zu vertrauen. Qatlas Host ändert keine Netzwerkeinstellung und setzt keinen DNS-Eintrag."},
	textKeyNSAdd:       {"add domain", "Domain eintragen"},
	textKeyNSRemove:    {"remove domain", "Domain entfernen"},
	textKeyNSPublicOn:  {"ask public address", "öffentliche Adresse abfragen"},
	textKeyNSPublicOff: {"stop asking", "Abfrage beenden"},
	textTitleNSDomain:  {"Add a domain", "Domain eintragen"},
	textLeadNSDomain: {
		"Qatlas Host will check this domain as it checks the domains of your routes: its DNS record and its certificate. Nothing about the domain is changed.",
		"Qatlas Host prüft diese Domain wie die Domains deiner Routen: ihren DNS-Eintrag und ihr Zertifikat. An der Domain wird nichts geändert."},
	textFieldNSDomain: {"Domain", "Domain"},
	textHintNSDomain: {"For example blog.example.org. Letters, digits and dashes, no wildcard and no IP address.",
		"Zum Beispiel blog.example.org. Buchstaben, Ziffern und Bindestriche, kein Platzhalter und keine IP-Adresse."},
	textAskNSAdd: {"Add %s to the domains that Qatlas Host checks by hand. It is written to /etc/qhost/network.json, and only the DNS record and the certificate of the domain are read.",
		"%s zu den Domains hinzufügen, die Qatlas Host von Hand prüft. Es wird in /etc/qhost/network.json geschrieben, und nur der DNS-Eintrag und das Zertifikat der Domain werden gelesen."},
	textAskNSRemove: {"Remove %s from the domains that Qatlas Host checks by hand. A route to it stays checked.",
		"%s aus den Domains entfernen, die Qatlas Host von Hand prüft. Eine Route dorthin bleibt geprüft."},
	textAskNSPublicOn: {"Ask %s for the public address of this host each time this page is read. That service learns the address of this host and that a program there asked.",
		"Bei jedem Lesen dieser Seite %s nach der öffentlichen Adresse dieses Hosts fragen. Dieser Dienst erfährt die Adresse dieses Hosts und dass ein Programm dort gefragt hat."},
	textAskNSPublicOff: {"Stop asking for the public address. Nothing leaves this host for it any more.",
		"Die öffentliche Adresse nicht mehr abfragen. Dafür verlässt nichts mehr diesen Host."},
	textNSPublicNote: {"The command line chooses another service: sudo qhost network public on --service <https address>.",
		"Auf der Kommandozeile wählst du einen anderen Dienst: sudo qhost network public on --service <https-Adresse>."},
	textNSOvElsewhere: {"DNS elsewhere", "DNS woanders"},
	textNSOvNone:      {"no DNS record", "kein DNS-Eintrag"},
	textNSOvFailed:    {"DNS lookup failed", "DNS-Abfrage gescheitert"},
	textNSOvExpired:   {"certificate expired", "Zertifikat abgelaufen"},
	textNSOvSoon:      {"certificate ends soon", "Zertifikat endet bald"},
	textNSOvOther:     {"wrong certificate", "falsches Zertifikat"},
	textNSOvNoCert:    {"no certificate", "kein Zertifikat"},
}

func netShowEnglish() map[kittui.TextID]string { return pickTexts(netShowTexts, 0) }

func netShowGerman() map[kittui.TextID]string { return pickTexts(netShowTexts, 1) }
