package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func newProfileList(program *cobracli.Program) *cobra.Command {
	var lang string
	cmd := &cobra.Command{
		Use:   "list [--language en|de]",
		Short: "List the profiles that come with qhost",
		Long: "list prints the profiles that come with qhost, each with its layer (base or role) and a short description, in English or\n" +
			"with --language de in German. 'qhost profile show <name>' prints one as a file. It uses no network, needs no sudo and\n" +
			"changes nothing. See 'qhost help profiles'.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if lang != "en" && lang != "de" {
				return usageFailure("unknown language "+lang, "Use --language en or --language de.")
			}
			rows := []output.Row{}
			for _, s := range profile.ShippedProfiles() {
				rows = append(rows, output.Row{"name": s.Name, "layer": string(s.Layer), "description": s.Description[lang]})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"name", "layer", "description"}, Rows: rows})
		},
	}
	cmd.Flags().StringVar(&lang, "language", "en", "language of the description: "+strings.Join(profile.Languages, " or "))
	return cmd
}
