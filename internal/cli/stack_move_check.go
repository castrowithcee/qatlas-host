package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/stackmove"
)

func newMoveCheckCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "move-check <stack>",
		Short: "Show what moving a stack to another host takes along, what blocks it and what it warns of",
		Long: "move-check reads one stack and reports what its move to another host would do: the blocks that stop it, the\n" +
			"warnings of what stays behind, and what goes along (routes, published ports with the reason of the firewall,\n" +
			"images with their architecture). A part that could not be read is named under not checked and is unknown, not\n" +
			"empty. The first lines say whether the stack can be exported and whether it can be imported into a source that\n" +
			"exists. It changes nothing: no file is written, no container is touched, nothing is fetched. No value of .env,\n" +
			"secrets.env or of a command is shown. Blocks: root-stack (only for the import into an existing source),\n" +
			"recipe-stack, engine-not-system, uncommitted-changes, run-active, outside-bind-mount (as 'service: path': an\n" +
			"absolute path, a path that leaves the folder with .., ~ or a link that leads out, except the system paths\n" +
			"named under warnings, and a named volume whose data lies outside or on a network drive such as nfs or cifs), outside-file (env_file,\n" +
			"label_file, configs, secrets, build context or Dockerfile outside the folder) and stack-unreadable. A part\n" +
			"that could hide a block but could not be checked (changes, run, a path with an unset variable, a file that\n" +
			"include or extends names, a compose file that cannot be read) is listed under not checked and makes export\n" +
			"and import 'not clear yet'.\n" +
			"Warnings: system-path (one per service and path: /var/run/docker.sock, /run/docker.sock, /etc/localtime,\n" +
			"/etc/timezone, and /proc, /sys and /dev with all below; the path does not move and the other host must have it),\n" +
			"absolute-bind-mount (an absolute path inside the folder), external-network, external-volume,\n" +
			"anonymous-volume, dump-way (command or stop; the setting moves with the stack), webhook, grants,\n" +
			"promote-source, registry-login (only the registry is named). It runs without sudo for an administrator in the\n" +
			"group qhost.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("move-check takes exactly one argument, the name of a stack", "Run 'qhost stack move-check <stack>'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			var res control.StackMoveCheckResult
			req := control.StackMoveCheckArgs{Stack: args[0]}
			if err := remoteCall(c, state, remoteCallLimit, control.StackMoveCheckCommand, req, &res); err != nil {
				return err
			}
			res = stackmove.System(readHooks).Add(res)
			return output.Encode(c.OutOrStdout(), program.Format(), moveCheckOutput(program.Format(), res))
		},
	}
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	return cmd
}

// readHooks reads the webhooks of the receiver; a host without a receiver has none.
func readHooks() ([]hookservice.Hook, error) {
	cfg, err := deploySetup.host.ReadHooks()
	if errors.Is(err, deploysetup.ErrHookNotSetUp) {
		return nil, nil
	}
	return cfg.Hooks, err
}

// moveCheckOutput is the raw result for JSON and TOON, else one row per part.
func moveCheckOutput(format output.Format, res control.StackMoveCheckResult) output.Result {
	if structuredFormat(format) {
		return output.Object{Fields: []output.Field{
			{Name: "stack", Value: res.Stack}, {Name: "engine", Value: res.Engine},
			{Name: "can_export", Value: res.CanExport()}, {Name: "can_import_existing", Value: res.CanImportIntoExisting()},
			{Name: "blocks", Value: structured(format, nonNil(res.Blocks))}, {Name: "warnings", Value: structured(format, nonNil(res.Warnings))},
			{Name: "routes", Value: structured(format, nonNil(res.Routes))}, {Name: "ports", Value: structured(format, nonNil(res.Ports))},
			{Name: "images", Value: structured(format, nonNil(res.Images))}, {Name: "not_checked", Value: structured(format, nonNil(res.NotChecked))},
		}}
	}
	return output.Collection{Columns: []string{"part", "name", "detail"}, Rows: moveCheckRows(res)}
}

// moveCheckRows is the report in words, one row per line: the verdict first, then blocks, warnings and content.
func moveCheckRows(res control.StackMoveCheckResult) []output.Row {
	var rows []output.Row
	add := func(part, name, detail string) {
		rows = append(rows, output.Row{"part": part, "name": name, "detail": detail})
	}
	unclear := "something that can block the move could not be checked; see the rows 'not checked' and clear them first"
	switch {
	case res.UnconditionalBlock():
		add("export", "blocked", "")
	case res.BlockerUnchecked():
		add("export", "not clear yet", unclear)
	default:
		add("export", "possible", "")
	}
	switch {
	case res.CanImportIntoExisting():
		add("import", "possible", "into an existing source (stack import --into) or as a source of its own")
	case res.UnconditionalBlock():
		add("import", "blocked", "")
	case res.BlockerUnchecked():
		add("import", "not clear yet", unclear)
	default:
		add("import", "as a source of its own only", "the block with the condition stops the import into an existing source")
	}
	for _, b := range res.Blocks {
		add("block", b.Code, moveIssueText(b, true))
	}
	for _, w := range res.Warnings {
		add("warning", w.Code, moveIssueText(w, false))
	}
	for _, r := range res.Routes {
		add("route", r.Domain, r.Service)
	}
	for _, p := range res.Ports {
		detail := p.Service + ", not open in the firewall"
		if res.FirewallUnchecked() {
			detail = p.Service + ", firewall unknown"
		}
		if p.Open {
			detail = strings.TrimSuffix(p.Service+", open in the firewall: "+p.Reason, ": ")
		}
		add("port", strconv.Itoa(p.Port), detail)
	}
	for _, i := range res.Images {
		add("image", i.Image, yesNo(i.Architecture != "", i.Architecture, "unknown"))
	}
	for _, n := range res.NotChecked {
		add("not checked", n.What, n.Reason)
	}
	return rows
}

func moveIssueText(i control.StackMoveIssue, block bool) string {
	text := i.Reason
	if i.Condition != "" && block {
		text += " (only for the import into an existing source)"
	}
	if len(i.Items) > 0 {
		text += ": " + strings.Join(i.Items, ", ")
	}
	return fmt.Sprintf("%s. %s", strings.TrimSuffix(text, "."), i.Fix)
}

func yesNo(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}
