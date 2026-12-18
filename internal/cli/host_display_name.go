package cli

import (
	"context"
	"encoding/json"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/displayname"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// displayNameEuid and displayNameFile are replaced by tests: who runs the command and where the display name lives.
var (
	displayNameEuid = os.Geteuid
	displayNameFile = func() string { return displayname.FilePath }
)

func newHostDisplayNameCommand(program *cobracli.Program) *cobra.Command {
	group := &cobra.Command{
		Use:   "display-name",
		Short: "Show, set or clear the display name of this host",
		Long: "The display name is a short text for people, such as \"Shop production\", that notifications show next to the\n" +
			"host name of the system, which it never changes. It is empty by default and at most 64 characters without\n" +
			"control characters. It is the file " + displayname.FilePath + ", which the host service and every deploy\n" +
			"service read afresh, so a change applies without a restart. set and clear need sudo; show needs none.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Show the display name of this host",
		Long: "show prints the display name, as the file " + displayname.FilePath + " says. A missing file means no name. A file\n" +
			"that cannot be used gives no name and is named in the warning.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), displayNameShow())
		},
	}, &cobra.Command{
		Use:   "set <name>",
		Short: "Set the display name of this host",
		Long: "set stores the name in " + displayname.FilePath + " and needs sudo. The name is at most 64 characters and has no\n" +
			"control characters. A file that cannot be used (an unknown format number or damaged content) is never\n" +
			"overwritten: fix or move it aside first.",
		Args: exactlyOne("display name"),
		RunE: func(c *cobra.Command, args []string) error { return writeDisplayName(c, program, args[0]) },
	}, &cobra.Command{
		Use:   "clear",
		Short: "Clear the display name of this host",
		Long:  "clear removes the display name, so messages show the host name alone. It writes " + displayname.FilePath + " and needs sudo.",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return writeDisplayName(c, program, "") },
	})
	return group
}

func writeDisplayName(c *cobra.Command, program *cobracli.Program, name string) error {
	if displayNameEuid() != 0 {
		return &cli.Failure{Code: output.CodePermission, Message: "changing the display name of the host needs root; run with sudo",
			NextStep: "Run the same command with sudo."}
	}
	name, err := displayname.Parse(name)
	if err != nil {
		return &cli.Failure{Code: output.CodeInvalidRequest, Usage: true, Message: err.Error(), NextStep: "Give a name of at most 64 characters without control characters."}
	}
	_, err = displayname.Write(displayNameFile(), name)
	recordLocal(c, control.LocalDisplayName, err)
	if err != nil {
		return &cli.Failure{Code: output.CodeRuntime, Message: "the display name was not changed: " + err.Error(),
			NextStep: "Fix or move aside " + displayNameFile() + " if it is damaged, then run the command again.", Cause: err}
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: displayNameFields(name, "")})
}

func init() {
	tools.Register("host.display-name.show", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return encodeResult(displayNameShow(), nil)
	})
}

// displayNameShow reports the display name; a file that cannot be used gives no name and is named as a warning.
func displayNameShow() output.Object {
	name, err := displayname.Read(displayNameFile())
	warn := ""
	if err != nil {
		name, warn = "", err.Error()
	}
	return output.Object{Fields: displayNameFields(name, warn)}
}

func displayNameFields(name, warning string) []output.Field {
	fields := []output.Field{{Name: "display_name", Value: name}, {Name: "file", Value: displayNameFile()}}
	if warning != "" {
		fields = append(fields, output.Field{Name: "warning", Value: warning})
	}
	return fields
}
