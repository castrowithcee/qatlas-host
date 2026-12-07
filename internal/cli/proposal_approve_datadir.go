package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/datadir"
)

// datadirPlan is what an approval of a stack-datadir proposal would do now: the directories the finding lists with
// the owner and the mode, and the folder of the stack.
type datadirPlan struct {
	dirs  []control.DirInfo
	owner datadir.Owner
	mode  fs.FileMode
	dir   string
	text  string
}

// approveStackDatadir reviews and applies a proposal of the kind stack-datadir: it shows the directories the
// finding of the stack lists now with the owner and the mode, asks, checks proposal and finding again and creates
// the directories and starts the run the way 'qhost stack datadir --yes' does. Only the stored, checked owner and
// mode are used.
func approveStackDatadir(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	id := first.ID
	if err := o.onlyForSourceAdd(id); err != nil {
		return err
	}
	content, mode, err := readDatadirContent(first)
	if err != nil {
		return err
	}
	api := newDatadirAPI(c, state)
	notice := c.ErrOrStderr()
	_, _ = fmt.Fprintf(notice, "Proposal %s, kind %s, from %s, submitted %s, expires %s:\n",
		plainText(first.ID), shortText(first.Kind), shortText(first.SubmitterName), proposalTime(first.Submitted), proposalTime(first.Expires))
	shown, err := datadirEffect(c, api, content, mode)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(notice, shown.text)
	question := fmt.Sprintf("Approve proposal %s and create %d data director%s of stack %s as %s with mode %04o and deploy it?",
		first.ID, len(shown.dirs), map[bool]string{true: "y", false: "ies"}[len(shown.dirs) == 1], content.Stack, shown.owner, mode)
	if err := o.decide(c, withObserveNotice(c, question, "deploy", content.Stack)); err != nil {
		return err
	}

	// Last look before anything changes: the proposal and its effect must be what was shown.
	now, err := loadOpenProposal(c, state, id)
	if err != nil {
		return err
	}
	if now.Fingerprint != first.Fingerprint {
		return usageFailure("the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review it.")
	}
	again, err := datadirEffect(c, api, content, mode)
	if err != nil {
		return err
	}
	if again.text != shown.text {
		_, _ = fmt.Fprint(notice, "\nThe effect changed since it was shown. It is now:\n", again.text)
		return usageFailure("the effect of the proposal changed since it was shown; nothing was applied",
			"Run 'sudo qhost proposal approve "+id+"' again and review the new effect.")
	}
	return completeApproval(c, program, state, first, func() ([]output.Field, error) {
		paths := make([]string, len(shown.dirs))
		for i, d := range shown.dirs {
			paths[i] = d.Path
		}
		fields, err := createDatadirs(c, api, content.Stack, shown.dir, paths, shown.owner, shown.mode)
		return append([]output.Field{{Name: "proposal", Value: plainText(id)}}, fields...), err
	})
}

// readDatadirContent reads the content of a stack-datadir proposal and parses its mode.
func readDatadirContent(first control.ProposalShowResult) (content control.ProposalStackDatadir, mode fs.FileMode, err error) {
	bad := json.Unmarshal(first.Content, &content) != nil || !backup.ValidStack(content.Stack)
	if !bad {
		mode, err = datadir.ParseMode(content.Mode)
		bad = err != nil
	}
	if !bad && content.Owner != "" {
		_, err = datadir.ParseOwner(content.Owner)
		bad = err != nil
	}
	if bad {
		return content, 0, usageFailure("the content of the proposal cannot be read", "Reject it with 'sudo qhost proposal reject "+first.ID+"'.")
	}
	return content, mode, nil
}

// datadirEffect reads the finding of the stack and renders what the approval would do now. It refuses a stack that
// is gone, a stack without a missing directory and an owner that neither the proposal nor the finding gives. It
// reads only.
func datadirEffect(c *cobra.Command, api datadirAPI, content control.ProposalStackDatadir, mode fs.FileMode) (datadirPlan, error) {
	plan := datadirPlan{mode: mode}
	dirs, found, err := api.Missing(c.Context(), content.Stack)
	if err != nil {
		return plan, err
	}
	if !found {
		return plan, usageFailure("the stack "+shortText(content.Stack)+" does not exist; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	if len(dirs) == 0 {
		return plan, usageFailure("no data directory of the stack "+shortText(content.Stack)+" is missing; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	shown := make([]string, len(dirs))
	for i, d := range dirs {
		shown[i] = shortText(dirLine(d))
	}
	if content.Owner != "" {
		plan.owner, _ = datadir.ParseOwner(content.Owner)
	} else if plan.owner, err = proposedOwner(dirs, shown); err != nil {
		return plan, err
	}
	if plan.dir, err = api.StackDir(c.Context(), content.Stack); err != nil {
		return plan, err
	}
	plan.dirs = dirs
	out := "  stack:    " + shortText(content.Stack) + "\n  folder:   " + shortText(plan.dir) + "\n  owner:    " + plan.owner.String() +
		fmt.Sprintf("\n  mode:     %04o\n  create:   ", mode) + strings.Join(shown, "\n            ") + "\n"
	if content.Reason != "" {
		out += "  reason:   " + shortText(content.Reason) + "\n"
	}
	plan.text = out + "Effect: the missing directories above would be created below the stack folder, with the owner and mode shown. " +
		"Existing directories are never changed and nothing outside the stack folder is touched. " +
		"Then a run of the stack starts at the commit of the working copy, like 'qhost stack deploy': a deployed stack with backup rules " +
		"is stopped for its backup and offline meanwhile, and a failed run is rolled back.\n"
	return plan, nil
}
