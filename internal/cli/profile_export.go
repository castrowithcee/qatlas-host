package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/userfile"
)

// profileExportOf is what an export reads the host through, profileUserEnv who the file belongs to; tests replace them.
var (
	profileExportOf = profileExportSource
	profileUserEnv  = func() userfile.Env { return userfile.Env{} }
)

func profileExportSource() profilehost.ExportSource {
	return profilehost.ExportSource{Pkg: updatesEnv, Areas: profilehost.Areas{File: areaFile(), Present: deployPresent}, Accounts: hostEnv.reader,
		SSH:      profilehost.SSH{Host: hostchange.DefaultSSHHost, Actor: changeEnv.sudoUID},
		Firewall: profilehost.Firewall{Host: hostchange.DefaultFirewallHost, Look: lookAtFirewall}}
}

// exportProfile is the profile of this host with the chosen administrator, "" for the one behind sudo.
func exportProfile(ctx context.Context, admin string) (profilehost.Exported, error) {
	return profilehost.Export(ctx, profileExportOf(), profilehost.ExportOptions{Admin: admin, Actor: changeEnv.sudoUID()})
}

func newProfileExport() *cobra.Command {
	var admin, out string
	var overwrite bool
	cmd := &cobra.Command{
		Use:   "export [--admin <user>] [--out <file>]",
		Short: "Print this host as a profile, or save it in a file (needs sudo)",
		Long: "export reads this host and prints it as a profile without secrets: one administrator with its public SSH keys, SSH,\n" +
			"the open ports with their reasons, automatic updates, the recipes that qhost leads and the purpose areas. What the\n" +
			"profile does not carry, or could not be read, is named in comments at its top. Data and secrets are a matter of the\n" +
			"backup. The administrator is the one who runs sudo; with several administrators and a caller who is none, --admin\n" +
			"chooses. --out saves the file for the person behind sudo, with mode 0600, never through a link. An existing file is\n" +
			"replaced only after a question, without a terminal only with --overwrite. The host is not changed. See\n" +
			"'qhost help profiles'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("profile export"); err != nil {
				return err
			}
			path, replace, err := exportTarget(c, out, overwrite)
			if err != nil {
				return err
			}
			exported, err := exportProfile(c.Context(), admin)
			var choose profilehost.ChooseAdminError
			switch {
			case errors.As(err, &choose):
				return usageFailure(err.Error(), "Run the command again with --admin <user>.")
			case errors.Is(err, profilehost.ErrNotAdmin):
				return usageFailure(err.Error(), "Run 'qhost host users' to see the administrators.")
			case err != nil:
				return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), NextStep: "Report this as a bug of Qatlas Host.", Cause: err}
			}
			if path == "" {
				_, err = c.OutOrStdout().Write(exported.Text)
				return err
			}
			if err := saveProfile(path, exported.Text, replace); err != nil {
				return &cli.Failure{Code: output.CodeRuntime, Message: "cannot save the profile: " + err.Error(),
					NextStep: "Choose a file in a folder that exists and run the command again.", Cause: err}
			}
			_, err = fmt.Fprintf(c.ErrOrStderr(), "Profile saved to %s. Its comments name what it does not carry.\n", path)
			return err
		},
	}
	cmd.Flags().StringVar(&admin, "admin", "", "the administrator the profile names")
	cmd.Flags().StringVar(&out, "out", "", "save the profile in this file instead of printing it")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "with --out: replace an existing file without asking")
	return cmd
}

// exportTarget is the file of --out, "" for none, and whether an existing one may be replaced, which it asks for.
func exportTarget(c *cobra.Command, out string, overwrite bool) (path string, replace bool, err error) {
	if out == "" {
		return "", false, nil
	}
	if path, err = filepath.Abs(out); err != nil {
		return "", false, err
	}
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path, false, nil
	case err != nil:
		return "", false, usageFailure("cannot use the file: "+err.Error(), "Check the path and run the command again.")
	case !info.Mode().IsRegular():
		return "", false, usageFailure(strconv.Quote(path)+" is a link or no file and is not replaced", "Choose another file.")
	case overwrite:
		return path, true, nil
	}
	in := stdinStream()
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s exists. Replace it? [y/N] ", path)
		line, err := bufio.NewReader(io.LimitReader(in, 16)).ReadString('\n')
		if answer := strings.ToLower(strings.TrimSpace(line)); (err == nil || errors.Is(err, io.EOF)) && (answer == "y" || answer == "yes") {
			return path, true, nil
		}
	}
	return "", false, usageFailure(strconv.Quote(path)+" exists and is not replaced", "Choose another file, or add --overwrite.")
}

// saveProfile writes the file for the person behind sudo. A replaced file is written beside it first and moved over, so
// that nothing is ever written through a link.
func saveProfile(path string, data []byte, replace bool) error {
	person, err := userfile.Operator(profileUserEnv())
	if err != nil {
		return err
	}
	write := func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}
	if !replace {
		_, err = person.SavePathWith(path, write)
		return err
	}
	tmp, err := person.SavePathWith(path+".new-"+strconv.FormatUint(rand.Uint64(), 36), write)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
