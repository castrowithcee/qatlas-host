package controlview

import (
	"fmt"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The panel Stacks of the view of a coupled host lists the stacks the host reported, and its keys propose restart,
// update and deploy of one of them. The keys are those of the same actions in Deployment > Stacks.

// stackStates are the words and the tones of the states of a stack.
var stackStates = map[string]struct {
	word kittui.TextID
	tone kittui.TextStyle
}{
	control.StationStackRunning:     {textStateRunning, kittui.StyleOK},
	control.StationStackPending:     {textStatePending, kittui.StyleWarn},
	control.StationStackFailing:     {textCtlStFailing, kittui.StyleFail},
	control.StationStackBlocked:     {textCtlStBlocked, kittui.StyleWarn},
	control.StationStackStopped:     {textStateStopped, kittui.StyleHint},
	control.StationStackPaused:      {textStatePaused, kittui.StyleHint},
	control.StationStackBusy:        {textCtlStBusy, kittui.StyleWarn},
	control.StationStackRemoved:     {textStateRemoved, kittui.StyleHint},
	control.StationStackNotDeployed: {textStateNotDeployed, kittui.StyleHint},
}

// stackWord is the state of a stack in words and its tone; a state this version does not know shows as it came.
func (m *View) stackWord(state string) (string, kittui.TextStyle) {
	if s, ok := stackStates[state]; ok {
		return m.Text().Lookup(s.word), s.tone
	}
	return kittui.Escape(state), kittui.StyleHint
}

// failingCell is the cell of the list for the stacks of a host in the state failing: "not available" where the host
// gave no stacks, and a number that stands out only above zero.
func (m *View) failingCell(h control.HostEntry) string {
	if !h.Stacks.Available {
		return m.Text().Lookup(textCtlNotAvail)
	}
	return fmt.Sprint(h.Stacks.Value.Failing)
}

// failingTone warns in a cell of the column of failing stacks that names at least one.
func failingTone(text kittui.Translator) func(string) kittui.TextStyle {
	return func(cell string) kittui.TextStyle {
		switch cell {
		case text.Lookup(textCtlNotAvail):
			return kittui.StyleHint
		case "0":
			return kittui.StyleText
		}
		return kittui.StyleFail
	}
}

// engineTag is the engine of a stack as it is shown: empty for the system engine, which needs no mark.
func engineTag(engine string) string {
	if engine == "" || engine == control.EngineSystem {
		return ""
	}
	return engine
}

// stackVersions is the versions of a stack in one line: a lone variable without its name, several by name.
func (m *View) stackVersions(s control.StationStack) string {
	t := m.Text()
	parts := make([]string, len(s.Versions))
	for i, v := range s.Versions {
		parts[i] = v.Version
		if v.Update != "" {
			parts[i] += ", " + t.Lookup(textCtlStUpdateTo, v.Update)
		}
		if len(s.Versions) > 1 {
			parts[i] = v.Variable + " " + parts[i]
		}
	}
	return strings.Join(parts, "; ")
}

// controlStackPanel is the panel Stacks; a station that may only read is told how to get the role to propose.
func (m *View) controlStackPanel(h control.HostEntry, w int) []string {
	out := m.controlStackLines(h, w)
	if h.Stacks.Available && len(h.Stacks.Value.Stacks) > 0 && !canPropose(h) {
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, m.Text().Lookup(textCtlStReadRole), w)...)
	}
	return out
}

// controlStackLines is the stacks of the panel: a note where the host gives none, else one block per stack.
func (m *View) controlStackLines(h control.HostEntry, w int) []string {
	t, s := m.Text(), h.Stacks
	switch {
	case h.State != control.HostReachable && !s.Available:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlStNoAnswer), w)
	case !s.Available:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlStOld), w)
	case len(s.Value.Stacks) == 0:
		out := m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlStNone), w)
		return append(out, m.controlStackNotes(s.Value, w)...)
	}
	var out []string
	for _, st := range s.Value.Stacks {
		out = append(out, m.controlStackBlock(st, w)...)
	}
	if a := m.props.direct.allowed; a.Unanswered || a.More {
		out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textCtlStDirectPartly), w)...)
	}
	return append(out, m.controlStackNotes(s.Value, w)...)
}

// controlStackNotes say that the list is not complete.
func (m *View) controlStackNotes(s control.HostStacks, w int) []string {
	t := m.Text()
	var out []string
	for _, n := range []struct {
		on bool
		id kittui.TextID
	}{{s.Unanswered, textCtlStUnanswered}, {s.More, textCtlStMore}} {
		if n.on {
			out = append(append(out, ""), m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(n.id), w)...)
		}
	}
	return out
}

// controlStackBlock is one stack: its name, engine and state, below it the versions and the last run. The engine is
// marked only where it is not the system one.
func (m *View) controlStackBlock(st control.StationStack, w int) []string {
	t := m.Text()
	word, tone := m.stackWord(st.State)
	name, engine := kittui.Escape(st.Name), kittui.Escape(engineTag(st.Engine))
	plain := name + "  " + word
	if engine != "" {
		plain = name + "  " + engine + "  " + word
	}
	var head string
	if len(plain)+detailIndent <= w {
		head = strings.Repeat(" ", detailIndent) + m.Styles().Render(kittui.StyleText, name) + "  "
		if engine != "" {
			head += m.Styles().Render(kittui.StyleWarn, engine) + "  "
		}
		head += m.Styles().Render(tone, word)
	} else {
		head = m.line(detailIndent, tone, plain, w)
	}
	out := []string{head}
	if granted := stackOf(m.props.direct.allowed, st.Engine, st.Name).Actions; len(granted) > 0 {
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleOK, t.Lookup(textCtlStDirect, m.grantedWords(granted)), w)...)
	}
	var detail []string
	if v := m.stackVersions(st); v != "" {
		detail = append(detail, v)
	}
	if st.LastResult != "" {
		last := kittui.Escape(st.LastResult)
		if st.LastRun != nil {
			last += " " + st.LastRun.In(m.Loc()).Format(lastRunLayout)
		}
		detail = append(detail, t.Lookup(textCtlStLast, last))
	}
	if len(detail) > 0 {
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, strings.Join(detail, "; "), w)...)
	}
	return out
}
