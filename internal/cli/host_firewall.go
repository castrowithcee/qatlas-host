package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// firewallEnv is what the firewall is read from, and firewallContainers where the published ports of the containers
// come from. Tests replace both, so no real firewall, /proc or deploy service is involved.
var (
	firewallEnv = func() firewall.Env {
		e := firewall.SystemEnv()
		e.IsRoot = func() bool { return hostEnv.euid() == 0 }
		return e
	}
	firewallContainers = askFirewallContainers
)

func init() {
	tools.Register("host.firewall", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(firewallResult(ctx, output.FormatJSON), nil)
	})
}

func newHostFirewallCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "firewall",
		Short: "Show the firewall and the ports that can be reached from outside",
		Long: "Shows which firewall leads the host (ufw, firewalld, nftables, iptables, Plesk or none), whether qhost can lead it\n" +
			"or only assesses it, and the listening ports of the host and the ports Docker publishes, each with its protocol,\n" +
			"address, origin, whether the firewall lets it through and, for a port that the firewall opens, the reason given when it was\n" +
			"opened (the comment of the ufw rule, or with firewalld or another firewall the reason kept in /etc/qhost/port-reasons.json). The rules of the firewall can be read only as root;\n" +
			"without root the report says so and shows what can be seen without them. Where nftables, iptables or Plesk leads the\n" +
			"firewall, as root it also shows under takeover each of its rules next to the ufw rules it becomes, the rules that\n" +
			"cannot be taken over with the reason, and the arguments of firewall.takeover-setup (see qhost help host-admin). It changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), firewallResult(c.Context(), program.Format()))
		},
	}
}

// firewallReport reads the firewall with the containers of the deploy services, as 'host firewall' and the
// security assessment show it.
func firewallReport(ctx context.Context) firewall.Report {
	containers, notes := firewallContainers(ctx)
	r := firewall.Read(ctx, firewallEnv(), containers)
	r.AddNotes(notes...)
	return r
}

func firewallResult(ctx context.Context, f output.Format) output.Object {
	r := firewallReport(ctx)
	ports := any(r.Ports)
	if f != output.FormatJSON {
		ports = firewallPortsText(r.Ports)
	}
	fields := []output.Field{
		{Name: "kind", Value: string(r.Kind)},
		{Name: "control", Value: string(r.Control)},
		{Name: "active", Value: r.Active},
		{Name: "rules", Value: string(r.Rules)},
		{Name: "docker_backend", Value: r.DockerBackend},
		{Name: "notes", Value: listValueSep(f, r.Notes, "\n")},
		{Name: "ports", Value: ports},
	}
	if t, ok := firewallTakeover(ctx, r); ok {
		fields = append(fields, output.Field{Name: "takeover", Value: takeoverValue(f, t)})
	}
	if f == output.FormatJSON {
		// The same notes with a fixed code each, for an interface that shows them in its own language.
		fields = append(fields, output.Field{Name: "note_items", Value: r.Items})
	}
	return output.Object{Fields: fields}
}

// firewallTakeover reads, as root, how the firewall that another tool leads would be taken over into ufw.
func firewallTakeover(ctx context.Context, r firewall.Report) (hostfirewall.Takeover, bool) {
	if r.Rules != firewall.RulesRead || (r.Kind != firewall.KindNftables && r.Kind != firewall.KindIptables && r.Kind != firewall.KindPlesk) {
		return hostfirewall.Takeover{}, false
	}
	return firewall.ReadTakeover(ctx, firewallEnv(), ""), true
}

// takeoverView is the takeover as JSON: whether it can go ahead and, then, the arguments of its first step.
type takeoverView struct {
	hostfirewall.Takeover
	Ready     bool     `json:"ready"`
	SetupArgs []string `json:"setup_args,omitempty"`
}

func takeoverValue(f output.Format, t hostfirewall.Takeover) any {
	v := takeoverView{Takeover: t, Ready: t.Ready()}
	if v.Ready {
		v.SetupArgs = t.SetupArgs()
	}
	if f == output.FormatJSON {
		return v
	}
	lines := make([]string, 0, len(t.Rules)+len(t.Problems)+1)
	for _, r := range t.Rules {
		what := "ufw " + strings.Join(r.UFW, ", ufw ")
		switch {
		case r.Unclear != "":
			what = "cannot be taken over: " + r.Unclear
		case r.Note != "":
			what = r.Note
		}
		lines = append(lines, fmt.Sprintf("%s (%s) %s  ->  %s", r.Place, r.Family, r.Existing, what))
	}
	for _, p := range t.Problems {
		lines = append(lines, "cannot be taken over: "+p)
	}
	if v.Ready {
		lines = append(lines, "step 1: sudo qhost host apply "+hostchange.ActionFirewallTakeoverSetup+" "+strings.Join(v.SetupArgs, " "))
	} else {
		lines = append(lines, "qhost does not take this firewall over, because it would have to guess")
	}
	return strings.Join(lines, "\n")
}

func firewallPortsText(ports []firewall.Port) string {
	if len(ports) == 0 {
		return "none"
	}
	lines := make([]string, len(ports))
	for i, p := range ports {
		origin := p.Service
		switch {
		case p.Origin == firewall.OriginContainer:
			origin = "container " + p.Container + " (" + p.Engine + ")"
		case p.Origin == firewall.OriginFirewall:
			origin = "open in the firewall, nothing listens"
		case origin == "":
			origin = "host, " + p.User
		default:
			origin = "host, " + origin + " (" + p.User + ")"
		}
		lines[i] = fmt.Sprintf("%d/%s %s  %s  %s", p.Port, p.Protocol, p.Address, origin, p.Reach)
		if p.Reason != "" {
			lines[i] += "  reason: " + p.Reason
		}
	}
	return strings.Join(lines, "\n")
}

// askFirewallContainers asks the deploy service of every engine for its running containers and their ports. What
// could not be asked is a note, never a failure: the report still shows the ports the host listens on.
func askFirewallContainers(ctx context.Context) ([]firewall.Container, []firewall.Note) {
	targets, err := folders.engineTargets()
	if err != nil {
		return nil, []firewall.Note{{Code: firewall.NoteNoServices, Args: []string{err.Error()}}}
	}
	if len(targets) == 0 {
		return nil, []firewall.Note{{Code: firewall.NoteNoDeploy}}
	}
	var out []firewall.Container
	var notes []firewall.Note
	for _, r := range askEach[control.ContainerListResult](ctx, client.CallTimeout, targets, control.ContainerListCommand, control.ContainerListArgs{}) {
		if r.err != nil {
			notes = append(notes, firewall.Note{Code: firewall.NoteEngineFailed, Args: []string{r.target.id(), briefReason(r.err)}})
			continue
		}
		for _, g := range r.value.Groups {
			for _, s := range g.Containers {
				if s.State == control.ContainerStopped {
					continue
				}
				var d control.ContainerDetail
				if err := callFor(ctx, client.CallTimeout, r.target.endpoint(), control.ContainerGetCommand, control.ContainerGetArgs{Name: s.Name}, &d); err != nil {
					notes = append(notes, firewall.Note{Code: firewall.NotePortsFailed, Args: []string{s.Name, briefReason(err)}})
					continue
				}
				out = append(out, firewall.Container{Engine: r.target.id(), Name: s.Name, Ports: d.Ports})
			}
		}
	}
	return out, append(notes, firewall.Note{Code: firewall.NoteBareEngines})
}
