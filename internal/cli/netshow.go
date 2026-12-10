package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// netSources is where 'network show' reads from. Tests replace it, so no real host, DNS or service is involved.
var netSources = netshow.System

func init() {
	tools.Register("network.show", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(netShowResult(ctx, output.FormatJSON))
	})
}

func newNetShowCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	cmd := &cobra.Command{
		Use:               "network",
		Short:             "Show the interfaces, addresses and domains of this host and check them",
		Long:              "network shows and checks; it never changes the network configuration and sets no DNS record. See 'qhost help network-show'.",
		PersistentPreRunE: func(*cobra.Command, []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	domain := &cobra.Command{Use: "domain", Short: "Add or remove a domain that qhost checks by hand",
		Long: "domain keeps the list of domains that 'network show' checks by hand, besides the domains of the routes. See 'qhost help network-show'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() }}
	domain.AddCommand(newNetDomainCommand(program, secrets, true), newNetDomainCommand(program, secrets, false))
	cmd.AddCommand(newNetShowSubcommand(program), domain, newNetPublicCommand(program, secrets))
	return cmd
}

func newNetShowSubcommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show interfaces, addresses, routes, the public address and the check of each domain",
		Long: "Shows the interfaces with their IPv4 and IPv6 addresses, the routes, the public address and, for each domain, whether its\n" +
			"A and AAAA records point to this host and until when its certificate is valid. The domains are those of the routes of\n" +
			"the reverse proxy and those added by hand with 'network domain add'. Deviations are listed as notes.\n" +
			"It reads without root and changes nothing. What it asks outside: the DNS for each domain (through the resolver of this\n" +
			"host), a TLS connection to port 443 of this host for each domain, and, only when 'network public on' was run, the service\n" +
			"for the public address (" + netshow.DefaultPublicURL + " unless another was chosen), which learns the address of this host.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			r, err := netShowResult(c.Context(), program.Format())
			if err != nil {
				return hostError("network show", err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), r)
		},
	}
}

func newNetDomainCommand(program *cobracli.Program, secrets *redact.Redactor, add bool) *cobra.Command {
	var gate *cobracli.Gate
	use, action, short := "remove <domain>", hostchange.ActionNetworkDomainRemove, "Stop checking a domain that was added by hand (needs root)"
	if add {
		use, action, short = "add <domain>", hostchange.ActionNetworkDomainAdd, "Check a domain by hand as well as those of the routes (needs root)"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long: "Runs the action " + action + " as root: it changes the list of domains in " + netshow.StatePath + ". The domain is only looked up in the DNS\n" +
			"and asked for its certificate; no DNS record and no network setting is changed. Without --confirm it shows the sentence and\n" +
			"the command and exits with code 2. 'sudo qhost host undo' takes the change back.",
		Args:    exactlyOne("domain"),
		Example: "  sudo qhost network domain " + use[:strings.Index(use, " ")] + " blog.example.org --confirm",
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("network domain"); err != nil {
				return err
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			return applyChange(c, program, secrets, []string{action, args[0]}, 0, unconfirmed)
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newNetPublicCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var service string
	cmd := &cobra.Command{
		Use:   "public <on|off> [--service <https-address>]",
		Short: "Turn the lookup of the public address on or off (needs root)",
		Long: "Runs the action " + hostchange.ActionNetworkPublic + " as root. It is off until you turn it on, because it is a request to a service outside\n" +
			"this host: each time the network is read, qhost asks the service for the address it sees, which tells that service the\n" +
			"address of this host and that a program there asked. The default service is " + netshow.DefaultPublicURL + " (plain text, no account);\n" +
			"--service chooses another https address that answers the address as plain text and is kept until changed. 'off' stops the\n" +
			"requests. Setting is written to " + netshow.StatePath + ". Without --confirm it shows the sentence and exits with code 2.",
		Args:    cobra.ExactArgs(1),
		Example: "  sudo qhost network public on --confirm",
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("network public"); err != nil {
				return err
			}
			if args[0] != "on" && args[0] != "off" {
				return usageFailure("public takes on or off", "Run 'qhost network public on' or 'qhost network public off'.")
			}
			unconfirmed := gate.Run(cobracli.Request{Changes: true}, func() error { return nil })
			action := []string{hostchange.ActionNetworkPublic, args[0]}
			if service != "" {
				action = append(action, service)
			}
			return applyChange(c, program, secrets, action, 0, unconfirmed)
		},
	}
	cmd.Flags().StringVar(&service, "service", "", "https address of the service that answers the public address (default "+netshow.DefaultPublicURL+")")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

// netShowTimeout bounds one read with all its checks.
const netShowTimeout = 30 * time.Second

func netShowResult(ctx context.Context, f output.Format) (output.Object, error) {
	ctx, cancel := context.WithTimeout(ctx, netShowTimeout)
	defer cancel()
	now := time.Now()
	r, err := netSources().Collect(ctx)
	if err != nil {
		return output.Object{}, err
	}
	var notes []string
	for _, d := range r.Deviations(now) {
		notes = append(notes, d.Domain+": "+netDeviationText[d.Kind])
	}
	notes = append(notes, r.Problems...)
	public := r.Public.Addr.String()
	switch {
	case !r.Public.Enabled:
		public = "not asked (the lookup is off; turn it on with 'sudo qhost network public on')"
	case r.Public.Err != "":
		public = "failed: " + r.Public.Err
	}
	fields := []output.Field{
		{Name: "public_lookup", Value: r.Public.Enabled}, {Name: "public_service", Value: r.Public.URL},
		{Name: "public_address", Value: public},
	}
	if f == output.FormatJSON {
		return output.Object{Fields: append(fields,
			output.Field{Name: "interfaces", Value: netInterfacesJSON(r)}, output.Field{Name: "routes", Value: netRoutesJSON(r)},
			output.Field{Name: "domains", Value: netDomainsJSON(r)}, output.Field{Name: "notes", Value: listValueSep(f, notes, "\n")})}, nil
	}
	return output.Object{Fields: append(fields,
		output.Field{Name: "interfaces", Value: netInterfacesText(r)}, output.Field{Name: "routes", Value: netRoutesText(r)},
		output.Field{Name: "domains", Value: netDomainsText(r)}, output.Field{Name: "notes", Value: listValueSep(f, notes, "\n")})}, nil
}

var netDeviationText = map[netshow.Kind]string{
	netshow.DevDNSElsewhere:  "the DNS record points to another host",
	netshow.DevDNSNone:       "the domain has no A or AAAA record",
	netshow.DevDNSFailed:     "the DNS lookup failed",
	netshow.DevCertExpired:   "the certificate has expired",
	netshow.DevCertSoon:      "the certificate expires within 14 days",
	netshow.DevCertOtherName: "the proxy serves a certificate that is not made for this domain",
	netshow.DevCertNone:      "this host serves no certificate for it on port 443",
}

type netInterfaceJSON struct {
	Name      string   `json:"name"`
	Up        bool     `json:"up"`
	Addresses []string `json:"addresses"`
}

type netRouteJSON struct {
	Destination string `json:"destination"`
	Gateway     string `json:"gateway,omitempty"`
	Interface   string `json:"interface"`
	Default     bool   `json:"default"`
}

type netDomainJSON struct {
	Domain      string   `json:"domain"`
	Sources     []string `json:"sources"`
	Addresses   []string `json:"addresses"`
	DNS         string   `json:"dns"`
	Certificate string   `json:"certificate"`
	Expires     string   `json:"expires,omitempty"`
}

func netStrings[T fmt.Stringer](in []T) []string {
	out := make([]string, len(in))
	for i, a := range in {
		out[i] = a.String()
	}
	return out
}

func netPrefixes(in []netip.Prefix) []string { return netStrings(in) }

func netInterfacesJSON(r netshow.Report) []netInterfaceJSON {
	out := []netInterfaceJSON{}
	for _, i := range r.Interfaces {
		out = append(out, netInterfaceJSON{i.Name, i.Up, netPrefixes(i.Addrs)})
	}
	return out
}

func netRoutesJSON(r netshow.Report) []netRouteJSON {
	out := []netRouteJSON{}
	for _, rt := range r.Routes {
		j := netRouteJSON{Destination: rt.Dest.String(), Interface: rt.Iface, Default: rt.Default}
		if rt.Gateway.IsValid() {
			j.Gateway = rt.Gateway.String()
		}
		out = append(out, j)
	}
	return out
}

func netDomainsJSON(r netshow.Report) []netDomainJSON {
	out := []netDomainJSON{}
	for _, d := range r.Domains {
		j := netDomainJSON{Domain: d.Name, Sources: d.Sources, Addresses: netStrings(d.Addrs), DNS: string(d.DNS), Certificate: string(d.Cert)}
		if !d.NotAfter.IsZero() {
			j.Expires = d.NotAfter.UTC().Format(time.RFC3339)
		}
		out = append(out, j)
	}
	return out
}

func netInterfacesText(r netshow.Report) string {
	var lines []string
	for _, i := range netInterfacesJSON(r) {
		state := "down"
		if i.Up {
			state = "up"
		}
		lines = append(lines, fmt.Sprintf("%s (%s)  %s", i.Name, state, strings.Join(i.Addresses, ", ")))
	}
	return strings.Join(lines, "\n")
}

func netRoutesText(r netshow.Report) string {
	var lines []string
	for _, rt := range netRoutesJSON(r) {
		line := rt.Destination + " on " + rt.Interface
		if rt.Gateway != "" {
			line += " via " + rt.Gateway
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func netDomainsText(r netshow.Report) string {
	var lines []string
	for _, d := range netDomainsJSON(r) {
		line := fmt.Sprintf("%s  [%s]  DNS %s %s  certificate %s", d.Domain, strings.Join(d.Sources, "+"), d.DNS, strings.Join(d.Addresses, ","), d.Certificate)
		if d.Expires != "" {
			line += " until " + d.Expires
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
