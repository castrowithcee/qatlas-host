package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

const profileLong = "A profile is a YAML file that says what a host should look like: the administrator with SSH keys, how SSH is\n" +
	"secured, the firewall ports with the reason for each, automatic updates, recipes and purpose areas. Every file\n" +
	"starts with the version of its format, and older versions stay readable. check reads a file or pasted text and\n" +
	"says for each entry whether it fits, differs from this host or does not fit the format. It compares updates, recipes\n" +
	"and areas with the host, with sudo also admin, ssh and firewall. It uses no network and changes nothing.\n" +
	"template prints a commented template to fill in. assign and unassign give a layer (base, role or deviation) its one profile or take it away,\n" +
	"with sudo, and show merges the layers per building block and names the layer of each. compare shows where the host differs from\n" +
	"its assigned profiles, and apply brings it there after --confirm, with sudo. source takes profiles from a Git\n" +
	"repository, with or without a remote, and shows when it has a new state. export prints this host as a profile,\n" +
	"with sudo. A plain password is allowed only in a one-time setup file (check --setup); it is never stored and never printed. See 'qhost help profiles'."

const profileCheckLong = "check reads the file, or standard input when no file or - is given, up to 64 KiB, and prints one line for each entry: fits,\n" +
	"differs with what this host has differently, needs-root when only root can read it, not-read when the state of the\n" +
	"host could not be read, or does-not-fit with what is wrong in the file.\n" +
	"Updates, recipes and areas are compared with the host, with sudo also admin, ssh and firewall. The reasons\n" +
	"never quote a value from the file. A file whose format version is missing, unknown or newer than this\n" +
	"program reads is refused as a whole. The exit code is 1 if an entry does not fit or the file cannot be read,\n" +
	"and 0 when the host only differs.\n" +
	"--setup reads the file as a one-time setup file, the only kind that may hold the password of the admin in\n" +
	"plain text; the password is checked for its form only, never stored and never printed. See 'qhost help profiles'."

func newProfileCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{Use: "profile", Short: "Check, assign, show, compare, apply and export host profiles, or print a template to fill in", Long: profileLong}
	var setup bool
	check := &cobra.Command{
		Use:   "check [file]",
		Short: "Check a profile file or text from standard input against its format and this host, without changing anything",
		Long:  profileCheckLong,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			data, err := readProfile(args)
			if err != nil {
				return err
			}
			report, err := profile.CheckHost(c.Context(), data, profile.Options{Setup: setup, KnownRecipes: true}, profileHost())
			if err != nil {
				return &cli.Failure{Code: output.CodeInvalidRequest, Message: err.Error(),
					NextStep: "Fix the file as the message says and check again; 'qhost profile template' prints a file to start from.", Cause: err}
			}
			rows := []output.Row{}
			for _, e := range report.Entries {
				rows = append(rows, output.Row{"entry": e.Name, "status": string(e.Status), "message": e.Message})
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"entry", "status", "message"}, Rows: rows}); err != nil {
				return err
			}
			if !report.Fits() {
				return &cli.Failure{Code: output.CodeInvalidRequest, Message: "at least one entry does not fit the format",
					NextStep: "Fix the entries marked does-not-fit and check again."}
			}
			return nil
		},
	}
	check.Flags().BoolVar(&setup, "setup", false, "read the file as a one-time setup file, which may hold the admin password in plain text")
	var lang string
	template := &cobra.Command{
		Use:   "template [--language en|de]",
		Short: "Print a commented profile template to fill in",
		Long: "template prints the commented template of the current format version, in English (default) or German with\n" +
			"--language de. Save it, fill it in and check it with 'qhost profile check'. It holds placeholders, no real\n" +
			"values, and the password line is commented out. See 'qhost help profiles'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			text, err := profile.Template(lang)
			if err != nil {
				return usageFailure(err.Error(), "Use --language en or --language de.")
			}
			_, err = io.WriteString(c.OutOrStdout(), text)
			return err
		},
	}
	template.Flags().StringVar(&lang, "language", "en", "language of the template: "+strings.Join(profile.Languages, " or "))
	group.AddCommand(check, template)
	addProfileLayerCommands(group, program, state, secrets)
	return group
}

// profileHost is the access of the building blocks to this host.
func profileHost() profile.Env { return profileHostFor(changeEnv.sudoUID) }

// profileHostFor is profileHost for the person with the UID that actor names, 0 when nobody knows who that is.
func profileHostFor(actor func() int) profile.Env {
	e := profilehost.Env(updatesEnv, func() (profilehost.Place, error) {
		s, _, err := schedule.Read(schedulePaths())
		if err != nil {
			return profilehost.Place{}, fmt.Errorf("read the schedule of the host: %w", err)
		}
		p := s.HostUpdates()
		return profilehost.Place{Days: p.Days.Names(), Start: p.Start, Zone: s.Zone}, nil
	}, deployInstalled, profilehost.Areas{File: areaFile(), Present: deployPresent}, hostEnv.reader,
		profilehost.SSH{Host: hostchange.DefaultSSHHost, Actor: actor}, profilehost.Firewall{Host: hostchange.DefaultFirewallHost, Look: lookAtFirewall})
	e.Root = hostEnv.euid() == 0
	return e
}

// readProfile reads the named file or standard input up to the size limit plus one byte, which Check refuses.
// Its errors never carry file content.
func readProfile(args []string) ([]byte, error) {
	if len(args) == 1 && args[0] != "-" {
		return readProfileFile(args[0])
	}
	return readProfileFrom(stdinStream())
}

// readProfileFile reads a regular file as readProfile does.
func readProfileFile(path string) ([]byte, error) {
	data, err := profile.ReadTextFile(path)
	if err != nil {
		return nil, usageFailure("cannot read the profile file: "+err.Error(), "Check the path and run the command again.")
	}
	return data, nil
}

func readProfileFrom(in io.Reader) ([]byte, error) {
	data, err := profile.ReadText(in)
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the profile",
			NextStep: "Run the command again, or give a file."}
	}
	return data, nil
}
