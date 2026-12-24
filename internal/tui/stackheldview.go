package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// heldPageView draws the view: what waits since when and why, what the person can do, and the list with a tick per
// stack.
func (m *Model) heldPageView(v *heldView, width, height int) string {
	t := m.text
	lines := []string{m.line(detailMargin, kittui.StyleActive, t.Lookup(textHeldTitle, m.heldPlace(v.src)), width)}
	if !v.read.loaded {
		lines = append(lines, m.partLines(v.read, width)...)
		if v.res.Source == "" {
			return strings.Join(lines, "\n")
		}
	}
	src := v.src
	src.Held = &v.res.HeldInfo
	facts := plural(t, v.res.Count, textHeldSinceOne, textHeldSince) + " " + m.stamp(v.res.Since.In(m.loc)) + "."
	lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, strings.TrimSpace(facts+" "+m.heldLimits(src)), width)...)
	lines = append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textHeldHint), width)...)
	if v.res.Truncated {
		lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, t.Lookup(textHeldCut, len(v.res.Stacks), v.res.Count), width)...)
	}
	lines = append(lines, "")
	view := m.listView(v.list, width, max(height-len(lines), 1), len(lines))
	out := strings.Split(strings.Join(append(lines, view), "\n"), "\n")
	return strings.Join(out[:min(len(out), height)], "\n")
}

// heldTyped gives a key to the list; enter and a second click tick the marked stack, as there is nothing to open.
func (m *Model) heldTyped(v *heldView, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	open, handled := v.list.Update(msg)
	if open != "" {
		v.list.Act(actToggle)
	}
	return nil, handled
}

// heldAction acts on the keys of the view.
func (m *Model) heldAction(id kittui.ActionID) (tea.Cmd, bool) {
	switch id {
	case actHeld:
		return m.openNextHeld()
	case actAdmit:
		return m.askAdmit(false), true
	case actAdmitAll:
		return m.askAdmit(true), true
	case actEdit:
		return m.raiseLimit(), true
	}
	return nil, false
}

// heldBack is esc in the view: it clears a search, then leaves the view, which changes nothing.
func (m *Model) heldBack(v *heldView, msg tea.KeyPressMsg) {
	if _, handled := v.list.Update(msg); !handled {
		v.open = false
	}
}

// heldButtons are the decisions of the view, the ticked stacks first where some are ticked.
func (m *Model) heldButtons(v *heldView) []kittui.Hint {
	if v.res.Source == "" {
		return nil
	}
	var out []kittui.Hint
	if len(v.list.Ticked()) > 0 {
		out = append(out, pageButton(actAdmit, textKeyAdmit))
	}
	out = append(out, pageButton(actAdmitAll, textKeyAdmitAll), pageButton(actEdit, textKeyRaise))
	if len(m.heldSources()) > 1 {
		out = append(out, pageButton(actHeld, textKeyHeldNext))
	}
	return out
}

// heldFooter are the keys of the view.
func (m *Model) heldFooter(v *heldView, nav []kittui.Hint) []kittui.Hint {
	own := append(m.heldButtons(v), kittui.Hint{Action: actToggle, Label: textKeyTick, Priority: 1},
		kittui.Hint{Action: actBack, Label: textKeyHeldLeave, Priority: 1})
	if v.list.Query() != "" {
		own = own[:len(own)-1]
	}
	return m.listFooter(v.list, len(v.res.Stacks), textKeyTick, own, nav)
}

// heldListHint is the key of the view under the list of stacks.
func (m *Model) heldListHint() []kittui.Hint {
	if len(m.heldSources()) == 0 {
		return nil
	}
	return []kittui.Hint{{Action: actHeld, Label: textKeyHeld, Priority: 1}}
}
