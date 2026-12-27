package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// netbirdState is what the interface knows of NetBird, next to Tailscale in the Network area. Like Tailscale it only
// reads: the interface of the client and the state file of the recipes, neither of which needs root or Docker.
type netbirdState struct {
	// src reads NetBird; nil reads nothing, as in tests.
	src     func(context.Context) (recipe.NetbirdStatus, error)
	reading bool
	loaded  bool
	st      recipe.NetbirdStatus
	err     error
}

type netbirdMsg struct {
	st  recipe.NetbirdStatus
	err error
}

func readNetbirdSystem(context.Context) (recipe.NetbirdStatus, error) {
	return recipe.ReadNetbird(recipe.SystemNetbird())
}

func (m *Model) readNetbird() tea.Cmd {
	src, ctx := m.nb.src, m.ctx
	if src == nil || m.nb.reading {
		return nil
	}
	m.nb.reading = true
	return func() tea.Msg {
		st, err := src(ctx)
		return netbirdMsg{st, err}
	}
}

func (msg netbirdMsg) applyTo(m *Model) {
	m.nb.reading = false
	if msg.err != nil {
		m.nb.err = msg.err
		return
	}
	m.nb.st, m.nb.loaded, m.nb.err = msg.st, true, nil
	if m.areaHidden(m.area) {
		m.area, m.ov.from = areaOverview, ""
	}
}

// netbirdShown reports whether NetBird is on the host: set up by qhost or running without it.
func (m *Model) netbirdShown() bool {
	return m.nb.loaded && m.nb.st.State != recipe.NetbirdAbsent
}

// netbirdPanel draws the panel of NetBird: the state, what it means and what qhost sees.
func (m *Model) netbirdPanel(width int) []string {
	t, s := m.text, m.nb.st
	// The body says connected itself, so the note stands only where it adds that.
	note, body := t.Lookup(textNbStWaiting), textNbWaiting
	switch {
	case s.State == recipe.NetbirdConnected && s.Led:
		note, body = "", textNbConnected
	case s.State == recipe.NetbirdConnected:
		note, body = t.Lookup(textNetStConnected), textNbForeign
	}
	return m.framed(t.Lookup(textNetNetbird), note, width, 0, func(w int) []string {
		out := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(body), w)
		var rows []string
		if s.Led && s.Server != "" {
			rows = append(rows, t.Lookup(textNbServer)+": "+s.Server)
		}
		if len(s.Addresses) > 0 {
			addrs := make([]string, len(s.Addresses))
			for i, a := range s.Addresses {
				addrs[i] = a.String()
			}
			rows = append(rows, t.Lookup(textNetAddresses)+": "+strings.Join(addrs, ", "))
		}
		if len(rows) > 0 {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleText, strings.Join(rows, "\n"), w)...)
		}
		if m.nb.err != nil {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textNetReadFailed), w)...)
		}
		return out
	})
}
