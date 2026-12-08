package cli

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// codeAgentAsRoot is the code of a changing command that an agent ran as root.
const codeAgentAsRoot output.Code = "agent-as-root"

// agentRootEuid is the effective user of the process; tests replace it.
var agentRootEuid = os.Geteuid

// proposalKindOf maps the command lines that have a proposal kind to the kinds, the one without --engine first. A changing line that is not
// listed has no kind and is left to a person. A new kind is entered here with its command.
var proposalKindOf = map[string][]string{
	"stack settings set":    {control.ProposalKindStackSettings},
	"stack settings remove": {control.ProposalKindStackSettings},
	"source add":            {control.ProposalKindSourceAdd},
	"window set":            {control.ProposalKindWindow},
	"notify add":            {control.ProposalKindHostNotifyChannel, control.ProposalKindNotifyChannel},
	"grant add":             {control.ProposalKindGrant},
	"host apply":            {control.ProposalKindHostChange},
	"source move":           {control.ProposalKindSourceMove},
	"stack pause":           {control.ProposalKindStackHold},
	"stack unpause":         {control.ProposalKindStackHold},
	"stack pin":             {control.ProposalKindStackHold},
	"stack unpin":           {control.ProposalKindStackHold},
	"stack resume":          {control.ProposalKindStackHold},
	"stack start":           {control.ProposalKindStackAction},
	"stack stop":            {control.ProposalKindStackAction},
	"stack restart":         {control.ProposalKindStackAction},
	"stack deploy":          {control.ProposalKindStackAction},
	"stack cancel":          {control.ProposalKindStackAction},
	"stack promote":         {control.ProposalKindStackPromote},
	"stack datadir":         {control.ProposalKindStackDatadir},
	"stack update":          {control.ProposalKindUpdateVersion},
	"stack rollback":        {control.ProposalKindRollback},
	"source commit":         {control.ProposalKindSourceChanges},
	"source discard":        {control.ProposalKindSourceChanges},
	"stack backup create":   {control.ProposalKindStackBackup},
	"notify test":           {control.ProposalKindHostNotifyTest, control.ProposalKindNotifyTest},
	"notify remove":         {control.ProposalKindHostNotifyRemove, control.ProposalKindNotifyRemove},
	"grant remove":          {control.ProposalKindGrantRemove},
	"credential delete":     {control.ProposalKindCredentialDelete},
	"hook remove":           {control.ProposalKindHookRemove},
	"window reset":          {control.ProposalKindWindowReset},
	"storage clean":         {control.ProposalKindHostStorageClean, control.ProposalKindStorageClean},
	"hook-service refresh":  {control.ProposalKindHookRefresh},
}

// rootGuarded returns the command lines that have a tool entry of the class change or root.
func rootGuarded() map[string]bool {
	lines := map[string]bool{}
	for _, e := range tools.All() {
		if e.Class == tools.ClassChange || e.Class == tools.ClassRoot {
			for _, line := range e.CLI {
				lines[line] = true
			}
		}
	}
	return lines
}

// agentRootFailure is the refusal of the changing command line for an agent that runs as root. It is a
// guard rail of the command line, not a security boundary: the account of the agent is the boundary.
func agentRootFailure(line string) *cli.Failure {
	next := "Ask a person to run it."
	if kinds, ok := proposalKindOf[line]; ok {
		next = "Submit the change as a proposal with 'qhost proposal submit --kind " + kinds[0] + "' instead."
		if len(kinds) > 1 {
			next += " With --engine the kind is " + kinds[1] + "."
		}
	}
	return &cli.Failure{Code: codeAgentAsRoot, Message: "an agent does not change anything as root; nothing was changed",
		NextStep: next, AgentNextStep: next}
}

// addAgentRootGuard refuses every command line of rootGuarded that runs with --agent as root, before any
// effect. It hooks every persistent pre-run of the tree, because only the nearest one of a command runs.
// It must run after the commands are added to root.
func addAgentRootGuard(program *cobracli.Program, root *cobra.Command) {
	guarded := rootGuarded()
	check := func(c *cobra.Command) error {
		line := strings.TrimPrefix(c.CommandPath(), root.Name()+" ")
		if guarded[line] && program.Agent() && agentRootEuid() == 0 {
			return agentRootFailure(line)
		}
		return nil
	}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		switch {
		case c.PersistentPreRunE != nil:
			next := c.PersistentPreRunE
			c.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
				if err := check(cmd); err != nil {
					return err
				}
				return next(cmd, args)
			}
		case c.PersistentPreRun != nil:
			next := c.PersistentPreRun
			c.PersistentPreRun = nil
			c.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
				if err := check(cmd); err != nil {
					return err
				}
				next(cmd, args)
				return nil
			}
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
}
