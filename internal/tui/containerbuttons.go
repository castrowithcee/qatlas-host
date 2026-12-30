package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// containerButtons are the actions of the Containers list and detail that the marked or open container
// allows now, in the order of their weight. A group row has none but taking over a foreign project.
func (m *Model) containerButtons() []kittui.Hint {
	if m.admShown() {
		return m.multiButtons()
	}
	var out []kittui.Hint
	if state, ok := m.containerState(); ok {
		out = append(out, kittui.Hint{Action: actContainerLogs, Label: textKeyLog})
		if state == control.ContainerStopped || state == control.ContainerFinished {
			out = append(out, kittui.Hint{Action: actStackStart, Label: textKeyStart})
		} else {
			out = append(out, kittui.Hint{Action: actStackRestart, Label: textKeyRestart}, kittui.Hint{Action: actStackStop, Label: textKeyStop})
		}
	} else if m.ctv.open {
		// The detail is not read yet: the log needs no state.
		out = append(out, kittui.Hint{Action: actContainerLogs, Label: textKeyLog})
	}
	if len(m.adoptHints()) > 0 {
		out = append(out, kittui.Hint{Action: actAdd, Label: textKeyAdopt})
	}
	return out
}

// containerState is the state of the open container, or of the one the list marks; ok is false on a group row
// and while the detail is not read.
func (m *Model) containerState() (string, bool) {
	if m.ctv.open {
		return m.ctv.detail.State, m.ctv.loaded && m.ctv.err == nil
	}
	ref, ok := m.ctSelected()
	if !ok {
		return "", false
	}
	for _, c := range m.ct.groups {
		if len(m.ct.secs) > 0 && ctGroupEngine(c) != ref.engine {
			continue
		}
		for _, s := range c.Containers {
			if s.Name == ref.name {
				return s.State, true
			}
		}
	}
	return "", false
}
