package tui

import (
	"context"
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// healthOutputLines is how many lines of the output of a health check the container detail shows.
const healthOutputLines = 5

// stackHealth are the health checks of the containers of one stack, by container name. The list of containers
// carries none, so the read of the list in the stack detail fetches them with the details of each container.
type stackHealth struct {
	stack, engine string
	ctx           context.Context
	byName        map[string]healthRead
}

// healthRead is the health check of one container, or why it could not be read.
type healthRead struct {
	check *control.ContainerHealthCheck
	err   error
}

// beginContainerRead claims the read of the container list. In the stack detail the read also takes the health
// checks of the stack. A read under way that does not take them, or takes those of another stack, is replaced:
// its answer is dropped by the generation.
func (m *Model) beginContainerRead() (probe *stackHealth, ok bool) {
	if r, shown := m.rows[m.chosen]; shown && m.area == areaDetail {
		probe = &stackHealth{stack: r.name, engine: r.engine, ctx: m.engineCtx(r.engine)}
	}
	if m.ct.loading {
		if probe == nil || m.ct.inflight != nil && m.ct.inflight.stack == probe.stack && m.ct.inflight.engine == probe.engine {
			return nil, false
		}
		m.ct.readGen++
	}
	m.ct.loading, m.ct.inflight = true, probe
	return probe, true
}

// read fetches the health checks of the containers of the stack in the list just read; nil without a probe
// or when the list failed. It runs in the command, off the update loop. Reveal is set by the backend: the
// interface shows the command and the output in full.
func (h *stackHealth) read(b Backend, res ContainerList, err error) *stackHealth {
	if h == nil || err != nil {
		return nil
	}
	h.byName = map[string]healthRead{}
	for _, g := range res.Groups {
		if !ownGroupOf(g, h.engine, h.stack) {
			continue
		}
		for _, c := range g.Containers {
			d, err := b.Container(h.ctx, c.Name)
			h.byName[c.Name] = healthRead{d.HealthCheck, err}
		}
	}
	return h
}

// ownGroupOf tells whether g is the own group of the stack, in its engine when engines are told apart.
func ownGroupOf(g control.ContainerGroup, engine, stack string) bool {
	return g.Kind == control.ContainerKindOwn && g.Name == stack && (engine == "" || g.Engine == "" || g.Engine == engine)
}

// hasHealthCheck is false for no check and for the engine's marker of a disabled one.
func hasHealthCheck(hc *control.ContainerHealthCheck) bool {
	return hc != nil && !(len(hc.Test) == 1 && hc.Test[0] == "NONE")
}

// stackContainerLines are the containers of one stack in the stack detail, from the list the Containers area
// reads, each with where its state comes from. The stack is the group of the own kind with its name, in the
// engine of the stack when engines are told apart.
func (m *Model) stackContainerLines(engine, stack string, width int) []string {
	t := m.text
	var out []string
	if m.ct.err != nil {
		out = []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textCardNotRead), width)}
		if !m.ct.loaded {
			return out
		}
	} else if !m.ct.loaded {
		return []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textDetailLoading), width)}
	}
	found := false
	for _, g := range m.ct.groups {
		if !ownGroupOf(g, engine, stack) {
			continue
		}
		for _, c := range g.Containers {
			found = true
			word, tone := m.stateWord(c.State)
			out = append(out, m.pair(detailIndent, c.Name, word, tone, width))
			out = append(out, m.line(detailIndent+2, kittui.StyleHint, c.Image+"  "+m.uptimeText(c.UptimeSeconds), width))
			out = append(out, m.healthSummary(engine, stack, c.Name, width)...)
		}
	}
	if !found {
		out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtNoneOfStack), width)...)
	}
	return out
}

// healthSummary is the origin of the state of one container of the stack detail in two lines: the command of
// its health check and the last result. Until the read of the stack arrived it says loading.
func (m *Model) healthSummary(engine, stack, name string, width int) []string {
	t, indent := m.text, detailIndent+2
	h := m.ct.health
	if h == nil || h.stack != stack || h.engine != engine {
		return []string{m.line(indent, kittui.StyleHint, t.Lookup(textDetailLoading), width)}
	}
	r := h.byName[name]
	switch {
	case r.err != nil:
		return m.wrapped(indent, kittui.StyleFail, m.containerErrorText(r.err), width)
	case !hasHealthCheck(r.check):
		return []string{m.line(indent, kittui.StyleHint, t.Lookup(textCtNoHealth), width)}
	}
	out := []string{m.line(indent, kittui.StyleHint, m.healthCommand(r.check.Test), width)}
	if len(r.check.Results) == 0 {
		return append(out, m.line(indent, kittui.StyleHint, t.Lookup(textCtHcNoResult), width))
	}
	last := r.check.Results[len(r.check.Results)-1]
	first, _, _ := strings.Cut(strings.TrimSpace(last.Output), "\n")
	if first = strings.TrimSpace(first); first != "" {
		first = ": " + first
	}
	return append(out, m.line(indent, resultTone(last), m.resultText(last)+first, width))
}

// healthLines is the origin of the state in the container detail: the command in full, the parameters and the
// last result with its output cut to a few lines.
func (m *Model) healthLines(hc *control.ContainerHealthCheck, width int) []string {
	t := m.text
	if !hasHealthCheck(hc) {
		return []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textCtNoHealth), width)}
	}
	out := m.wrapped(detailIndent, kittui.StyleText, m.healthCommand(hc.Test), width)
	params := t.Lookup(textCtHcParams, m.secsText(hc.IntervalSecs), m.secsText(hc.TimeoutSecs), m.countText(hc.Retries))
	out = append(out, m.line(detailIndent, kittui.StyleHint, params, width))
	if len(hc.Results) == 0 {
		return append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textCtHcNoResult), width))
	}
	last := hc.Results[len(hc.Results)-1]
	out = append(out, m.line(detailIndent, resultTone(last), m.resultText(last), width))
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(last.Output, "\r\n", "\n")), "\n")
	cut := last.Truncated || len(lines) > healthOutputLines
	if len(lines) > healthOutputLines {
		lines = lines[:healthOutputLines]
	}
	if text := strings.Join(lines, "\n"); text != "" {
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleText, text, width)...)
	}
	if cut {
		out = append(out, m.line(detailIndent+2, kittui.StyleHint, t.Lookup(textCtHcCut), width))
	}
	return out
}

// healthCommand shows the test of a health check readably: CMD-SHELL runs through the shell of the container.
func (m *Model) healthCommand(test []string) string {
	if len(test) > 1 {
		switch test[0] {
		case "CMD-SHELL":
			return m.text.Lookup(textCtHcShell, strings.Join(test[1:], " "))
		case "CMD":
			return m.text.Lookup(textCtHcExec, strings.Join(test[1:], " "))
		}
	}
	return m.text.Lookup(textCtHcExec, strings.Join(test, " "))
}

// resultText is the time (local, like the other times of the interface) and the exit code of a result.
func (m *Model) resultText(r control.ContainerHealthResult) string {
	return m.text.Lookup(textCtHcResult, r.End.In(m.loc).Format("2006-01-02 15:04:05"), r.ExitCode)
}

func resultTone(r control.ContainerHealthResult) kittui.TextStyle {
	if r.ExitCode == 0 {
		return kittui.StyleOK
	}
	return kittui.StyleFail
}

// secsText is a duration of the check; zero is the default of the engine.
func (m *Model) secsText(s int64) string {
	if s <= 0 {
		return m.text.Lookup(textCtHcDefault)
	}
	return fmt.Sprintf("%ds", s)
}

func (m *Model) countText(n int) string {
	if n <= 0 {
		return m.text.Lookup(textCtHcDefault)
	}
	return fmt.Sprint(n)
}
