package movepreview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/loadrules"
)

// Target is what the target told. Usage is nil when it did not give its load. Engines holds what each asked engine of
// the target can take; an engine the host does not have is in it with nil, one that did not answer is not in it.
// Stacks are the stacks the target listed, nil when it did not.
type Target struct {
	Usage   *control.HostUsageResult
	Stacks  *control.StationStacksResult
	Engines map[string]*control.StationMoveHost
}

// Report is the result of Compare, for control.ControlMovePreview.
type Report struct {
	Findings []control.MoveFinding
	Fits     []control.MoveText
}

func text(rule, format string, args ...any) control.MoveText {
	out := control.MoveText{Rule: rule, Text: fmt.Sprintf(format, args...)}
	for _, a := range args {
		out.Values = append(out.Values, fmt.Sprint(a))
	}
	return out
}

func (r *Report) add(level, rule, topic string, basis control.MoveText, format string, args ...any) {
	r.Findings = append(r.Findings, control.MoveFinding{MoveText: text(rule, format, args...), Topic: topic, Level: level, Basis: basis})
}

func (r *Report) fit(rule, format string, args ...any) {
	r.Fits = append(r.Fits, text(rule, format, args...))
}

// Compare compares the sum of the stacks with the target. The names of the stacks are of the form of one, and
// stacks holds each selected stack, with a nil Data for one the source told nothing about.
func Compare(stacks []control.ControlMoveStackView, t Target) Report {
	r := Report{Findings: []control.MoveFinding{}, Fits: []control.MoveText{}}
	r.engines(stacks, t)
	r.names(stacks, t.Stacks)
	r.load(stacks, t.Usage)
	r.disk(stacks, t)
	r.ports(stacks, t)
	return r
}

func (r *Report) engines(stacks []control.ControlMoveStackView, t Target) {
	for _, engine := range targetEngines(stacks) {
		switch host, asked := t.Engines[engine]; {
		case !asked:
			r.add(control.MoveInfo, "engine-unknown", "docker", basisEngineSilent,
				"Whether the target can take stacks into the engine %s is unknown.", engine)
		case host == nil:
			r.add(control.MoveConflict, "engine-missing", "docker", basisEngines,
				"The target has no engine %s that answers this station.", engine)
		default:
			r.fit("engine", "engine %s: the target has it", engine)
		}
	}
}

// names compares the names of the stacks with those the target engine has already.
func (r *Report) names(stacks []control.ControlMoveStackView, there *control.StationStacksResult) {
	var free []string
	for _, s := range stacks {
		if there != nil && slices.ContainsFunc(there.Stacks, func(o control.StationStack) bool { return o.Name == s.Stack && o.Engine == s.TargetEngine }) {
			r.add(control.MoveConflict, "name-taken", "docker", basisStacks, "The target has a stack %s in the engine %s already.", s.Stack, s.TargetEngine)
			continue
		}
		free = append(free, s.Stack)
	}
	switch {
	case len(free) == 0:
	case there == nil || there.Unanswered || there.More:
		r.add(control.MoveInfo, "name-unknown", "docker", basisStacksPartly, "Whether the target has a stack of the same name already is unknown for %s.", strings.Join(free, ", "))
	case len(free) == len(stacks):
		r.fit("names", "names: the target has no stack of the same name")
	}
}

func targetEngines(stacks []control.ControlMoveStackView) (out []string) {
	seen := map[string]bool{}
	for _, s := range stacks {
		if !seen[s.TargetEngine] {
			seen[s.TargetEngine] = true
			out = append(out, s.TargetEngine)
		}
	}
	return out
}

// sumLoad adds the peaks of the stacks that have them and names the others.
func sumLoad(stacks []control.ControlMoveStackView) (memory, cores float64, days int, missing []string) {
	for _, s := range stacks {
		if s.Data == nil || s.Data.Load == nil {
			missing = append(missing, s.Stack)
			continue
		}
		l := s.Data.Load
		memory, cores, days = memory+float64(l.MemoryBytes), cores+l.CPUCores, max(days, l.Days)
	}
	return memory, cores, days, missing
}

// load compares the added peaks with the memory the target has in use already and with its cores. With a stack
// without a history nothing fits: the sum is only a lower bound then.
func (r *Report) load(stacks []control.ControlMoveStackView, usage *control.HostUsageResult) {
	memory, cores, days, missing := sumLoad(stacks)
	if len(missing) > 0 {
		r.add(control.MoveInfo, "load-unknown", "memory", basisNoHistory,
			"The need for memory and CPU is unknown for %s.", strings.Join(missing, ", "))
	}
	if len(missing) == len(stacks) {
		return
	}
	basis := basisPeaks(days)
	whole := len(missing) == 0
	r.memory(memory, usage, basis, whole)
	r.cpu(cores, usage, basis, whole)
}

func (r *Report) memory(need float64, usage *control.HostUsageResult, basis control.MoveText, whole bool) {
	if usage == nil || usage.Memory == nil || usage.Memory.TotalBytes == 0 {
		r.add(control.MoveInfo, "memory-unknown", "memory", basisNoMemory, "Whether the memory of the target is enough is unknown.")
		return
	}
	have, used := float64(usage.Memory.TotalBytes), float64(usage.Memory.UsedBytes)
	args := []any{loadrules.Size(need), loadrules.Size(have), loadrules.Size(used)}
	switch loadrules.Memory(need+used, have) {
	case loadrules.Over:
		r.add(control.MoveConflict, "memory", "memory", basis, "The selection peaked at %s of memory, the target has %s with %s in use now: it may not be enough.", args...)
	case loadrules.Tight:
		r.add(control.MoveInfo, "memory-tight", "memory", basis, "The selection peaked at %s of memory, the target has %s with %s in use now: it fits with little room.", args...)
	default:
		if whole {
			r.fit("memory", "memory: the selection peaked at %s, the target has %s with %s in use", args...)
		}
	}
}

func (r *Report) cpu(need float64, usage *control.HostUsageResult, basis control.MoveText, whole bool) {
	if usage == nil || usage.Cores <= 0 {
		r.add(control.MoveInfo, "cpu-unknown", "cpu", basisNoCores, "Whether the CPU of the target is enough is unknown.")
		return
	}
	args := []any{fmt.Sprintf("%.1f", need), usage.Cores}
	switch loadrules.CPU(need, float64(usage.Cores)) {
	case loadrules.Over:
		r.add(control.MoveConflict, "cpu", "cpu", basis, "The selection peaked at %s cores, the target has %d: it may be too slow at peak.", args...)
	case loadrules.Tight:
		r.add(control.MoveInfo, "cpu-tight", "cpu", basis, "The selection peaked at %s cores, the target has %d: it fits with little room.", args...)
	default:
		if whole {
			r.fit("cpu", "cpu: the selection peaked at %s cores, the target has %d", args...)
		}
	}
}
