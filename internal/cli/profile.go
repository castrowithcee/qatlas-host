package cli

import (
	"errors"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const profileLong = "A profile is a YAML file that says what a host should look like: the administrator with SSH keys, how SSH is\n" +
	"secured, the firewall ports with the reason for each, automatic updates, recipes and purpose areas. Every file\n" +
	"starts with the version of its format, and older versions stay readable. check reads a file or pasted text and\n" +
	"says for each entry whether it fits, does not fit, or is valid but cannot be applied on this host yet. It only\n" +
	"reads text: it runs nothing, uses no network, needs no sudo and changes nothing. template prints a commented\n" +
	"template to fill in. A plain password is allowed only in a one-time setup file (check --setup); it is never\n" +
	"stored and never printed. See 'qhost help profiles'."

func newProfileCommand(program *cobracli.Program) *cobra.Command {
	group := &cobra.Command{Use: "profile", Short: "Check a host profile file or print a template to fill in", Long: profileLong}
	var setup bool
	check := &cobra.Command{
		Use:   "check [file]",
		Short: "Check a profile file or text from standard input without changing anything",
		Long: "check reads the file, or standard input when no file or - is given, up to 64 KiB, and prints one line for each entry: fits,\n" +
			"does-not-fit with the reason, or not-supported-yet for a valid entry this host cannot apply yet. The reasons\n" +
			"never quote a value from the file. A file whose format version is missing, unknown or newer than this\n" +
			"program reads is refused as a whole. The exit code is 1 if an entry does not fit or the file cannot be read.\n" +
			"--setup reads the file as a one-time setup file, the only kind that may hold the password of the admin in\n" +
			"plain text; the password is checked for its form only, never stored and never printed. See 'qhost help profiles'.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			data, err := readProfile(args)
			if err != nil {
				return err
			}
			report, err := profile.Check(data, profile.Options{Setup: setup})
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
	return group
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
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
		var st os.FileInfo
		if st, err = f.Stat(); err == nil && !st.Mode().IsRegular() {
			err = errors.New("not a regular file")
		}
	}
	if err != nil {
		return nil, usageFailure("cannot read the profile file: "+err.Error(), "Check the path and run the command again.")
	}
	return readProfileFrom(f)
}

func readProfileFrom(in io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(in, profile.MaxBytes+1))
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the profile",
			NextStep: "Run the command again, or give a file."}
	}
	return data, nil
}
