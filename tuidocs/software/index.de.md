---
title: Software
keywords: [Software, Rezept, Routen, Reverse Proxy, Traefik, Domain]
---
# Software

Der Hauptpunkt für die Werkzeuge, die Qatlas Host selbst einrichtet. Er hat zwei Seiten, unter dem Hauptpunkt in der Seitenleiste:

- **Rezepte:** die Werkzeuge, die Qatlas Host aus einem Rezept installieren und einrichten kann, mit ihrem Stand auf diesem Host.
- **Routen:** welche Domain über den Reverse Proxy zu welcher App führt, und die Traefik- und Caddy-Labels und Caddy-Container, die Stacks und der Host schon tragen.

Alles hier liest ohne sudo. Jede Änderung fragt vorher mit den genauen Befehlen und läuft über `sudo qhost host apply`, Host > Änderungen kann sie also rückgängig machen.

Details: `qhost help software-recipes`, `qhost help host-tui`.
