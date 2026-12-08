package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Network section of the stack detail shows where the join of the stack to its proxy network is held, as
// 'qhost stack network show' says it. The detail only reads it, when it opens and on reload.

// networkState is the join of the stack shown.
type networkState struct {
	part
	res control.StackNetworkResult
}

type networkMsg struct {
	stack string
	gen   int
	res   control.StackNetworkResult
	err   error
}

// readNetwork reads the join of the stack shown; a read under way is not asked twice. A backend without it
// shows no section.
func (m *Model) readNetwork() tea.Cmd {
	d := &m.detail
	b, ok := m.backend.(NetworkBackend)
	if !ok || d.stack == "" || d.net.loading {
		return nil
	}
	d.net.loading = true
	ctx, stack, gen := m.engineCtx(d.engine), d.stack, d.gen
	return func() tea.Msg {
		res, err := b.StackNetwork(ctx, stack)
		return networkMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

func (msg networkMsg) applyTo(m *Model) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.net.loading = false
	if d.net.err = msg.err; msg.err != nil {
		d.net.loaded, d.net.res = false, control.StackNetworkResult{}
		return
	}
	d.net.loaded, d.net.res = true, msg.res
}

// networkSection is the framed Network section, nil while the join is not read or the service gave no state.
// A failed read shows its error, as the other sections do.
func (m *Model) networkSection(width int) []string {
	n := &m.detail.net
	if n.err == nil && (!n.loaded || n.res.State == "") {
		return nil
	}
	return m.framed(m.text.Lookup(textDetailNetwork), "", width, 0, m.networkLines)
}

func (m *Model) networkLines(width int) []string {
	n := &m.detail.net
	if note, ready := m.partNote(n.part, width); !ready {
		return note
	}
	t, res := m.text, n.res
	hint := func(text string) []string { return m.wrapped(detailIndent, kittui.StyleHint, text, width) }
	var out []string
	switch res.State {
	case control.NetworkStateFile:
		out = append(out, m.pair(detailIndent, res.Network, t.Lookup(textNetFile), kittui.StyleOK, width))
	case control.NetworkStateCompose:
		out = append(out, m.pair(detailIndent, res.Network, t.Lookup(textNetCompose), kittui.StyleOK, width))
		out = append(out, hint(t.Lookup(textNetComposeNote))...)
	default:
		out = hint(t.Lookup(textNetNone))
	}
	if len(res.Services) > 0 {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textNetServices, strings.Join(res.Services, ", ")), width)...)
	}
	if res.File != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textNetPath, res.File), width)...)
	}
	if res.Problem != "" {
		out = append(out, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textNetProblem, res.Problem), width)...)
	}
	if res.Note != "" {
		out = append(out, hint(res.Note)...)
	}
	if res.Lines != "" {
		out = append(out, hint(t.Lookup(textNetLines))...)
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleText, strings.TrimRight(res.Lines, "\n"), width)...)
	}
	return out
}
