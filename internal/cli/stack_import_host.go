package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/routefound"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
	"github.com/castrowithcee/qatlas-host/internal/stackimport"
)

// importDNSLimit bounds all DNS lookups of a preview together, so that a host without a network shows it soon.
var importDNSLimit = 5 * time.Second

// importFirewallHost is the firewall the preview of an import asks about; tests replace it.
var importFirewallHost = hostchange.DefaultFirewallHost

// importFacts reads what this host says to the routes and ports of the archive. service says that the deploy service
// answers and can be asked for the labels. What could not be read is in the facts or a note.
func importFacts(ctx context.Context, p stackimport.Preview, service bool) (h stackimport.Host, notes []string) {
	var containers []firewall.Container
	if service {
		containers, _ = firewallContainers(ctx)
	}
	h.Listening, h.Unprivileged = firewall.Published(firewallEnv().FS, containers), unprivilegedPort()
	if len(p.Routes) > 0 {
		notes = importRouteFacts(ctx, &h, service)
	}
	if len(p.Ports) > 0 {
		fw := importFirewallHost()
		h.Firewall = fw.Leads(ctx)
		h.Open, h.OpenErr = importOpenPorts(ctx, fw)
	}
	return h, notes
}

// importSetup tells what the import does with the routes and ports of the archive, as the host is when it is called.
func importSetup(archive stackimport.Preview) func(context.Context) []hostchange.StackImportSetup {
	return func(ctx context.Context) []hostchange.StackImportSetup {
		facts, _ := importFacts(ctx, archive, true)
		return archive.AddHost(facts).Setup()
	}
}

func importRouteFacts(ctx context.Context, h *stackimport.Host, service bool) (notes []string) {
	data, err := routes.ReadFile(routeListFile())
	if err == nil {
		h.Routes, err = routes.Decode(data)
	}
	h.RoutesErr, h.Proxy = err, hostchange.ProxyInstalled()
	if !service {
		return nil
	}
	found := routefound.Collect(ctx, importFoundSource(ctx))
	for _, n := range found.Notes {
		notes = append(notes, "labels that lead a domain elsewhere may be missed: "+n)
	}
	for _, f := range found.Found {
		if f.Unnamed() {
			notes = append(notes, "the container "+f.Container+" is a Caddy that qhost did not set up, and the domains of its Caddyfile are not known")
		}
	}
	h.Found = found.Found
	return notes
}

// importOpenPorts reads the firewall itself as root, else the list of it that every user may read.
func importOpenPorts(ctx context.Context, fw hostchange.FirewallHost) ([]hostfirewall.OpenPort, error) {
	if fw.Env.Root() {
		return fw.OpenPorts(ctx)
	}
	l, err := hostfirewall.ReadPortsList(firewallPortsFile)
	if err == nil && !l.Exists {
		err = errors.New("qhost has no list of them yet")
	}
	return l.Ports, err
}

// importDNS looks up the domains whose certificate needs a DNS record that points here. The lookup of a name that does
// not answer takes the time of those behind it, which then count as failed, too.
func importDNS(ctx context.Context, p stackimport.Preview) []netshow.NameCheck {
	ctx, cancel := context.WithTimeout(ctx, importDNSLimit)
	defer cancel()
	var out []netshow.NameCheck
	src := netSources()
	for _, r := range p.Routes {
		if !r.LooksUpDNS() {
			continue
		}
		n, err := src.CheckName(ctx, r.Domain)
		if err != nil {
			n = netshow.NameCheck{Name: r.Domain, State: netshow.DNSFailed}
		}
		out = append(out, n)
	}
	return out
}

// foundOnHost is serviceFoundSource for a host whose deploy services may have no stack folder yet.
type foundOnHost struct{ serviceFoundSource }

func importFoundSource(ctx context.Context) routefound.Source {
	c := &cobra.Command{}
	c.SetContext(ctx)
	c.SetErr(io.Discard)
	return foundOnHost{serviceFoundSource{c, &notRunning{}}}
}

func (foundOnHost) Stacks(ctx context.Context) ([]control.StacksResult, error) {
	targets, err := folders.engineTargets()
	if err != nil {
		return nil, err
	}
	var out []control.StacksResult
	for _, r := range askEach[control.StacksResult](ctx, client.CallTimeout, targets, control.StacksListCommand, nil) {
		switch {
		case answered(r.err, control.CodeNoRepo):
		case r.err != nil:
			return nil, fmt.Errorf("%s: %w", r.target.id(), r.err)
		default:
			out = append(out, r.value)
		}
	}
	return out, nil
}

// importSetupField is what became of the routes and ports, in the report of an import.
func importSetupField(f output.Format, done []hostchange.StackImportSetup) output.Field {
	if structuredFormat(f) {
		return output.Field{Name: "setup", Value: structured(f, done)}
	}
	var lines []string
	for _, s := range done {
		lines = append(lines, s.Kind+" "+s.Name+" "+s.Result)
	}
	return output.Field{Name: "setup", Value: listValueSep(f, lines, "; ")}
}
