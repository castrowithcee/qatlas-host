package cli

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// profileDir is where the assigned profiles live; tests replace it.
var profileDir = func() string { return profile.Dir }

const profileLayersLong = "A profile is assigned to a layer, and the layers say where a part of the wanted state of the host comes from: base\n" +
	"is what every host needs, role is the purpose of the host, and deviation is what only this host has differently or\n" +
	"additionally. Each layer has at most one profile. show merges them per building block: a higher layer that holds a\n" +
	"building block replaces it as a whole, so each block has exactly one layer it comes from. The ports of the firewall\n" +
	"mean exactly these ports, everything else is closed. A list of recipes means at least these recipes: qhost never\n" +
	"removes a recipe because a profile does not name it. An assigned profile changes nothing on the host by itself.\n" +
	"The files are in " + profile.Dir + ", readable by the administrators in the group qhost; they never hold a password."

func init() {
	tools.Register("host.profile.show", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return encodeResult(profileShow(output.FormatJSON))
	})
}

func addProfileLayerCommands(group *cobra.Command, program *cobracli.Program, state *notRunning, secrets *redact.Redactor) {
	group.AddCommand(newProfileAssign(program, secrets), newProfileUnassign(program, secrets), newProfileShow(program), newProfileList(program), newProfileCompare(program), newProfileApply(program, secrets), newProfileExport(program),
		newProfileSourceCommand(program, state, secrets))
}

func newProfileAssign(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "assign <base|role|deviation> [file]",
		Short: "Assign a profile to a layer, replacing the one it has (needs sudo)",
		Long: "assign checks the file, or standard input when no file or - is given, as a stored profile (no password is allowed) and\n" +
			"writes it as the profile of the layer in " + profile.Dir + ". A profile that does not fit is refused and nothing is written.\n" +
			"If the old profile came from the profile source, the record of that goes with it.\n" +
			"It first shows the sentence and the commands, then asks; --confirm skips the question. See 'qhost help profiles'.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("profile assign"); err != nil {
				return err
			}
			layer, err := profile.ParseLayer(args[0])
			if err != nil {
				return usageFailure(err.Error(), "Use base, role or deviation.")
			}
			data, err := readProfile(args[1:])
			if err != nil {
				return err
			}
			if err := profile.Validate(layer, data); err != nil {
				return &cli.Failure{Code: output.CodeInvalidRequest, Message: err.Error(),
					NextStep: "Fix the file as the message says; 'qhost profile check' lists each entry."}
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: []string{hostchange.ActionProfileAssign, string(layer)},
				question: "Assign this profile to the layer " + string(layer) + "?", secret: data})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newProfileUnassign(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "unassign <base|role|deviation>",
		Short: "Remove the profile of a layer (needs sudo)",
		Long: "unassign removes the profile of the layer. The journal keeps the file, so that 'sudo qhost host undo' can put it back.\n" +
			"It shows the plan and asks; --confirm skips the question, for scripts and agents.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("profile unassign"); err != nil {
				return err
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: []string{hostchange.ActionProfileUnassign, args[0]}, question: "Remove the profile of the layer " + args[0] + " from this host?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newProfileShow(program *cobracli.Program) *cobra.Command {
	var lang string
	cmd := &cobra.Command{
		Use:   "show [name] [--language en|de]",
		Short: "Show the wanted state of the host per building block with its layer, or print a shipped profile as a file",
		Long: "show merges the assigned profiles and prints, for each building block, the layer it comes from and its wanted value.\n" +
			"When the profile of a layer was taken from the profile source, it also names the file and the commit,\n" +
			"and when a control station proposed it, the control station (source_station).\n" +
			"A host without an assigned profile prints nothing. It needs no sudo for an administrator in the group qhost, and it\n" +
			"changes nothing. With the name of a shipped profile (see 'qhost profile list') it prints that profile as a commented\n" +
			"file instead, in English or with --language de in German, to save, change and assign.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 1 {
				data, err := profile.ShippedText(args[0], lang)
				if err != nil {
					return usageFailure(err.Error(), "Use a name from 'qhost profile list' and --language en or --language de.")
				}
				_, err = c.OutOrStdout().Write(data)
				return err
			}
			res, err := profileShow(program.Format())
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), res)
		},
	}
	cmd.Flags().StringVar(&lang, "language", "en", "language of a shipped profile: "+strings.Join(profile.Languages, " or "))
	return cmd
}

// profileShow merges the assigned profiles into the wanted state, one row per building block. The value is the
// structure itself for JSON and TOON, and compact text in the table.
func profileShow(format output.Format) (output.Result, error) {
	eff, err := profile.Load(profileDir())
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "the assigned profiles cannot be shown: " + err.Error(),
			NextStep: "Fix or remove the profile the message names with 'sudo qhost profile assign' or 'sudo qhost profile unassign'."}
	}
	columns, rows := []string{"block", "layer", "value"}, []output.Row{}
	origins := map[profile.Layer]profile.Origin{}
	for _, l := range profile.Layers {
		o, ok, err := profile.ReadOrigin(profileDir(), l)
		if err != nil {
			return nil, &cli.Failure{Code: output.CodeRuntime, Message: "where a profile came from cannot be shown: " + err.Error(),
				NextStep: "Move the file the message names aside, or use the version of qhost that wrote it."}
		}
		if ok {
			origins[l] = o
		}
	}
	var source, station bool
	for _, o := range origins {
		source, station = source || o.Station == "", station || o.Station != ""
	}
	if source {
		columns = append(columns, "source_file", "source_commit")
	}
	if station {
		columns = append(columns, "source_station")
	}
	for _, b := range eff.Blocks {
		var value any = b.Value
		if !structuredFormat(format) {
			text, _ := json.Marshal(b.Value)
			value = string(text)
		}
		row := output.Row{"block": b.Block, "layer": string(b.Layer), "value": value}
		if o, ok := origins[b.Layer]; ok && o.Station != "" {
			row["source_station"] = o.Station
		} else if ok {
			row["source_file"], row["source_commit"] = o.Path, o.Commit
		}
		rows = append(rows, row)
	}
	return output.Collection{Columns: columns, Rows: rows}, nil
}
