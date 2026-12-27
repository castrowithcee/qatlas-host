package tui

import (
	"maps"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/routefound"
)

// The texts of the reasons of a route from labels. The English sentences are those of routefound with the name of the
// product, except where they name a command or join with a semicolon.

func reasonID(c routefound.Code) kittui.TextID { return kittui.TextID("routes.reason." + string(c)) }

// withTexts adds the texts of the labels and of their reasons to those of the page.
func withTexts(labels map[kittui.TextID]string, reasons map[routefound.Code]string, texts map[kittui.TextID]string) map[kittui.TextID]string {
	maps.Copy(texts, labels)
	for c, s := range reasons {
		texts[reasonID(c)] = s
	}
	return texts
}

func reasonEnglish() map[routefound.Code]string {
	out := map[routefound.Code]string{}
	for _, c := range routefound.Codes() {
		out[c] = strings.ReplaceAll(routefound.Template(c), "qhost", "Qatlas Host")
	}
	maps.Copy(out, reasonOwnEnglish)
	return out
}

var reasonOwnEnglish = map[routefound.Code]string{
	routefound.NameConflict:     "%s uses the same name for a router or service, and Traefik drops or mixes both. Give each its own name",
	routefound.NetworkAmbiguous: "the container is in several networks, Traefik picks any of them, and the proxy is not in each. Name one in traefik.docker.network",
	routefound.PortAmbiguous:    "the container exposes several ports, and Traefik takes the lowest, %s. Set loadbalancer.server.port to the right one",
	routefound.LabelsOff:        "Traefik does not read labels, because its setting Read stack labels is off. Turn it on in the settings of the recipe Traefik, or add a route",
	routefound.ProxyDown:        "the Traefik of Qatlas Host does not run. Roll out its stack",
	routefound.ProxyOutdated:    "Traefik was not rolled out since it reads labels. Roll out its stack",
	routefound.CaddyProxy:       "the reverse proxy is Caddy, which reads no Traefik labels. Add a route instead",
	routefound.Rootless:         "it runs in the engine %s, which the Traefik of Qatlas Host does not read. Add a route to a port on the host instead",
	routefound.NotRolledOut:     "the stack was not rolled out since its labels count or were changed. Roll it out",
	routefound.NoNetwork: "the proxy and the container share no network. Take traefik.docker.network and network_mode out of the compose file and roll the stack out, " +
		"then Qatlas Host joins only the two with the network %s, or add a route",
	routefound.NoNetworkExisting:   "the proxy in container %s and this container share no network. They need one that only these two are in",
	routefound.PortMissing:         "the container exposes no port and the labels name none for service %s. Set loadbalancer.server.port or expose the port",
	routefound.EntryPointRedirects: "the entry point %s only redirects to HTTPS. Leave entrypoints out or name the one for HTTPS",
}

var reasonGerman = map[routefound.Code]string{
	routefound.EnableMissing:      "das Label traefik.enable=true fehlt",
	routefound.Disabled:           "das Label traefik.enable schaltet den Dienst aus",
	routefound.EnableValue:        "das Label traefik.enable ist nicht genau true",
	routefound.LabelsOff:          "Traefik liest keine Labels, weil seine Einstellung Stack-Labels lesen aus ist. Schalte sie in den Einstellungen des Rezepts Traefik ein oder lege eine Route an",
	routefound.ProxyIgnoresLabels: "das Traefik im Container %s ist nicht dafür eingerichtet, Docker-Labels zu lesen",
	routefound.CaddyProxy:         "der Reverse Proxy ist Caddy, das keine Traefik-Labels liest. Lege stattdessen eine Route an",
	routefound.ProxyDown:          "das Traefik von Qatlas Host läuft nicht. Rolle seinen Stack aus",
	routefound.ProxyOutdated:      "Traefik wurde nicht ausgerollt, seit es Labels liest. Rolle seinen Stack aus",
	routefound.Rootless:           "er läuft in der Engine %s, die das Traefik von Qatlas Host nicht liest. Lege stattdessen eine Route auf einen Port des Hosts an",
	routefound.OtherEngine:        "er läuft in der Container-Engine %s, und das Traefik in der Engine %s liest sie nicht",
	routefound.NotRolledOut:       "der Stack wurde nicht ausgerollt, seit seine Labels gelten oder geändert wurden. Rolle ihn aus",
	routefound.NotRunning:         "kein Container des Dienstes läuft",
	routefound.Unhealthy:          "der Container ist laut Healthcheck %s, und Traefik lässt ihn aus, bis er gesund ist",
	routefound.LabelInvalid:       "das Label %s hat einen Wert, den Traefik ablehnt, und damit alle Labels des Containers",
	routefound.NoNetwork: "Proxy und Container teilen kein Netz. Nimm traefik.docker.network und network_mode aus der Compose-Datei und rolle den Stack aus, " +
		"dann verbindet Qatlas Host nur die beiden mit dem Netz %s, oder lege eine Route an",
	routefound.NoNetworkExisting:   "der Proxy im Container %s und dieser Container teilen kein Netz. Sie brauchen eines, in dem nur diese beiden sind",
	routefound.PortMissing:         "der Container gibt keinen Port an und die Labels nennen keinen für den Dienst %s. Setze loadbalancer.server.port oder gib den Port an",
	routefound.NoRule:              "die Labels haben keine Regel mit einer Domain",
	routefound.RuleInvalid:         "die Regel hat eine Form, die Traefik ablehnt",
	routefound.EntryPointUnknown:   "der Proxy hat keinen Entrypoint %s",
	routefound.EntryPointRedirects: "der Entrypoint %s leitet nur auf HTTPS um. Lass entrypoints weg oder nenne den für HTTPS",
	routefound.TLSMismatch:         "der Entrypoint %s und das Label tls passen nicht zusammen: HTTPS braucht tls, reines HTTP darf es nicht haben",
	routefound.ResolverUnknown:     "der Proxy hat keinen Zertifikats-Resolver %s, deshalb lehnen Browser sein Zertifikat ab",
	routefound.ServiceUnknown:      "keine Labels definieren den Dienst %s, den der Router nennt",
	routefound.ServiceAmbiguous:    "die Labels definieren mehrere Dienste und der Router nennt keinen",
	routefound.MiddlewareUnknown:   "die Middleware %s ist nicht definiert",
	routefound.NameConflict:        "%s verwendet denselben Namen für einen Router oder Dienst, und Traefik verwirft oder vermischt beide. Gib jedem einen eigenen Namen",
	routefound.DomainDuplicate:     "die Domain %s steht auch in den Labels von %s",
	routefound.RouteFirst:          "für die Domain %s geht die Route %s vor, weil die Labels eine niedrigere Priorität setzen",
	routefound.NoProxy:             "Qatlas Host hat auf diesem Host kein Traefik in einem Container gefunden",
	routefound.Unread:              "nicht alle Container konnten gelesen werden",
	routefound.ProxyUnread:         "die Konfiguration des Traefik im Container %s kann nicht gelesen werden",
	routefound.ProxyStale:          "die Konfiguration des Traefik im Container %s wurde nach seinem Start geändert und gilt ab dem nächsten Start",
	routefound.ProxyConstraints:    "das Traefik im Container %s wählt Container nach einer Regel aus, die Qatlas Host nicht prüft",
	routefound.OtherRoutes:         "das Traefik im Container %s hat weitere Routen, die Qatlas Host nicht lesen kann, und eine kann die Domain belegen",
	routefound.LabelUnchecked:      "Qatlas Host prüft das Label %s nicht",
	routefound.NetworkAmbiguous:    "der Container ist in mehreren Netzen, Traefik nimmt irgendeines davon, und der Proxy ist nicht in jedem. Nenne eines in traefik.docker.network",
	routefound.NetworkUnchecked:    "Qatlas Host kann nicht sagen, ob der Proxy den Container mit ihren Netzeinstellungen erreicht",
	routefound.PortAmbiguous:       "der Container gibt mehrere Ports an, und Traefik nimmt den niedrigsten, %s. Setze loadbalancer.server.port auf den richtigen",
	routefound.RuleUnchecked:       "Qatlas Host kann diese Regel nicht prüfen",
	routefound.DefaultRule:         "die Labels haben keine Regel, und es gilt die Standardregel des Proxys, die Qatlas Host nicht prüft",
	routefound.NoDomain:            "die Regel nennt keine einzelne Domain",
	routefound.ServiceUnchecked:    "Qatlas Host prüft den Dienst %s nicht, der anderswo definiert ist",
	routefound.MiddlewareUnchecked: "Qatlas Host prüft die Middleware %s nicht",
	routefound.DomainShared:        "eine andere Regel in %s kann die Domain %s belegen",
	routefound.NotHTTP:             "die Labels gelten für TCP oder UDP, was Qatlas Host nicht prüft",
	routefound.NoCertificate:       "ohne Zertifikats-Resolver holt Traefik dafür kein Zertifikat von Let's Encrypt",
	routefound.LabelsChanged:       "die Compose-Datei hat inzwischen andere Labels, die ab dem nächsten Ausrollen gelten",
	routefound.EntryPointPartly:    "der Proxy hat keinen Entrypoint %s, es gelten nur die anderen",
}

func (m *Model) reasonSentence(r routefound.Reason) string {
	args := make([]any, len(r.Args))
	for i, a := range r.Args {
		args[i] = a
	}
	return m.text.Lookup(reasonID(r.Code), args...)
}

func (m *Model) reasonSentences(reasons []routefound.Reason) string {
	out := make([]string, len(reasons))
	for i, r := range reasons {
		out[i] = m.reasonSentence(r)
	}
	return strings.Join(out, ", ")
}
