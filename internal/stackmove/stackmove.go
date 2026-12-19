// Package stackmove adds to the answer of stack.move-check what only the host can read: the routes of the reverse
// proxy, the firewall ports with their reasons and the webhooks. The command line and the terminal interface
// show the result as it is.
package stackmove

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// Host reads the host. A reader that fails leaves its part unknown, and Add says so in the result.
type Host struct {
	Routes   func() (routes.List, error)
	Firewall func() (hostfirewall.PortsList, error)
	// Hooks returns the webhooks of the receiver, none when it is not set up.
	Hooks func() ([]hookservice.Hook, error)
}

// System reads the real host; hooks is how the caller reads the receiver.
func System(hooks func() ([]hookservice.Hook, error)) Host {
	return Host{
		Routes: func() (routes.List, error) {
			data, err := routes.ReadFile(filepath.Join(recipe.StackRoot, routes.ListRel))
			if err != nil {
				return routes.List{}, err
			}
			return routes.Decode(data)
		},
		Firewall: func() (hostfirewall.PortsList, error) { return hostfirewall.ReadPortsList(hostfirewall.PortsFile) },
		Hooks:    hooks,
	}
}

// Add completes res with what the host knows about the stack. It reads only.
func (h Host) Add(res control.StackMoveCheckResult) control.StackMoveCheckResult {
	unknown := func(what, reason string) {
		res.NotChecked = append(res.NotChecked, control.StackMoveUnchecked{What: what, Reason: reason})
	}
	if l, err := h.Routes(); err != nil {
		unknown("routes", "the list of routes could not be read")
	} else {
		for _, r := range l.Routes {
			if service, ok := routeService(r.Target, res); ok {
				res.Routes = append(res.Routes, control.StackMoveRoute{Domain: r.Domain, Service: service, Port: r.Target.Port, Cert: r.Cert})
			}
		}
	}
	if len(res.Ports) > 0 {
		h.ports(&res, unknown)
	}
	if hooks, err := h.Hooks(); err != nil {
		unknown("webhook", "the webhooks could not be read")
	} else if ids := hookIDs(hooks, res.Stack, res.Engine); len(ids) > 0 {
		res.Warnings = append(res.Warnings, control.StackMoveIssue{Code: control.StackMoveWebhook,
			Reason: "a webhook calls this stack; its secret address belongs to this host, and the other host needs a new one",
			Fix:    "Add a webhook for the stack on the other host with 'qhost hook add' and enter its address where the old one was called.", Items: ids})
	}
	return res
}

// routeService is the service of the stack a route leads to. The proxy reaches a stack of a rootless engine only through a
// port of the host that the stack publishes.
func routeService(t routes.Target, res control.StackMoveCheckResult) (string, bool) {
	if !strings.HasPrefix(res.Engine, "rootless:") {
		return t.Service, t.Kind == routes.KindStack && t.Stack == res.Stack
	}
	i := slices.IndexFunc(res.Ports, func(p control.StackMovePort) bool { return t.Kind == routes.KindHost && p.Port == t.Port })
	if i < 0 {
		return "", false
	}
	return res.Ports[i].Service, true
}

// ports sets Open and Reason of the published ports from the list of the firewall.
func (h Host) ports(res *control.StackMoveCheckResult, unknown func(what, reason string)) {
	l, err := h.Firewall()
	if err != nil || !l.Exists {
		unknown(control.StackMoveFirewall, "the list of firewall ports could not be read or the host has none")
		return
	}
	for i, p := range res.Ports {
		for _, o := range l.Ports {
			if o.Port == p.Port && o.Protocol == "tcp" {
				res.Ports[i].Open, res.Ports[i].Reason = true, o.Reason
			}
		}
	}
}

// hookIDs returns the ids of the hooks of the stack at the instance of its engine. A hook never shows its secret.
func hookIDs(hooks []hookservice.Hook, stack, engine string) []string {
	instance := hookservice.SystemInstance
	if user, ok := strings.CutPrefix(engine, "rootless:"); ok {
		instance = user
	}
	var ids []string
	for _, k := range hooks {
		if k.Stack == stack && k.Instance == instance {
			ids = append(ids, k.ID)
		}
	}
	return ids
}
