package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the routes from labels and of what they mean for a change.

func routesLabelsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColRtState:       "State",
		textRtTargetLabels:   "labels of %s",
		textRtTargetCaddy:    "Caddy labels of %s",
		textRtNoDomain:       "no domain",
		textRtActive:         "active",
		textRtInactive:       "not active",
		textRtUnknown:        "cannot check",
		textRtReplaced:       "replaced",
		textRtBlocked:        "blocked",
		textRtDetailSource:   "Labels of %s. Found in: %s",
		textRtDetailRule:     "Rule: %s",
		textRtDetailActive:   "Traefik sends the requests to the container. This does not say that the app answers.",
		textRtDetailCaddy:    "Labels for Caddy. Qatlas Host only shows them.",
		textRtDetailInstead:  "You can add a route in Qatlas Host instead.",
		textRtDetailReplaced: "The labels of %s serve the domain. The route has no effect and can be removed.",
		textRtDetailBlocked:  "The labels of %s take the domain but do not work:",
		textRtWarnReplaced:   "The Traefik labels of %s already serve %s and go before a route: the route has no effect until they are gone.",
		textRtWarnBlocked:    "The Traefik labels of %s take %s before a route although they do not work (%s): the route has no effect until they are corrected or gone.",
		textRtWarnServing: "The Traefik labels of %s already serve %s, by the rule %s. With the route, Traefik gives each request to the rule with the higher priority, " +
			"which is the longer one unless a label sets it.",
		textRtWarnCaddy: "Caddy reads no Traefik labels. These domains have no route of Qatlas Host and stop working: %s. Add a route for each that you still need.",
		textRtWarnCaddyOpen: "These domains stand only in Traefik labels, too, and get no answer from Caddy. Now they are not served, because their stack or the proxy " +
			"does not run or was not rolled out, or Qatlas Host cannot tell: %s.",
		textRtWarnUnread:  "Not all labels could be read, so a domain in them may be missing here: %s.",
		textRtInCompose:   "compose file",
		textRtInContainer: "running container %s",
		textRtInBoth:      "compose file and running container %s",
	}
}

func routesLabelsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textColRtState:       "Stand",
		textRtTargetLabels:   "Labels von %s",
		textRtTargetCaddy:    "Caddy-Labels von %s",
		textRtNoDomain:       "keine Domain",
		textRtActive:         "aktiv",
		textRtInactive:       "nicht aktiv",
		textRtUnknown:        "nicht prüfbar",
		textRtReplaced:       "ersetzt",
		textRtBlocked:        "blockiert",
		textRtDetailSource:   "Labels von %s. Gefunden in: %s",
		textRtDetailRule:     "Regel: %s",
		textRtDetailActive:   "Traefik schickt die Anfragen an den Container. Ob die App antwortet, sagt das nicht.",
		textRtDetailCaddy:    "Labels für Caddy. Qatlas Host zeigt sie nur an.",
		textRtDetailInstead:  "Du kannst stattdessen eine Route in Qatlas Host anlegen.",
		textRtDetailReplaced: "Die Labels von %s bedienen die Domain. Die Route wirkt nicht und kann entfernt werden.",
		textRtDetailBlocked:  "Die Labels von %s belegen die Domain, wirken aber nicht:",
		textRtWarnReplaced:   "Die Traefik-Labels von %s bedienen %s schon und gehen einer Route vor: Die Route wirkt erst, wenn sie weg sind.",
		textRtWarnBlocked:    "Die Traefik-Labels von %s belegen %s vor einer Route, obwohl sie nicht wirken (%s): Die Route wirkt erst, wenn sie berichtigt oder weg sind.",
		textRtWarnServing: "Die Traefik-Labels von %s bedienen %s schon, mit der Regel %s. Mit der Route gibt Traefik jede Anfrage an die Regel mit der höheren Priorität. " +
			"Das ist die längere, wenn kein Label etwas anderes setzt.",
		textRtWarnCaddy: "Caddy liest keine Traefik-Labels. Diese Domains haben keine Route von Qatlas Host und funktionieren dann nicht mehr: %s. Lege für jede, die du noch brauchst, eine Route an.",
		textRtWarnCaddyOpen: "Auch diese Domains stehen nur in Traefik-Labels und bekommen von Caddy keine Antwort. Jetzt werden sie nicht bedient, weil ihr Stack oder der Proxy " +
			"nicht läuft oder nicht ausgerollt ist, oder Qatlas Host kann es nicht sagen: %s.",
		textRtWarnUnread:  "Nicht alle Labels konnten gelesen werden, eine Domain darin kann hier fehlen: %s.",
		textRtInCompose:   "Compose-Datei",
		textRtInContainer: "laufender Container %s",
		textRtInBoth:      "Compose-Datei und laufender Container %s",
	}
}
