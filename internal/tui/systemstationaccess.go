package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Host > Control stations shows whether the deploy service of a rootless instance of a user who is no administrator
// answers control stations about its stacks, and switches it with `sudo qhost control stacks-access`. The service
// of the system engine and the instances of administrators always answer, so the switch is shown only where there
// is such an instance.

// actStationAccess asks to switch the answer of one such instance.
const actStationAccess kittui.ActionID = "stationaccess"

const formStationAccess formKind = 990

// stationAccess is one instance with a switch of its own.
type stationAccess struct {
	engine string
	on     bool
}

// stationAccessMsg carries a read of the switches; gen drops an answer that was overtaken.
type stationAccessMsg struct {
	gen   int
	items []stationAccess
}

// readStationAccess asks each rootless instance, off the event loop, whether it answers control stations; an instance
// that does not say, or that always answers, has no switch to show.
func (m *Model) readStationAccess() tea.Cmd {
	p := &m.sys.stn
	var engines []string
	for _, e := range m.snap.engines {
		if strings.HasPrefix(e, control.RootlessEngine) {
			engines = append(engines, e)
		}
	}
	p.accessGen++
	b, ok := m.backend.(StationAccessBackend)
	if len(engines) == 0 || !ok {
		p.access = nil
		return nil
	}
	gen, ctx := p.accessGen, m.ctx
	return func() tea.Msg {
		var items []stationAccess
		for _, e := range engines {
			if res, err := b.StationAccess(WithEngine(ctx, e)); err == nil && !res.Always {
				items = append(items, stationAccess{e, res.On})
			}
		}
		return stationAccessMsg{gen: gen, items: items}
	}
}

func (msg stationAccessMsg) applyTo(m *Model) {
	if p := &m.sys.stn; msg.gen == p.accessGen {
		p.access = msg.items
	}
}

// stationAccessLines is the section above the list: one line per instance with its switch.
func (m *Model) stationAccessLines(width int) []string {
	p, t := &m.sys.stn, m.text
	if len(p.access) == 0 {
		return nil
	}
	fields := make([]field, len(p.access))
	for i, a := range p.access {
		word, tone := t.Lookup(textNo), kittui.StyleHint
		if a.on {
			word, tone = t.Lookup(textYes), kittui.StyleWarn
		}
		fields[i] = field{kittui.Escape(a.engine), word, tone}
	}
	out := m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(textStationAccessNote), width)
	return append(append(out, m.fieldLines(fields, width)...), "")
}

// stationAccessHints is the key of the page, shown where an instance has a switch.
func (m *Model) stationAccessHints() []kittui.Hint {
	if len(m.sys.stn.access) == 0 {
		return nil
	}
	return []kittui.Hint{{Action: actStationAccess, Label: textKeyStationAccess, Priority: 3}}
}

// openStationAccess switches the one instance with a switch, or asks which of several.
func (m *Model) openStationAccess() tea.Cmd {
	items := m.sys.stn.access
	switch len(items) {
	case 0:
		return nil
	case 1:
		return m.askStationAccess(items[0].engine)
	}
	choices := make([]kittui.Choice, len(items))
	for i, a := range items {
		choices[i] = kittui.Choice{ID: kittui.ChoiceID(a.engine), Label: dataLabel(a.engine)}
	}
	f := m.newSettingsForm(formStationAccess, textTitleStationAccess,
		[]kittui.FormField{choiceField("engine", textFieldStationEngine, textHintStationEngine, choices, string(choices[0].ID))})
	return m.openForm(f)
}

// submitStationAccess asks about the instance chosen in the form.
func (m *Model) submitStationAccess(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	m.dropForm()
	return m.askStationAccess(string(v["engine"].Choice))
}

// askStationAccess asks to switch the answer of engine to the opposite of what it is now.
func (m *Model) askStationAccess(engine string) tea.Cmd {
	t := m.text
	var on bool
	for _, a := range m.sys.stn.access {
		if a.engine == engine {
			on = !a.on
		}
	}
	word, ask, what := "off", textAskStationAccessOff, textWhatStationAccessOff
	if on {
		word, ask, what = "on", textAskStationAccessOn, textWhatStationAccessOn
	}
	args := []string{"control", "stacks-access", word, "--engine", engine, "--confirm", "--output", "json"}
	m.askSudo(sudoAsk{title: textTitleHostChange, question: t.Lookup(ask, kittui.Escape(engine)), consequence: t.Lookup(what), args: args,
		run: func() tea.Cmd {
			return m.runHost(HostRequest{Args: args}, func(out []byte, err error) tea.Cmd {
				defer zeroAll(out)
				var v struct {
					Engine string `json:"engine"`
					On     bool   `json:"answers_control_stations"`
				}
				if !(sudoRun{out: out}).decode(&v) || v.Engine != engine || v.On != on {
					m.stationFailed(textStationAccessFailed, out, err)
				} else {
					m.result = t.Lookup(textStationAccessDone, kittui.Escape(engine))
				}
				return m.readStationAccess()
			})
		}})
	return nil
}
