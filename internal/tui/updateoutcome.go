package tui

import "github.com/castrowithcee/qatlas-host/internal/control"

// stepLines adds a line for each step of an update and marks the outcome. A step that did not succeed fails it,
// except a not-ready step, which only marks it as not ready, and the steps held back after that one.
func (m *Model) stepLines(o *outcome, steps []control.UpdateStepInfo) {
	t := m.text
	for _, st := range steps {
		result := t.Lookup(textStepSkipped)
		if st.Result != "" {
			result = st.Result
			if id, ok := resultTexts[st.Result]; ok {
				result = t.Lookup(id)
			}
		}
		o.lines = append(o.lines, t.Lookup(textDoneStep, st.Variable, st.From, st.To, result))
		if st.Error != "" {
			o.lines = append(o.lines, st.Error)
		}
		switch {
		case st.Result == "succeeded":
		case st.Result == "not-ready":
			o.notReady = true
		case st.Result == "" && o.notReady:
		default:
			o.failed = true
		}
		if st.Run != "" {
			o.runs = append(o.runs, runRef{id: st.Run, stack: o.stack})
		}
	}
}
