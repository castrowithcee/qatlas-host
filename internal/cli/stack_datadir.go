package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/datadir"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// datadirAPI is what the command needs from the running service; tests replace it.
type datadirAPI interface {
	// Missing returns the data directories of the stack's data-dir-missing finding; found is false when the
	// stack is unknown to the service.
	Missing(ctx context.Context, stack string) (dirs []control.DirInfo, found bool, err error)
	// StackDir returns the absolute folder of the stack.
	StackDir(ctx context.Context, stack string) (string, error)
	Deploy(ctx context.Context, stack string) (control.DeployResult, error)
}

var (
	datadirEuid   = os.Geteuid
	newDatadirAPI = func(c *cobra.Command, state *notRunning) datadirAPI {
		return serviceDatadir{call: func(command string, args, result any) error { return credentialCall(c, state, command, args, result) }}
	}
)

// serviceDatadir asks the deploy service through call.
type serviceDatadir struct {
	call func(command string, args, result any) error
}

func (s serviceDatadir) Missing(_ context.Context, stack string) ([]control.DirInfo, bool, error) {
	var st control.StatusResult
	if err := s.call(control.StatusCommand, nil, &st); err != nil {
		return nil, false, err
	}
	for _, sk := range st.Engine.Stacks {
		if sk.Name != stack {
			continue
		}
		for _, f := range sk.Findings {
			if f.Kind == engine.FindingDataDirMissing {
				return f.Dirs, true, nil
			}
		}
		return nil, true, nil
	}
	return nil, false, nil
}

func (s serviceDatadir) StackDir(_ context.Context, stack string) (string, error) {
	var res control.StacksResult
	if err := s.call(control.StacksListCommand, nil, &res); err != nil {
		return "", err
	}
	dir, ok := res.StackDir(stack)
	if !ok {
		return "", fmt.Errorf("stack %s is not in the stack list of the service", stack)
	}
	return dir, nil
}

func (s serviceDatadir) Deploy(_ context.Context, stack string) (control.DeployResult, error) {
	var res control.DeployResult
	err := s.call(control.DeployCommand, control.DeployArgs{Stack: stack}, &res)
	return res, err
}

func newDatadirCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var owner, mode, engine string
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "datadir <stack> [--owner UID:GID] [--mode 0750] [--yes]",
		Short: "Create the missing data directories of a stack and deploy it",
		Long: "datadir creates the data directories the stack's finding 'data-dir-missing' lists, below the stack folder,\n" +
			"with the given owner and mode, then starts a run of the stack like 'qhost stack deploy'. Without a\n" +
			"finding it changes nothing. The owner defaults to the one the finding proposes; if it proposes none or\n" +
			"different ones, give --owner. The mode defaults to 0750 and may hold permission bits only. Existing\n" +
			"directories are never changed, missing parents are created like the listed directories, and nothing\n" +
			"outside the stack folder is touched; a symlink on the way refuses the command.\n\n" +
			"The command prints what it would create and, at a terminal, asks first (default no); without a terminal it\n" +
			"creates nothing unless --yes is given (with --agent, --yes is always needed). Needs root: run it with\n" +
			"sudo. See 'qhost help data-directories'.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			return runDatadir(c, program, gate, newDatadirAPI(c, state), args[0], owner, mode)
		},
	}
	cmd.Flags().StringVar(&owner, "owner", "", "owner of the created directories as UID:GID (default: the proposal of the finding)")
	cmd.Flags().StringVar(&mode, "mode", "0750", "octal permission mode of the created directories")
	addEngineFlag(cmd, &engine, stackEngineUsage, stackEngineNote)
	gate = program.AddGate(cmd, cobracli.Gates{Question: true})
	return cmd
}

func runDatadir(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, api datadirAPI, stack, ownerFlag, modeFlag string) error {
	ctx := c.Context()
	if datadirEuid() != 0 {
		return &cli.Failure{Code: output.CodePermission, Message: "creating data directories needs root; run with sudo",
			NextStep: "Run the same command with sudo."}
	}
	mode, err := datadir.ParseMode(modeFlag)
	if err != nil {
		return usageFailure(err.Error(), "Give --mode as an octal permission mode such as 0750.")
	}
	var chosen *datadir.Owner
	if ownerFlag != "" {
		o, err := datadir.ParseOwner(ownerFlag)
		if err != nil {
			return usageFailure(err.Error(), "Give --owner as UID:GID, for example 1000:1000.")
		}
		chosen = &o
	}
	dirs, found, err := api.Missing(ctx, stack)
	if err != nil {
		return err
	}
	if !found {
		return &cli.Failure{Code: output.CodeNotFound, Message: "no such stack: " + stack,
			NextStep: "List the stacks with 'qhost stack list'."}
	}
	if len(dirs) == 0 {
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
			{Name: "stack", Value: stack}, {Name: "result", Value: "no data directory is missing; nothing changed"},
		}})
	}
	paths := make([]string, len(dirs))
	var shown []string
	for i, d := range dirs {
		paths[i] = d.Path
		shown = append(shown, dirLine(d))
	}
	if chosen == nil {
		o, err := proposedOwner(dirs, shown)
		if err != nil {
			return err
		}
		chosen = &o
	}
	dir, err := api.StackDir(ctx, stack)
	if err != nil {
		return err
	}
	verb := "Would create"
	if yes, _ := c.Flags().GetBool("yes"); yes {
		verb = "Creating"
	}
	if _, err := fmt.Fprintf(c.ErrOrStderr(), "%s in %s, owner %s, mode %04o:\n  %s\n",
		verb, dir, chosen, mode, strings.Join(shown, "\n  ")); err != nil {
		return err
	}
	question := fmt.Sprintf("Create %d data director%s of stack %s as %s with mode %04o and deploy it?",
		len(paths), map[bool]string{true: "y", false: "ies"}[len(paths) == 1], stack, chosen, mode)
	return gate.Run(cobracli.Request{Question: question}, func() error {
		fields, err := createDatadirs(c, api, stack, dir, paths, *chosen, mode)
		if err != nil {
			return err
		}
		return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
	})
}

// createDatadirs creates the directories below the stack folder and starts a run of the stack, and returns the
// fields that tell what was done. Both 'qhost stack datadir' and the approval of a stack-datadir proposal run it.
func createDatadirs(c *cobra.Command, api datadirAPI, stack, dir string, paths []string, owner datadir.Owner, mode fs.FileMode) ([]output.Field, error) {
	res, err := datadir.Create(datadir.Request{StackDir: dir, Paths: paths, Owner: owner, Mode: mode})
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "cannot create the data directories: " + err.Error(),
			NextStep: "Fix the cause and run the command again; directories already made stay.", Cause: err}
	}
	dep, err := api.Deploy(c.Context(), stack)
	if err != nil {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "Created: %s\n", strings.Join(res.Created, ", "))
		return nil, err
	}
	return []output.Field{
		{Name: "stack", Value: stack}, {Name: "owner", Value: owner.String()}, {Name: "mode", Value: fmt.Sprintf("%04o", mode)},
		{Name: "created", Value: strings.Join(res.Created, ", ")}, {Name: "parents", Value: strings.Join(res.Parents, ", ")},
		{Name: "existing", Value: strings.Join(res.Existing, ", ")},
		{Name: "run", Value: dep.ID}, {Name: "commit", Value: dep.Commit},
	}, nil
}

// dirLine is a listed directory with the container user it is for, the host owner that user maps to and the
// reason when there is none.
func dirLine(d control.DirInfo) string {
	switch {
	case d.Container != "" && d.Owner != "":
		return fmt.Sprintf("%s (container user %s, host owner %s)", d.Path, d.Container, d.Owner)
	case d.Warning != "":
		return fmt.Sprintf("%s (container user %s, no host owner: %s)", d.Path, d.Container, d.Warning)
	}
	return d.Path
}

// proposedOwner is the owner every listed directory proposes; shown are the lines that name the directories.
func proposedOwner(dirs []control.DirInfo, shown []string) (datadir.Owner, error) {
	proposals := map[string]bool{}
	for _, d := range dirs {
		proposals[d.Owner] = true
	}
	if len(proposals) != 1 || proposals[""] {
		return datadir.Owner{}, usageFailure("the finding proposes no single owner for:\n  "+strings.Join(shown, "\n  "),
			"Run the command again with --owner UID:GID, the user the container runs as.")
	}
	o, err := datadir.ParseOwner(dirs[0].Owner)
	if err != nil {
		return o, usageFailure("the proposed owner is not valid: "+err.Error(), "Run the command again with --owner UID:GID.")
	}
	return o, nil
}
