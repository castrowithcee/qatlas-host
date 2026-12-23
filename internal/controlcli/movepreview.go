package controlcli

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newHandoverPreviewCommand(program *cobracli.Program, env Env) *cobra.Command {
	var a control.ControlMovePreviewArgs
	var engine, targetEngine string
	c := &cobra.Command{Use: "preview <stack>...", Args: cobra.MinimumNArgs(1),
		Short: "Compare what moving several stacks takes with what the target host has",
		Long: "preview asks the host --from and the host --to and changes nothing: nothing is proposed. It names for each stack what\n" +
			"its move check blocks ('qhost stack move-check' on --from tells why), and compares the whole selection with the free\n" +
			"space, memory, cores, published ports and Docker engines of --to. A finding of the level possible-conflict is a hint\n" +
			"and stops nothing; a value that is not known is named as unknown, never taken as enough. Both hosts must have given\n" +
			"this host the role propose and run qhost " + control.StationMovePreviewSince + " or newer; a host that cannot take part is named with the\n" +
			"reason. Neither host learns of the other. Up to 30 stacks, one handover each ('qhost control handover start').\n" +
			"--engine is the engine of all stacks on --from; without it each stack has the engine its name is found in, as for\n" +
			"start. --to-engine is the one on --to, by default of the same name.\n" +
			"This host needs the purpose area control ('sudo qhost area on control'). An administrator in the group qhost needs\n" +
			"no sudo." + ownHelp}
	c.RunE = func(c *cobra.Command, args []string) error {
		b, err := env.openHandover(c, "preview", a.Source, a.Target, "", false)
		if err != nil {
			return err
		}
		defer b.Close()
		call := a
		for _, stack := range args {
			source, err := stackEngine(c.Context(), b, a.Source, stack, engine)
			if err != nil {
				return err
			}
			call.Stacks = append(call.Stacks, control.ControlMoveStack{Stack: stack, SourceEngine: source, TargetEngine: cmp.Or(targetEngine, source)})
		}
		var res control.ControlMovePreview
		if err := b.Run(c.Context(), control.ControlMovePreviewTimeout, control.ControlMovePreviewCommand, call, &res); err != nil {
			return handoverFailure(b, err, a.Source)
		}
		return output.Encode(c.OutOrStdout(), program.Format(), movePreviewObject(program.Format(), res))
	}
	addHandoverHosts(c, &a.Source, &engine, &a.Target, &targetEngine)
	return c
}

func movePreviewObject(format output.Format, res control.ControlMovePreview) output.Object {
	var stacks, findings, fits []string
	for _, s := range res.Stacks {
		stacks = append(stacks, clitext.Text(format, moveStackLine(s)))
	}
	for _, f := range res.Findings {
		line := f.Level + ": " + f.Text
		if f.Basis != "" {
			line += " Based on " + f.Basis + "."
		}
		findings = append(findings, clitext.Text(format, line))
	}
	for _, f := range res.Fits {
		fits = append(fits, clitext.Text(format, f))
	}
	return output.Object{Fields: []output.Field{
		{Name: "source", Value: clitext.Text(format, moveHostLine(res.Source))},
		{Name: "target", Value: clitext.Text(format, moveHostLine(res.Target))},
		{Name: "stacks", Value: clitext.ListValue(format, stacks, "; ")},
		{Name: "findings", Value: clitext.ListValue(format, findings, " ")},
		{Name: "fits", Value: clitext.ListValue(format, fits, "; ")},
	}}
}

func moveHostLine(h control.ControlMoveHost) string {
	switch h.Reason {
	case "":
		return h.Host + ": ready"
	case control.MoveHostReadOnly:
		return h.Host + ": cannot take part, it gave this station the role read; remove the pairing and invite this station with the role propose"
	case control.MoveHostTooOld:
		return fmt.Sprintf("%s: cannot take part, it runs %s and needs qhost %s or newer", h.Host, cmp.Or(h.Version, "an earlier release"), h.NeedsVersion)
	}
	return h.Host + ": cannot take part, it did not answer (" + cmp.Or(h.Detail, h.Reason) + ")"
}

func moveStackLine(s control.ControlMoveStackView) string {
	line := s.Stack + " (" + s.SourceEngine + "): "
	switch {
	case s.Problem == control.MoveStackUnknown:
		return line + "the source has no such stack"
	case s.Problem == control.MoveStackNoEngine:
		return line + "the source has no such engine for this station"
	case s.Data == nil:
		return line + "unknown, the source did not tell"
	}
	blocked := append([]string(nil), s.Data.Blocks...)
	for _, u := range s.Data.Unchecked {
		if u.Blocker {
			blocked = append(blocked, "not checked: "+u.What)
		}
	}
	if s.Blocked() {
		line += "blocked (" + strings.Join(blocked, ", ") + ")"
	} else {
		line += "no block"
	}
	if len(s.Data.Warnings) > 0 {
		line += ", warnings: " + strings.Join(s.Data.Warnings, ", ")
	}
	return line
}
