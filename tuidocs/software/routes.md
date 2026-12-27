---
title: Routes
order: 14
keywords: [routes, domain, reverse proxy, traefik, caddy, certificate, lets encrypt, labels, network, rollout]
screens: ["software/routes", "title:title.route"]
---
# Routes

A route sends the requests for a domain over HTTPS to one app. Qatlas Host keeps the list of routes in the stacks repository, with its history in Git, and writes one file per route for the proxy, Traefik or Caddy, whichever recipe is installed. Traefik reads the file by itself; for Caddy, Qatlas Host runs `caddy reload` in its container, which makes Caddy read the files again without dropping connections. Both proxies serve the same routes. Your compose files are never changed.

The list shows each route with its domain, where it goes (a service of a stack with its port) and its certificate: Let's Encrypt, or one the proxy makes itself for a host without a public name, which browsers warn about.

- {new} adds a route. You enter the domain, the stack, its service, the port the service listens on inside its container, and the certificate. Let's Encrypt needs the domain to point at this host and port 80 to be reachable.
- {delete} removes the marked route and the file Qatlas Host wrote for it.

Each change asks first, shows the exact `sudo qhost host apply` command and can be undone on Host > Changes. A route to a stack gives that stack's service a network of its own with the proxy, and the proxy joins only the networks of the stacks that a route or active labels lead to, so apps cannot reach each other through it. The proxy reaches the service as `<service>.<stack>.qhost`. The join takes effect at the next rollout of the stack and of the proxy, not at once.

The same list shows the routes from labels that compose files of stacks and running containers carry: the Traefik labels (`traefik.enable` and the rule of each router), Caddy site labels, and running Caddy containers that Qatlas Host did not set up. Qatlas Host only shows them and never changes them, and an existing Traefik or Caddy is not replaced. The column **State** says what Traefik makes of them:

- **active**: Traefik sends the requests to the container. It does not say that the app answers.
- **not active**: Traefik does not, for the reasons shown for the marked row.
- **cannot check**: Qatlas Host cannot tell, for the reasons shown for the marked row.

A route of Qatlas Host shows **replaced** when active labels serve its domain: it has no effect and can be removed with {delete}. It shows **blocked** when labels that do not work take the domain: correct or remove those labels. Below the list, the marked row says where the labels were found and why it has its state.

Where labels do not work at the Traefik of Qatlas Host, {enter} on the row opens the form of a route in Qatlas Host, filled in with the domain, the stack, the service and, where known, the port. Before a route is added for a domain that labels serve or take, the question says so. Before a proposed switch from Traefik to Caddy, the question names the domains that only labels lead to, because Caddy reads no labels.

The Traefik of the recipe also reads these Traefik labels when its setting **Read stack labels** is on: a service with `traefik.enable=true` and a rule is then reachable without a route here, from the next rollout of its stack on. If a route and the labels name the same domain, the labels in the compose file win, and without them the route takes over again. Caddy reads no labels.

{reload} reads the page again. The same lists are in `qhost route list`.

Details: `qhost route --help`, `qhost stack network --help`.
