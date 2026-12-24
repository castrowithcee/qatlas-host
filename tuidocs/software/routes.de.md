---
title: Routen
keywords: [Routen, Domain, Reverse Proxy, Traefik, Caddy, Zertifikat, Let's Encrypt, Labels, Netz, Rollout]
---
# Routen

Eine Route schickt die Anfragen für eine Domain über HTTPS an genau eine App. qhost führt die Liste der Routen im Repository der Stacks, mit ihrem Verlauf in Git, und schreibt je Route eine Datei für den Proxy, Traefik oder Caddy, je nachdem, welches Rezept installiert ist. Traefik liest die Datei selbst. Bei Caddy führt qhost `caddy reload` in dessen Container aus, damit Caddy die Dateien ohne Unterbrechung der Verbindungen neu liest. Beide Proxys bedienen dieselben Routen. Deine Compose-Dateien ändert qhost nie.

Die Liste zeigt jede Route mit Domain, Ziel (ein Dienst eines Stacks mit seinem Port) und Zertifikat: Let's Encrypt, oder eines, das der Proxy selbst erzeugt, für einen Host ohne öffentlichen Namen, vor dem Browser warnen.

- {new} legt eine Route an. Du gibst Domain, Stack, seinen Dienst, den Port, auf dem der Dienst in seinem Container lauscht, und das Zertifikat an. Let's Encrypt braucht eine Domain, die auf diesen Host zeigt, und einen erreichbaren Port 80.
- {delete} entfernt die markierte Route und die Datei, die qhost für sie geschrieben hat.

Jede Änderung fragt vorher, zeigt den genauen Befehl `sudo qhost host apply` und lässt sich unter Host > Änderungen rückgängig machen. Eine Route auf einen Stack gibt dem Dienst dieses Stacks ein eigenes Netz mit dem Proxy, und der Proxy tritt nur den Netzen der Stacks bei, zu denen eine Route oder aktive Labels führen, damit sich Apps nicht über ihn erreichen. Der Proxy erreicht den Dienst als `<dienst>.<stack>.qhost`. Der Beitritt wirkt erst beim nächsten Rollout des Stacks und des Proxys, nicht sofort.

Unter der Liste zeigt **Gefundene Labels** die Traefik-Labels (`traefik.enable` und die Regel jedes Routers) und Caddy-Labels für Sites, die Compose-Dateien von Stacks und laufende Container schon tragen, dazu laufende Caddy-Container, die qhost nicht eingerichtet hat, mit dem Caddyfile, das sie lesen, soweit der Container es zeigt, und wo sie gefunden wurden. qhost zeigt sie nur an: Es ersetzt oder ändert sie nie, und ein vorhandenes Traefik oder Caddy wird nicht ersetzt.

Der Traefik des Rezepts liest diese Traefik-Labels auch selbst, wenn seine Einstellung **Stack-Labels lesen** an ist: Ein Dienst mit `traefik.enable=true` und einer Regel ist dann ab dem nächsten Ausrollen seines Stacks ohne Route hier erreichbar. Nennen eine Route und die Labels dieselbe Domain, gewinnen die Labels in der Compose-Datei, und ohne sie übernimmt wieder die Route. Caddy liest keine Labels.

{reload} liest die Seite neu. Dieselben Listen stehen in `qhost route list`.

Details: `qhost route --help`, `qhost stack network --help`.
