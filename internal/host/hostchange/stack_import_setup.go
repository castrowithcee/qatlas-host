package hostchange

import (
	"context"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// The kinds of a StackImportSetup, and what became of it. SetupPending is a route that is in the list but does not reach
// the stack before the next rollout.
const (
	SetupRoute = "route"
	SetupPort  = "port"

	SetupDone    = "set-up"
	SetupThere   = "there"
	SetupPending = "pending"
	SetupNot     = "not-set-up"
)

// StackImportSetup is a route or a port of the old host and what became of it. Reason says why, or what is still to come,
// and Command is how a person sets up what is not.
type StackImportSetup struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Result  string `json:"result"`
	Reason  string `json:"reason,omitempty"`
	Command string `json:"command,omitempty"`
	// Action is the action with its arguments that sets it up, empty when the import leaves it as it is.
	Action []string `json:"-"`
}

type importSetupKey struct{}

// WithStackImportSetup has an import of a run with this context leave in to what became of the routes and ports.
func WithStackImportSetup(ctx context.Context, to *[]StackImportSetup) context.Context {
	return context.WithValue(ctx, importSetupKey{}, to)
}

// setUp adds the routes and opens the ports, each as a change of its own in the journal. The import stands whatever happens here, also after an interrupt.
func (x *importRun) setUp(ctx context.Context) {
	if x.parts.Setup == nil {
		return
	}
	x.say("Setting up the routes and ports ...")
	// An interrupt ends the work between two changes: a change that began also ends, or is taken back.
	work := context.WithoutCancel(ctx)
	list := x.parts.Setup(work)
	x.changes(ctx, work, list, SetupRoute)
	x.changes(ctx, work, list, SetupPort)
	left := false
	for _, s := range list {
		left = left || s.Result == SetupNot || s.Result == SetupPending
		x.say(setupText(s))
	}
	if left {
		x.say("The import of " + x.parts.Stack + " stands; only what is named above is not set up.")
	}
	if to, ok := ctx.Value(importSetupKey{}).(*[]StackImportSetup); ok {
		*to = list
	}
}

func (x *importRun) say(text string) { _, _ = fmt.Fprintln(x.progress, text) }

// changes carries out the actions of one kind.
func (x *importRun) changes(ctx, work context.Context, list []StackImportSetup, kind string) {
	for i := range list {
		s := &list[i]
		if s.Kind != kind || len(s.Action) == 0 {
			continue
		}
		err := errors.New("the import was interrupted before")
		if ctx.Err() == nil {
			err = applyWithin(work, s.Action[0], s.Action[1:]...)
		}
		if err != nil {
			s.Result, s.Reason = SetupNot, err.Error()
			continue
		}
		s.Result, s.Reason, s.Command = SetupDone, "", ""
		if kind == SetupRoute {
			if s.Action[2] == routes.CertACME {
				s.Reason = "the proxy gets the certificate only once the DNS record of the domain points to this host"
			}
			x.reach(s)
		}
	}
}

// join has each service that gets a route join the network with the proxy before the first run, which then has it
// without another rollout. The import goes on without it; taking the import back removes the joins and the network
// with the stack.
func (x *importRun) join(ctx context.Context) {
	if x.parts.Setup == nil {
		return
	}
	x.joined, x.joinErr = map[string]bool{}, map[string]error{}
	for _, s := range x.parts.Setup(ctx) {
		if s.Kind != SetupRoute || len(s.Action) == 0 {
			continue
		}
		r, err := parseRoute(s.Action[1:])
		if err != nil {
			continue
		}
		if service := r.Target.Service; !x.joined[service] && x.joinErr[service] == nil {
			x.say("The service " + service + " joins the network with the proxy ...")
			if err = joinProxyNetwork(ctx, r.Target); err != nil {
				x.joinErr[service] = err
			} else {
				x.joined[service] = true
			}
		}
	}
}

// reach marks a route that stands but whose service the first run did not join to the network with the proxy.
func (x *importRun) reach(s *StackImportSetup) {
	r, err := parseRoute(s.Action[1:])
	if err == nil && x.joined[r.Target.Service] {
		return
	}
	s.Result, s.Command = SetupPending, "sudo qhost stack deploy "+x.parts.Stack
	s.Reason = "the route is in the list, but its service joins the network with the proxy only when the stack is rolled out again"
	if err == nil && x.joinErr[r.Target.Service] != nil {
		s.Reason += ", since it could not before the first run: " + x.joinErr[r.Target.Service].Error()
	}
}

func setupText(s StackImportSetup) string {
	text := s.Kind + " " + s.Name + ": " + map[string]string{SetupDone: "set up", SetupThere: "there already", SetupPending: "does not lead to the stack yet", SetupNot: "NOT set up"}[s.Result]
	if s.Reason != "" {
		text += "; " + s.Reason
	}
	if s.Command != "" {
		text += ". By hand: " + s.Command
	}
	return text
}

// ProxyInstalled tells whether a reverse proxy that qhost writes the routes for is on the host.
func ProxyInstalled() bool { return len(installedProxies()) > 0 }

// FirewallReason is the reason as firewall.open takes it, or the error why it does not.
func FirewallReason(s string) (string, error) { return checkFirewallReason(s) }

// Leads tells why qhost does not change the firewall of the host, nil when it does.
func (h FirewallHost) Leads(ctx context.Context) error {
	_, err := h.backend(ctx)
	return err
}

// OpenPorts reads, as root, the single ports the firewall that qhost leads has open for everyone.
func (h FirewallHost) OpenPorts(ctx context.Context) ([]hostfirewall.OpenPort, error) {
	if kind, err := h.backend(ctx); err != nil || kind == fwUFW {
		if err != nil {
			return nil, err
		}
		return ufwPorts{h.Env}.openPorts()
	}
	zone, err := hostfirewall.FirewalldDefaultZone(ctx, h.Env)
	if err != nil {
		return nil, err
	}
	ports, err := hostfirewall.FirewalldPorts(ctx, h.Env, zone, false)
	return hostfirewall.FirewalldOpenPorts(ports, nil), err
}
