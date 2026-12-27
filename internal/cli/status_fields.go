package cli

import (
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// engineFields flattens the engine part into scalar fields, which every output format can carry. The stack
// folders and stacks carry the engine of the deploy service that was asked.
func engineFields(engine string, e control.EngineStatus) []output.Field {
	var out []output.Field
	if !e.LastPoll.IsZero() {
		out = append(out, output.Field{Name: "last_poll", Value: e.LastPoll.UTC().Format(time.RFC3339)})
	}
	for _, f := range [][2]string{{"poll_error", e.PollError}, {"note", e.Note}, {"head", e.Head}, {"remote_head", e.RemoteHead}} {
		if f[1] != "" {
			out = append(out, output.Field{Name: f[0], Value: f[1]})
		}
	}
	return append(out, entryFields("", engine, e)...)
}

// entryFields flattens the stack folders and stacks of the engine part. The keys start with prefix, which is
// empty for the deploy service of the system engine and instance.<user>. for an instance, so that one name
// never stands for two engines.
func entryFields(prefix, engine string, e control.EngineStatus) []output.Field {
	out := append(sourceFields(prefix, engine, e.Sources), heldFields(prefix, e)...)
	for i, s := range e.Stacks {
		// The entry that stands for a name keeps the short key; another source's entry of it carries its source.
		p := prefix + "stack." + s.Name + "."
		if !control.Primary(e.Stacks, i) {
			p = prefix + "source." + s.Source + ".stack." + s.Name + "."
		}
		out = append(out, output.Field{Name: p + "engine", Value: engine}, output.Field{Name: p + "source", Value: s.Source},
			output.Field{Name: p + "deployed", Value: s.Deployed}, output.Field{Name: p + "pending", Value: s.Pending})
		if s.ActiveRun != "" {
			out = append(out, output.Field{Name: p + "active_run", Value: s.ActiveRun})
		}
		if s.Busy != "" {
			out = append(out, output.Field{Name: p + "busy", Value: s.Busy})
		}
		if s.LastRun != "" {
			out = append(out, output.Field{Name: p + "last_run", Value: s.LastRun})
		}
		out = append(out, findingsField(p, s.Findings)...)
		out = append(out, imageFields(p, s.Images)...)
		if s.Removed {
			out = append(out, output.Field{Name: p + "removed", Value: true})
		}
		if s.Paused != nil {
			out = append(out, output.Field{Name: p + "paused",
				Value: "since " + s.Paused.Since.UTC().Format(time.RFC3339) + ", run " + s.Paused.Run})
		}
		if s.OperatorPause != nil {
			out = append(out, output.Field{Name: p + "operator_pause", Value: "since " + s.OperatorPause.Since.UTC().Format(time.RFC3339)})
		}
		if s.Pinned != nil {
			out = append(out, output.Field{Name: p + "pinned", Value: "since " + s.Pinned.Since.UTC().Format(time.RFC3339)})
		}
		if s.Stopped != nil {
			out = append(out, output.Field{Name: p + "stopped", Value: "since " + s.Stopped.Since.UTC().Format(time.RFC3339)})
		}
		if o := s.StoppedOutside; o != nil {
			out = append(out, output.Field{Name: p + "stopped_outside", Value: outsideStatus(s.Name, o)})
		}
		if r := s.Repair; r != nil {
			out = append(out, output.Field{Name: p + "repair", Value: repairText(r)})
		}
		out = append(append(out, notReadyFields(p, s)...), updateFields(p, s)...)
		out = append(out, lastWindowFields(p, s)...)
	}
	return out
}

// sourceFields flattens the stack folders of the engine part.
func sourceFields(prefix, engine string, sources []control.SourceStatus) []output.Field {
	var out []output.Field
	for _, src := range sources {
		p := prefix + "source." + src.ID + "."
		out = append(out, output.Field{Name: p + "path", Value: src.Path}, output.Field{Name: p + "engine", Value: engine},
			output.Field{Name: p + "kind", Value: src.Kind})
		if !src.LastPoll.IsZero() {
			out = append(out, output.Field{Name: p + "last_poll", Value: src.LastPoll.UTC().Format(time.RFC3339)})
		}
		for _, f := range [][2]string{{"poll_error", src.PollError}, {"note", src.Note}, {"git_unsafe", src.GitUnsafe}, {"head", src.Head}, {"remote_head", src.RemoteHead}} {
			if f[1] != "" {
				out = append(out, output.Field{Name: p + f[0], Value: f[1]})
			}
		}
		// Only the system engine checks .git, and source secure is for its folders alone.
		if src.GitUnsafe != "" && prefix == "" {
			out = append(out, output.Field{Name: p + "git_unsafe_fix", Value: "sudo qhost source secure " + src.Path})
		}
		if src.Unreadable != "" {
			out = append(out, output.Field{Name: p + "state", Value: "unreadable: " + src.Unreadable})
		}
	}
	return out
}

// heldFields names, per source, the new stacks a limit holds back.
func heldFields(prefix string, e control.EngineStatus) []output.Field {
	var out []output.Field
	for _, src := range e.Sources {
		if src.Held != nil {
			out = append(out, output.Field{Name: prefix + "source." + src.ID + ".held", Value: heldText(*src.Held, e.Limits) + "; " + decideHint})
		}
	}
	return out
}

// updateFields are the observation time and the locked versions of a stack, as far as it has them.
func updateFields(p string, s control.StackStatus) []output.Field {
	var out []output.Field
	if o := s.Observe; o != nil {
		out = append(out, output.Field{Name: p + "observe", Value: "until " + o.Until.UTC().Format(time.RFC3339) + ", update " + o.Commit})
		if !o.Since.IsZero() {
			out = append(out, output.Field{Name: p + "observe_since", Value: o.Since.UTC().Format(time.RFC3339)})
		}
		for _, f := range [][2]string{{"run", o.Run}, {"variable", o.Variable}, {"from_version", o.FromVersion}, {"to_version", o.ToVersion}} {
			if f[1] != "" {
				out = append(out, output.Field{Name: p + "observe_" + f[0], Value: f[1]})
			}
		}
	}
	if len(s.FailedVersions) > 0 {
		out = append(out, output.Field{Name: p + "failed_versions", Value: control.FailedVersionsText(s.FailedVersions)})
	}
	return out
}

// repairText is the repair state as one line: halted since when, or the attempts made and the next one due.
func repairText(r *control.RepairInfo) string {
	text := fmt.Sprintf("%d of %d attempts", r.Attempts, r.Max)
	if r.Halted != nil {
		return "halted since " + r.Halted.Since.UTC().Format(time.RFC3339) + " after " + text
	}
	if !r.Next.IsZero() {
		text += ", next " + r.Next.UTC().Format(time.RFC3339)
	}
	return text
}
