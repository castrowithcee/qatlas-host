package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/security/assess"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// securityEnv is what the assessment reads. Tests replace it, so no real host is involved.
var securityEnv = func() assess.Env {
	e := assess.SystemEnv(firewallReport)
	e.Host.IsRoot = func() bool { return hostEnv.euid() == 0 }
	e.Bans = func(ctx context.Context) (int, error) {
		var res control.SoftwareBansResult
		err := call(ctx, hostEndpoint(), control.HostSoftwareBansCommand, nil, &res)
		return len(res.Bans), err
	}
	e.Users = func() ([]hostadmin.User, error) { return hostEnv.reader().Users() }
	return e
}

func init() {
	tools.Register("security.assess", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		if err := hostEnv.requireAdmin(); err != nil {
			return nil, err
		}
		return encodeResult(securityResult(ctx, output.FormatJSON), nil)
	})
}

func newSecurityCommand(program *cobracli.Program) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "security",
		Short: "Assess the security of this host",
		Long: "The command assess checks the security of the host and lists what needs attention, most urgent first.\n" +
			"Only root and the administrators of the group qhost may use it. See 'qhost help security-assessment'.",
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error { return hostEnv.requireAdmin() },
		RunE:              func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "assess",
		Short: "Show the findings, the accepted findings and the score",
		Long: "Checks SSH (login with a password, login as root), the firewall (on, blocking everything that is not opened), ports without a\n" +
			"reason, container ports that Docker opens around the firewall, security updates and a needed restart, automatic updates, a tool that bans\n" +
			"attackers (fail2ban or CrowdSec), users with administrator rights and sudo without a password.\n" +
			"Each finding has an ID, an urgency (critical, important or note), a sentence on why it matters and, where qhost can fix it, the action to\n" +
			"apply with 'sudo qhost host apply'. A finding you accept on purpose with 'security.accept' is listed as accepted and does not count.\n" +
			"The score (100 for no open finding) comes from the open findings, critical ones weigh most, and is shown only with the list.\n" +
			"Some checks read what only root can read. Without root they say 'needs-root', and the report says that root did not check;\n" +
			"run 'sudo qhost security assess' for the full check. The report names the time of the check. It changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), securityResult(c.Context(), program.Format()))
		},
	})
	return cmd
}

func securityResult(ctx context.Context, f output.Format) output.Object {
	r := assess.Run(ctx, securityEnv())
	if f == output.FormatJSON {
		return output.Object{Fields: []output.Field{
			{Name: "checked_at", Value: r.CheckedAt.Format("2006-01-02T15:04:05Z")},
			{Name: "checked_with_root", Value: r.CheckedWithRoot},
			{Name: "score", Value: int64(r.Score)},
			{Name: "open", Value: r.Open},
			{Name: "findings", Value: r.Findings},
			{Name: "accepted", Value: r.Accepted},
			{Name: "unmatched", Value: r.Unmatched},
			{Name: "checks", Value: r.Checks},
			{Name: "notes", Value: r.Notes},
		}}
	}
	who := "without root"
	if r.CheckedWithRoot {
		who = "with root"
	}
	return output.Object{Fields: []output.Field{
		{Name: "checked", Value: r.CheckedAt.Format("2006-01-02 15:04 UTC") + ", " + who},
		{Name: "score", Value: fmt.Sprintf("%d of 100, from the open findings below", r.Score)},
		{Name: "open", Value: fmt.Sprintf("critical %d, important %d, note %d", r.Open.Critical, r.Open.Important, r.Open.Note)},
		{Name: "findings", Value: findingsText(r.Findings)},
		{Name: "accepted", Value: findingsText(r.Accepted)},
		{Name: "checks", Value: checksText(r.Checks)},
		{Name: "notes", Value: strings.Join(r.Notes, "\n")},
	}}
}

func findingsText(list []assess.Finding) string {
	if len(list) == 0 {
		return "none"
	}
	var b strings.Builder
	for i, f := range list {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[%s] %s  %s\n  why: %s", f.Urgency, f.ID, f.Subject, f.Why)
		if f.Accepted != nil {
			fmt.Fprintf(&b, "\n  accepted %s: %s", f.Accepted.Time.Format("2006-01-02"), f.Accepted.Reason)
		}
		if f.Fix != nil {
			line := "sudo qhost host apply " + f.Fix.Action
			for _, a := range f.Fix.Args {
				line += " " + a
			}
			if f.Fix.Input == "reason" {
				line += ` "<reason>"`
			}
			b.WriteString("\n  fix: " + line)
		}
	}
	return b.String()
}

func checksText(list []assess.Check) string {
	lines := make([]string, len(list))
	for i, c := range list {
		lines[i] = fmt.Sprintf("%s: %s", c.ID, c.State)
		if c.Note != "" && c.State != assess.StateFindings {
			lines[i] += " (" + c.Note + ")"
		}
	}
	return strings.Join(lines, "\n")
}
