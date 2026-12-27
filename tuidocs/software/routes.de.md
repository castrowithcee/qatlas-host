---
title: Routen
keywords: [Routen, Domain, Reverse Proxy, Traefik, Caddy, Zertifikat, Let's Encrypt, Labels, Netz, Rollout]
---
# Routen

Eine Route schickt die Anfragen für eine Domain über HTTPS an genau eine App. Qatlas Host führt die Liste der Routen im Repository der Stacks, mit ihrem Verlauf in Git, und schreibt je Route eine Datei für den Proxy, Traefik oder Caddy, je nachdem, welches Rezept installiert ist. Traefik liest die Datei selbst. Bei Caddy führt Qatlas Host `caddy reload` in dessen Container aus, damit Caddy die Dateien ohne Unterbrechung der Verbindungen neu liest. Beide Proxys bedienen dieselben Routen. Deine Compose-Dateien ändert Qatlas Host nie.

Die Liste zeigt jede Route mit Domain, Ziel (ein Dienst eines Stacks mit seinem Port) und Zertifikat: Let's Encrypt, oder eines, das der Proxy selbst erzeugt, für einen Host ohne öffentlichen Namen, vor dem Browser warnen.

- {new} legt eine Route an. Du gibst Domain, Stack, seinen Dienst, den Port, auf dem der Dienst in seinem Container lauscht, und das Zertifikat an. Let's Encrypt braucht eine Domain, die auf diesen Host zeigt, und einen erreichbaren Port 80.
- {delete} entfernt die markierte Route und die Datei, die Qatlas Host für sie geschrieben hat.

Jede Änderung fragt vorher, zeigt den genauen Befehl `sudo qhost host apply` und lässt sich unter Host > Änderungen rückgängig machen. Eine Route auf einen Stack gibt dem Dienst dieses Stacks ein eigenes Netz mit dem Proxy, und der Proxy tritt nur den Netzen der Stacks bei, zu denen eine Route oder aktive Labels führen, damit sich Apps nicht über ihn erreichen. Der Proxy erreicht den Dienst als `<dienst>.<stack>.qhost`. Der Beitritt wirkt erst beim nächsten Rollout des Stacks und des Proxys, nicht sofort.

Dieselbe Liste zeigt die Routen aus Labels, die Compose-Dateien von Stacks und laufende Container tragen: die Traefik-Labels (`traefik.enable` und die Regel jedes Routers), Caddy-Labels für Sites und laufende Caddy-Container, die Qatlas Host nicht eingerichtet hat. Qatlas Host zeigt sie nur an und ändert sie nie, und ein vorhandenes Traefik oder Caddy wird nicht ersetzt. Die Spalte **Stand** sagt, was Traefik aus ihnen macht:

- **aktiv**: Traefik schickt die Anfragen an den Container. Ob die App antwortet, sagt das nicht.
- **nicht aktiv**: Traefik tut das nicht, aus den Gründen, die bei der markierten Zeile stehen.
- **nicht prüfbar**: Qatlas Host kann es nicht sagen, aus den Gründen, die bei der markierten Zeile stehen.

Eine Route von Qatlas Host steht als **ersetzt** da, wenn aktive Labels ihre Domain bedienen: Sie wirkt nicht und lässt sich mit {delete} entfernen. Sie steht als **blockiert** da, wenn Labels, die nicht wirken, die Domain belegen: Berichtige oder entferne diese Labels. Unter der Liste steht bei der markierten Zeile, wo die Labels gefunden wurden und warum sie ihren Stand haben.

Wirken Labels am Traefik von Qatlas Host nicht, öffnet {enter} auf der Zeile das Formular einer Route in Qatlas Host, vorbelegt mit Domain, Stack, Dienst und, falls bekannt, Port. Vor dem Anlegen einer Route für eine Domain, die Labels bedienen oder belegen, sagt die Rückfrage das. Vor einem vorgeschlagenen Wechsel von Traefik zu Caddy nennt die Rückfrage die Domains, zu denen nur Labels führen, weil Caddy keine Labels liest.

Der Traefik des Rezepts liest diese Traefik-Labels auch selbst, wenn seine Einstellung **Stack-Labels lesen** an ist: Ein Dienst mit `traefik.enable=true` und einer Regel ist dann ab dem nächsten Ausrollen seines Stacks ohne Route hier erreichbar. Nennen eine Route und die Labels dieselbe Domain, gewinnen die Labels in der Compose-Datei, und ohne sie übernimmt wieder die Route. Caddy liest keine Labels.

{reload} liest die Seite neu. Dieselben Listen stehen in `qhost route list`.

Details: `qhost route --help`, `qhost stack network --help`.
