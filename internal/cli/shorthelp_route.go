package cli

// routeShortHelp is the short form of 'qhost route' and its commands.
var routeShortHelp = map[string]string{
	"route": `route manages the routes from a domain to an app, through the reverse proxy Traefik that qhost runs as a stack.

- The routes are a list in the stacks repository with its history in Git; qhost writes one file for Traefik per route from it.
- A route to a stack gives that stack's service a network of its own with the proxy. The proxy joins only those networks, so apps cannot reach each other through it.
- Your compose files are never changed.

Example:
  qhost route list`,

	"route list": `list prints each route: the domain, the certificate (acme or internal), and the target, a service of a stack with its port, or a port on the host.

- It reads the list and changes nothing; it needs no sudo for an administrator of the group qhost.

Example:
  qhost route list --output json`,

	"route add": `add runs the action route.add of host apply as root: it adds the route to the list, writes the file for Traefik and lets the deploy service commit both.

- Targets: stack <stack> <service> <port>, or host <port>. --cert acme (default, Let's Encrypt) or internal (made by the proxy).
- A stack target makes the service join the network qhost-proxy-<stack> with the proxy. That takes effect at the next rollout of the stack ('qhost stack deploy <stack>') and of the proxy.
- The proxy reaches the service as <service>.<stack>.qhost, so equal service names in two stacks stay apart.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- sudo qhost host undo <journal-id> takes the change back.

Example:
  sudo qhost route add app.example.org stack shop web 8080 --confirm`,

	"route remove": `remove runs the action route.remove of host apply as root: it removes the route and its file for Traefik.

- When it was the last route to a stack, the proxy leaves the network of that stack at its next rollout. The app and its network stay.
- Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- sudo qhost host undo <journal-id> takes the change back.

Example:
  sudo qhost route remove app.example.org --confirm`,
}
