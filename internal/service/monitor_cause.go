package service

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// maxFindingName bounds the names of a finding in characters, below the limit in bytes of the engine state.
const maxFindingName = 60

// heldEvent is an event of the evaluation in progress. container is the failed container to diagnose before
// the event goes out, nil for none.
type heldEvent struct {
	ev        MonitorEvent
	container *docker.Container
}

// opened reports the new failure f of a stack. The container it names is diagnosed by release.
func (m *containerMonitor) opened(now time.Time, name string, f engine.Failure, cs []docker.Container, failed []string) {
	m.noteFailed(now, name, f, cs, failed)
	m.emit(m.cur, MonitorEvent{Stack: name, Kind: f.Kind, Container: f.Container,
		Cause: m.events.cause(now, cs, failed, f.Container), RepairHalted: repairHalted(m.cur.State.Stacks[name].Repair), Since: f.Since, Time: now.UTC()})
	i := slices.IndexFunc(cs, func(c docker.Container) bool {
		return slices.Contains(failed, c.ID) && maskControl(c.Name) == f.Container
	})
	if i >= 0 && len(m.held) > 0 {
		m.held[len(m.held)-1].container = &cs[i]
	}
}

// diagnoseShare is how long the diagnoses use the stacks one of them read.
const diagnoseShare = 2 * time.Second

// diagnoseWorkers bounds the diagnoses at a time: an outage of the engine fails every stack at once.
const diagnoseWorkers = 32

// release diagnoses the failures the evaluation found side by side and then sends its events in their order.
// It runs before the repair attempts, because a restart takes the state and the healthcheck results away.
func (m *containerMonitor) release(ctx context.Context) {
	held := m.held
	m.holding, m.held = false, nil
	var wg sync.WaitGroup
	free := make(chan struct{}, diagnoseWorkers)
	for i := range held {
		if held[i].container != nil {
			free <- struct{}{}
			wg.Go(func() {
				defer func() { <-free }()
				m.explain(ctx, &held[i])
			})
		}
	}
	wg.Wait()
	if len(held) == 0 {
		return
	}
	if err := m.Engine.Together(func() { m.recordCauses(held) }); err != nil {
		m.Log.Warn("container monitor cannot store its record", "error", err)
	}
	for _, h := range held {
		m.Hook(h.ev)
	}
}

func (m *containerMonitor) recordCauses(held []heldEvent) {
	for _, h := range held {
		ev := h.ev
		if h.container == nil || (ev.Cause == "" && ev.Finding == nil) {
			continue
		}
		if _, err := m.Engine.RecordFailureCause(ev.Stack, engine.Failure{Kind: ev.Kind, Container: ev.Container,
			Since: ev.Since, Cause: ev.Cause, Finding: ev.Finding}); err != nil {
			m.Log.Warn("container monitor cannot store its record", "stack", ev.Stack, "error", err)
		}
	}
}

// explain fills the cause and the finding of a failure from Docker. A failed reading is a line of the service
// log; the event goes out without a finding.
func (m *containerMonitor) explain(ctx context.Context, h *heldEvent) {
	if m.Diagnose == nil {
		return
	}
	f, err := m.Diagnose(ctx, h.ev.Stack, *h.container)
	if err != nil {
		m.Log.Warn("the cause of a container failure cannot be read", "stack", h.ev.Stack, "container", h.ev.Container, "error", err)
		return
	}
	if f.State == "running" && f.ExitCode == 0 {
		f.ExitCode = m.events.exitCode(m.Clock.Now(), h.container.ID)
	}
	if f.OOMKilled && h.ev.Cause == "" {
		h.ev.Cause = notifier.CauseOOM
	}
	if h.ev.Cause == "" {
		h.ev.Cause = f.Resources.Cause()
	}
	h.ev.Finding = &f
}

// takeExit keeps the exit code of a die event. The caller holds the lock.
func (e *monitorEvents) takeExit(ev docker.Event, now time.Time) {
	code, err := strconv.Atoi(ev.Attributes["exitCode"])
	if err != nil {
		return
	}
	maps.DeleteFunc(e.exits, func(_ string, r exitRecord) bool { return now.Sub(r.at) > restartWindow })
	if e.exits == nil {
		e.exits = map[string]exitRecord{}
	}
	if len(e.exits) < maxOOMRecords {
		e.exits[ev.ActorID] = exitRecord{now, code}
	}
}

// exitCode returns the code the container last exited with within restartWindow, 0 when none is known.
func (e *monitorEvents) exitCode(now time.Time, id string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r, ok := e.exits[id]; ok && now.Sub(r.at) <= restartWindow {
		return r.code
	}
	return 0
}

// containerDiagnoser is the optional part of a Deployer that reads why a container failed. Its text is
// unredacted.
type containerDiagnoser interface {
	DiagnoseContainer(ctx context.Context, id, stackDir string) (engine.ContainerFinding, error)
}

// failureDiagnosis returns the diagnosis of the monitor: what d reads, with the secrets of the stack replaced
// and the text bounded. The secrets are read first, so they are known even when no run registered them yet.
func failureDiagnosis(d engine.Deployer, set *sourceSet, book *secretBook) func(context.Context, string, docker.Container) (engine.ContainerFinding, error) {
	g, ok := d.(containerDiagnoser)
	if !ok {
		return nil
	}
	// The failures of one reading ask within a moment, so they share one look at the stacks.
	var mu sync.Mutex
	var owned map[string]stacks.Stack
	var read time.Time
	find := func(stack string) (stacks.Stack, bool) {
		mu.Lock()
		defer mu.Unlock()
		if owned == nil || time.Since(read) > diagnoseShare {
			owned, read = map[string]stacks.Stack{}, time.Now()
			for _, ref := range set.resolve().owned {
				owned[ref.st.Name] = ref.st
			}
		}
		st, ok := owned[stack]
		return st, ok
	}
	return func(ctx context.Context, stack string, c docker.Container) (engine.ContainerFinding, error) {
		dir := ""
		if st, ok := find(stack); ok {
			book.register(st)
			if abs, err := filepath.Abs(st.Dir); err == nil {
				dir = abs
			}
		}
		f, err := g.DiagnoseContainer(ctx, c.ID, dir)
		if err != nil {
			return f, err
		}
		f.Service = c.Labels[serviceLabel]
		if f.Service == "" {
			f.Service = c.Name
		}
		return cleanFinding(f, func(s string) string { return book.apply(stack, s) }), nil
	}
}

// cleanFinding redacts the text of f before it is cut, so no part of a secret is left, and reduces it to
// printable characters.
func cleanFinding(f engine.ContainerFinding, redact func(string) string) engine.ContainerFinding {
	clean := func(s string) string { return clipRunes(strings.TrimSpace(maskControl(s)), engine.MaxFindingText) }
	f.Service, f.State, f.Health = clipRunes(clean(f.Service), maxFindingName), clipRunes(clean(f.State), maxFindingName), clipRunes(clean(f.Health), maxFindingName)
	for i, p := range f.Probes {
		f.Probes[i].Output = clean(strings.Join(strings.Fields(redact(p.Output)), " "))
	}
	lines := strings.Split(redact(strings.Join(f.Lines, "\n")), "\n")
	f.Lines = nil
	for _, l := range lines[max(len(lines)-engine.MaxFindingLines, 0):] {
		if l = clean(strings.ReplaceAll(strings.TrimSuffix(l, "\r"), "\t", " ")); l != "" {
			f.Lines = append(f.Lines, l)
		}
	}
	return f
}

// clipRunes keeps the first n characters of s.
func clipRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-3]) + "..."
	}
	return s
}

// findingAttrs are the values of a finding for the service log.
func findingAttrs(f *engine.ContainerFinding) []any {
	if f == nil {
		return nil
	}
	out := []any{"state", f.State, "exit_code", f.ExitCode, "oom_killed", f.OOMKilled, "restarts", f.Restarts}
	if len(f.Probes) > 0 {
		var probes []string
		for _, p := range f.Probes {
			probes = append(probes, "exit code "+strconv.Itoa(p.ExitCode)+": "+p.Output)
		}
		out = append(out, "healthcheck", strings.Join(probes, " | "))
	}
	if r := f.Resources.Lines(); len(r) > 0 {
		out = append(out, "resources", strings.Join(r, " "))
	}
	if len(f.Lines) > 0 {
		out = append(out, "last_log_lines", strings.Join(f.Lines, " | "))
	}
	return out
}

func (s *sourceSet) RecordFailureCause(name string, f engine.Failure) (bool, error) {
	return routed(s, name, func(e *engine.Engine) (bool, error) { return e.RecordFailureCause(name, f) })
}
