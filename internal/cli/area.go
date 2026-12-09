package cli

import (
	"context"
	"encoding/json"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// areaEuid and areaFile are replaced by tests: who runs the command and where the choices live.
var (
	areaEuid = os.Geteuid
	areaFile = func() string { return areas.FilePath }
)

const areaLong = "A purpose area is a part of qhost that only some hosts need. There are two: deploy, which covers the stacks,\n" +
	"runs, containers and the settings of the deploy service instances, and control, the control station that shows\n" +
	"the hosts this host is coupled to. Switching an area off only hides it in the interface; no service is stopped,\n" +
	"nothing is removed, and a deploy service that stays set up keeps deploying on its schedule. Switching it on\n" +
	"shows it again; for deploy on a host without a deploy service it names the setup, 'sudo qhost deploy-service\n" +
	"setup'. Without a choice, deploy is on when a deploy service or an instance for a rootless engine is set up,\n" +
	"else off; control is never detected and is on only after 'sudo qhost area on control'. The choice is the file " + areas.FilePath + ", readable by\n" +
	"the host service and the administrators in the group qhost. on and off need sudo; show needs none. A file that\n" +
	"cannot be used (an unknown format number or damaged content) is never overwritten. See 'qhost help areas'."

func init() {
	tools.Register("host.area.show", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		return encodeResult(areaShow(), nil)
	})
}

func newAreaCommand(program *cobracli.Program) *cobra.Command {
	group := &cobra.Command{Use: "area", Short: "Show or switch the purpose areas of the host", Long: areaLong}
	for _, c := range []struct{ name, short string }{
		{"on", "Show a purpose area"}, {"off", "Hide a purpose area; nothing is stopped or removed"},
	} {
		on := c.name == "on"
		group.AddCommand(&cobra.Command{
			Use:       c.name + " <area>",
			Short:     c.short,
			Long:      c.short + ". The area is deploy or control. The command writes " + areas.FilePath + " and needs sudo.",
			Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
			ValidArgs: areas.Known,
			RunE: func(c *cobra.Command, args []string) error {
				if areaEuid() != 0 {
					return &cli.Failure{Code: output.CodePermission, Message: "switching a purpose area needs root; run with sudo",
						NextStep: "Run the same command with sudo."}
				}
				err := areas.Write(areaFile(), args[0], on)
				recordLocal(c, control.LocalAreaSwitch, err)
				if err != nil {
					return &cli.Failure{Code: output.CodeRuntime, Message: "the purpose area was not changed: " + err.Error(),
						NextStep: "Fix or move aside " + areaFile() + " if it is damaged, then run the command again.", Cause: err}
				}
				return output.Encode(c.OutOrStdout(), program.Format(), areaShow())
			},
		})
	}
	group.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Show which purpose areas are on",
		Long: "show prints whether each purpose area is on or off, and whether the file or the default decides. A host without\n" +
			"a file is the normal case. A file that cannot be used is named in the warning and the default applies. For\n" +
			"deploy it also says when the deploy service is not set up and names the setup.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return output.Encode(c.OutOrStdout(), program.Format(), areaShow())
		},
	})
	return group
}

// AreaState is the state of one purpose area: whether it is shown, and whether the file holds the choice.
// Warning names a file that cannot be used, in which case the default applies.
type AreaState struct {
	On      bool
	Chosen  bool
	Warning string
}

// areaPresent reports whether the host has what the area is about; only deploy is detected, control never.
func areaPresent(area string) func() bool {
	return func() bool { return area == areas.Deploy && deployPresent() }
}

// readAreaState reads the state of an area; the terminal interface uses it to decide what to show. An
// unreadable file shows the default and the cause.
func readAreaState(area string) AreaState {
	on, chosen, err := areas.Enabled(areaFile(), area, areaPresent(area))
	if err == nil {
		return AreaState{On: on, Chosen: chosen}
	}
	return AreaState{On: areaPresent(area)(), Warning: err.Error()}
}

func areaShow() output.Object {
	var fields []output.Field
	var warnings []string
	for _, a := range areas.Known {
		s := readAreaState(a)
		state, source := "off", "default"
		if s.On {
			state = "on"
		}
		if s.Chosen {
			source = "file"
		}
		fields = append(fields, output.Field{Name: a, Value: state}, output.Field{Name: a + "_source", Value: source})
		if s.Warning != "" {
			warnings = append(warnings, s.Warning)
		}
		if a == areas.Deploy && s.On && !deployPresent() {
			fields = append(fields, output.Field{Name: "deploy_service", Value: "not set up"},
				output.Field{Name: "next_step", Value: "sudo qhost deploy-service setup"})
		}
	}
	fields = append(fields, output.Field{Name: "file", Value: areaFile()})
	for _, w := range warnings {
		fields = append(fields, output.Field{Name: "warning", Value: w})
	}
	return output.Object{Fields: fields}
}
