package controlcli

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

func moveObject(format output.Format, m control.ControlMove) output.Object {
	text := func(s string) string { return clitext.Text(format, s) }
	var stacks any
	if clitext.Structured(format) {
		rows := []map[string]any{}
		for _, st := range m.Stacks {
			rows = append(rows, moveRow(format, m, st))
		}
		stacks = rows
	} else {
		var lines []string
		for _, st := range m.Stacks {
			lines = append(lines, text(st.Stack+" ("+st.SourceEngine+"): "+moveStackText(m, st)))
		}
		stacks = strings.Join(lines, "; ")
	}
	return output.Object{Fields: []output.Field{{Name: "id", Value: text(m.ID)}, {Name: "state", Value: text(m.State)}, {Name: "source", Value: text(m.Source)},
		{Name: "target", Value: text(m.Target)}, {Name: "started", Value: clitext.Time(m.Started)}, {Name: "background", Value: m.Background}, {Name: "stacks", Value: stacks}}}
}

// moveRow is a stack of m for a program.
func moveRow(format output.Format, m control.ControlMove, st control.ControlMoveProgress) map[string]any {
	text := func(s string) string { return clitext.Text(format, s) }
	todo := []map[string]any{}
	for _, t := range st.Todo {
		todo = append(todo, map[string]any{"code": t.Code, "values": t.Values})
	}
	return map[string]any{"stack": text(st.Stack), "source_engine": text(st.SourceEngine), "target_engine": text(st.TargetEngine), "step": st.Step,
		"on": text(sideHost(m, st.On)), "result": st.Result, "reason": st.Reason, "reason_on": text(sideHost(m, st.ReasonOn)), "reason_code": text(st.ReasonCode),
		"blocks": st.Blocks, "kept": st.Kept, "handover": st.Handover, "fingerprint": text(st.Fingerprint), "sha256": st.SHA256, "size": st.Size, "received": st.Received,
		"changed": clitext.Time(st.Changed), "code": text(st.Code), "message": text(st.Message), "todo": todo}
}

func moveList(format output.Format, moves []control.ControlMove) output.Collection {
	out := output.Collection{Columns: []string{"id", "state", "source", "target", "started", control.MoveResultMoved, control.MoveResultStays, control.MoveResultDecide, "open"}}
	for _, m := range moves {
		count := map[string]int{}
		for _, st := range m.Stacks {
			count[cmp.Or(st.Result, "open")]++
		}
		out.Rows = append(out.Rows, output.Row{"id": m.ID, "state": m.State, "source": clitext.Text(format, m.Source), "target": clitext.Text(format, m.Target),
			"started": clitext.Time(m.Started), "moved": count["moved"], "stays": count["stays"] + count[control.MoveResultNotBegun], "decide": count["decide"], "open": count["open"]})
	}
	return out
}

func sideHost(m control.ControlMove, side string) string {
	switch side {
	case control.HandoverSource:
		return m.Source
	case control.HandoverTarget:
		return m.Target
	}
	return ""
}

// moveSteps are the steps in words; %[1]s is the source, %[2]s the target.
var moveSteps = map[string]string{
	control.MoveStepWaiting:        "waits for its turn",
	control.MoveStepCheck:          "%[1]s checks whether it can move",
	control.MoveStepStart:          "the handover begins",
	control.MoveStepApproveExport:  "waits for an administrator of %[1]s to approve the export",
	control.MoveStepExport:         "%[1]s exports it",
	control.MoveStepTransfer:       "the archive goes to %[2]s",
	control.MoveStepApproveImport:  "waits for an administrator of %[2]s to approve the import",
	control.MoveStepImport:         "%[2]s imports it",
	control.MoveStepApproveRemoval: "runs on %[2]s, waits for an administrator of %[1]s to approve its removal there",
	control.MoveStepRemoval:        "runs on %[2]s, %[1]s removes it",
	control.MoveStepBack:           "goes back to %[1]s",
	control.MoveStepOver:           "over",
}

var moveResults = map[string]string{
	control.MoveResultMoved:    "runs on %[2]s",
	control.MoveResultStays:    "stays on %[1]s",
	control.MoveResultDecide:   "needs an administrator to look where it runs",
	control.MoveResultNotBegun: "stays on %[1]s, its turn did not come",
}

// moveReasons are the reasons in words; %s is the host they are about.
var moveReasons = map[string]string{
	control.MoveReasonBlocked:       "the move check of %s blocks it",
	control.MoveReasonRefused:       "%s refused a step",
	control.MoveReasonRejected:      "an administrator of %s rejected the proposal",
	control.MoveReasonFailed:        "the work on %s failed, 'qhost stack handover list' there says why",
	control.MoveReasonExpired:       "the handover expired on %s",
	control.MoveReasonEnded:         "the handover was ended on %s",
	control.MoveReasonCancelled:     "the move was cancelled",
	control.MoveReasonNoAnswer:      "%s gave no valid answer for too long",
	control.MoveReasonMismatch:      "the hosts name different keys or archives",
	control.MoveReasonImportBroke:   "the import broke off on %s",
	control.MoveReasonForgotten:     "%s does not know the handover any more",
	control.MoveReasonBoth:          "it may run on both hosts",
	control.MoveReasonNotStarted:    "%s could not start it again",
	control.MoveReasonHeldBack:      "%s keeps it stopped, since the other host could have it",
	control.MoveReasonOtherHandover: "another handover of it is open on %s",
	control.MoveReasonNotCoupled:    "this control station is not coupled to both hosts any more",
}

// moveStackText says in words how st stands.
func moveStackText(m control.ControlMove, st control.ControlMoveProgress) string {
	words := moveSteps[st.Step]
	if st.Result != "" {
		words = moveResults[st.Result]
	}
	if strings.Contains(words, "%") {
		words = fmt.Sprintf(words, m.Source, m.Target)
	}
	if st.Step == control.MoveStepTransfer && st.Received > 0 && st.Size > 0 {
		words += fmt.Sprintf(" (%d %%)", st.Received*100/st.Size)
	}
	if st.Kept {
		words += ", " + m.Source + " keeps it, stopped"
	}
	if why := moveReasons[st.Reason]; why != "" && st.Result != control.MoveResultNotBegun {
		if strings.Contains(why, "%s") {
			why = fmt.Sprintf(why, cmp.Or(sideHost(m, st.ReasonOn), "a host"))
		}
		words += ": " + why
	}
	var more []string
	if len(st.Blocks) > 0 {
		more = append(more, strings.Join(st.Blocks, ", "))
	}
	if st.ReasonCode != "" {
		more = append(more, st.ReasonCode)
	}
	if len(more) > 0 {
		words += " (" + strings.Join(more, ", ") + ")"
	}
	if st.Message != "" {
		words += ". It is tried again: " + st.Message
	}
	return words
}

// moveAdvice says what a person does now, for each stack that needs one.
func moveAdvice(b Backend, m control.ControlMove) (out []string) {
	for _, st := range m.Stacks {
		if step := moveStackAdvice(m, st); step != "" {
			out = append(out, st.Stack+": "+step)
		}
		for _, t := range st.Todo {
			out = append(out, st.Stack+": "+moveTodoText(m, t))
		}
	}
	if m.State == control.MoveOver {
		return out
	}
	if b.Own() {
		return append(out, "Your own control station has no service: the move goes on only while '"+moveLine("continue", m)+"' runs.")
	}
	return append(out, "The host service goes on by itself, also after a restart. '"+moveLine("show", m)+"' shows how far it is.")
}

func moveStackAdvice(m control.ControlMove, st control.ControlMoveProgress) string {
	const approve = "decides with 'sudo qhost proposal approve <id>' there; 'qhost proposal list' there shows the id. "
	switch {
	case st.Step == control.MoveStepApproveExport:
		return "an administrator of " + m.Source + " " + approve + "Compare the fingerprint of the key with 'qhost stack handover list' on " + m.Target + " before: " +
			st.Fingerprint + ". From then on the stack stands still until its handover is over."
	case st.Step == control.MoveStepApproveImport:
		return "an administrator of " + m.Target + " " + approve + "Compare the SHA-256 checksum of the archive with 'qhost stack handover list' on " + m.Source + " before: " + st.SHA256 + "."
	case st.Step == control.MoveStepApproveRemoval:
		return "an administrator of " + m.Source + " " + approve + "Without it the stack stays there, stopped."
	case st.Result == control.MoveResultDecide:
		known := "'qhost stack handover list' on both hosts shows what they know. "
		if st.Handover != "" {
			known += "The handover is " + st.Handover + ". "
		}
		return "find out where the stack runs. " + known + "Start it on " + m.Source + " with 'sudo qhost stack start " + st.Stack + "' only when it does not run on " + m.Target + "."
	case st.Kept && st.SourceEngine == control.EngineSystem:
		return "remove the old copy with 'sudo qhost stack remove " + st.Stack + "' on " + m.Source + "."
	}
	return ""
}

// moveTodoText is what is left to do outside of qhost in words.
func moveTodoText(m control.ControlMove, t control.MoveTodo) string {
	values := strings.Join(t.Values, ", ")
	switch t.Code {
	case control.MoveTodoDNS:
		return "point the DNS records that lead to it at " + values + "."
	case control.MoveTodoPorts:
		return "whoever reaches it by an address of " + m.Source + " now uses " + m.Target + ", and a firewall in front of that host has to let these ports through: " + values + "."
	case control.MoveTodoOldCopy:
		return "remove the old copy in the engine " + values + " on " + m.Source + " by hand; 'qhost help stack-move' says how."
	}
	return t.Code + ": " + values
}
