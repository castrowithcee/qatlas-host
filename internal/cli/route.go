package cli

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// routeListFile is the list of routes. Production code never changes it; tests point it at a temporary folder.
var routeListFile = func() string { return filepath.Join(recipe.StackRoot, routes.ListRel) }

func init() {
	tools.Register("route.list", func(context.Context, json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		r, err := routeList()
		return encodeResult(r, err)
	})
}

const routeNote = "A route sends the requests for a domain over HTTPS to one app, through the reverse proxy that qhost runs as a stack, Traefik or Caddy, whichever recipe is installed.\n" +
	"The routes are a list in the stacks repository, with its history in Git, and qhost writes one file for the proxy per route\n" +
	"from it. A route to a stack gives that stack's service a network of its own with the proxy, and the proxy joins only the\n" +
	"networks of the stacks a route leads to, so apps cannot reach each other through it. Your compose files are never changed."

func newRouteCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "route",
		Short:             "List, add and remove the routes from a domain to an app",
		Long:              "route manages the routes of the reverse proxy. Run 'qhost route <command> --help' for one command.\n\n" + routeNote,
		PersistentPreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(newRouteListCommand(program, state), newRouteAddCommand(program, secrets), newRouteRemoveCommand(program, secrets))
	return cmd
}

func newRouteListCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the routes from a domain to an app (reads only)",
		Long: "list prints each route: the domain, the certificate (acme from Let's Encrypt, or internal made by the proxy itself), and\n" +
			"the target, a service of a stack with its port, or a port on the host. It reads the list in the stacks repository and\n" +
			"changes nothing. In the table it also lists the Traefik labels (traefik.enable and the rule of each router) and Caddy site\n" +
			"labels that compose files of stacks and running containers already carry, and running Caddy containers that qhost did not\n" +
			"set up (with the Caddyfile they read, as far as the container shows it), as found labels: qhost only shows them and never\n" +
			"replaces or changes them. The Traefik of the recipe reads Traefik labels where its setting stack-labels is on, and a rule in\n" +
			"them goes before a route for the same domain (qhost help software-recipes). It needs no sudo for an administrator of the group qhost.\n\n" + routeNote,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			r, err := routeList()
			if err != nil {
				return err
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), r); err != nil {
				return err
			}
			return printFoundRoutes(c, state, program.Format())
		},
	}
}

func routeList() (output.Collection, error) {
	data, err := routes.ReadFile(routeListFile())
	if err != nil {
		return output.Collection{}, hostError("route list", err)
	}
	l, err := routes.Decode(data)
	if err != nil {
		return output.Collection{}, hostError("route list", err)
	}
	out := output.Collection{Columns: []string{"domain", "cert", "kind", "stack", "service", "port"}}
	for _, r := range l.Routes {
		out.Rows = append(out.Rows, output.Row{"domain": r.Domain, "cert": r.Cert, "kind": r.Target.Kind,
			"stack": r.Target.Stack, "service": r.Target.Service, "port": r.Target.Port})
	}
	return out, nil
}

func newRouteAddCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var cert string
	cmd := &cobra.Command{
		Use:   "add <domain> stack <stack> <service> <port> | add <domain> host <port>",
		Short: "Add a route from a domain to a service of a stack or to a port on the host (needs root)",
		Long: "add runs the action route.add of 'qhost host apply' as root: it adds the route to the list, writes the file for the proxy\n" +
			"in the folder of the proxy stack (dynamic/ for Traefik, routes/ for Caddy) and lets the deploy service commit both. Traefik\n" +
			"reads the file by itself; for Caddy, qhost runs 'caddy reload' in its container, so Caddy reads the files again.\n" +
			"The domain is plain ASCII (an international name in its punycode form), no wildcard. --cert acme (the default) gets a\n" +
			"certificate from Let's Encrypt, which needs the domain to point at this host and port 80 to be reachable; internal\n" +
			"makes the proxy issue one itself, for a host without a public name.\n" +
			"A target on a stack makes the service join the network qhost-proxy-<stack> with the proxy, as 'qhost stack network join'\n" +
			"does. That, and the proxy's join, take effect at the next rollout of the stack ('qhost stack deploy <stack>') and of the\n" +
			"proxy. A stack whose compose files join that network themselves is refused with what to add. The proxy reaches the\n" +
			"service as <service>.<stack>.qhost, so equal service names in two stacks stay apart. A target on the host is reached on\n" +
			"the gateway of the proxy network (10.213.42.1): qhost opens the port in ufw or firewalld for that network only, with\n" +
			"the reason \"reverse proxy route to <domain>\", and refuses when neither is on or the host uses that range already. It\n" +
			"first shows the sentence and the exact commands on standard error; without --confirm it stops there with exit code 2.\n" +
			"'qhost host undo' takes the change back.\n\n" + routeNote,
		Args:    cobra.MinimumNArgs(3),
		Example: "  sudo qhost route add app.example.org stack shop web 8080 --confirm\n  sudo qhost route add admin.example.org host 9000 --confirm",
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("route add"); err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			action := append([]string{hostchange.ActionRouteAdd, args[0], cert}, args[1:]...)
			return applyChange(c, program, secrets, action, 0, unconfirmed)
		},
	}
	cmd.Flags().StringVar(&cert, "cert", routes.CertACME, "certificate: acme (Let's Encrypt) or internal (made by the proxy)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newRouteRemoveCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "remove <domain>",
		Short: "Remove the route of a domain (needs root)",
		Long: "remove runs the action route.remove of 'qhost host apply' as root: it removes the route from the list and the file for\n" +
			"proxy that qhost wrote for it, and lets the deploy service commit both. When it was the last route to a port on the\n" +
			"host, the firewall rule for the proxy network is deleted. When it was the last route to a stack, the\n" +
			"proxy leaves the network of that stack at its next rollout. The app and its network stay. It first shows the sentence\n" +
			"and the exact commands on standard error; without --confirm it stops there with exit code 2. 'qhost host undo' takes\n" +
			"the change back.\n\n" + routeNote,
		Args:    exactlyOne("domain"),
		Example: "  sudo qhost route remove app.example.org --confirm",
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("route remove"); err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChange(c, program, secrets, []string{hostchange.ActionRouteRemove, args[0]}, 0, unconfirmed)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
