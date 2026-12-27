package tui

import (
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// observeLayout is the end of an observation: the time of day only, as the observation lasts at most a day.
const observeLayout = "15:04"

// setState takes the state of the status entry and, for a running observation, its end.
func (r *stackRow) setState(st control.StackStatus) {
	r.state = stateOf(st)
	r.window, r.outside = st.Window, st.StoppedOutside
	if r.state == stateObserving {
		r.observeUntil = st.Observe.Until
	}
}

// stateCell is the text of the state column.
func (r stackRow) stateCell(t kittui.Translator, loc *time.Location) string {
	if r.state == stateObserving {
		return t.Lookup(textStateObserving, r.observeUntil.In(loc).Format(observeLayout))
	}
	if r.state == stateStoppedOutside {
		return t.Lookup(textStateStoppedOutside, r.outside.Since.In(loc).Format(lastRunLayout))
	}
	return t.Lookup(stateTexts[r.state])
}

// remainingText is the time left rounded up to whole minutes, at least one.
func remainingText(t kittui.Translator, d time.Duration) string {
	min := max(int((d+time.Minute-1)/time.Minute), 1)
	switch {
	case min < 60:
		return t.Lookup(textLeftMinutes, min)
	case min%60 == 0:
		return t.Lookup(textLeftHours, min/60)
	}
	return t.Lookup(textLeftHoursMin, min/60, min%60)
}

// observeLines are the rows of a running observation in the summary: end and time left, the step of the update
// where the status knows it, and what the observation does. row renders a labelled row.
func (m *Model) observeLines(o control.ObserveInfo, row func(label string, style kittui.TextStyle, value string) string, width int) []string {
	t := m.text
	out := []string{row(kittui.Escape(t.Lookup(textDetailObserve)), kittui.StyleWarn,
		t.Lookup(textObserveUntil, short(o.Commit), o.Until.In(m.loc).Format(observeLayout), remainingText(t, o.Until.Sub(m.now()))))}
	if o.ToVersion != "" {
		step := t.Lookup(textObserveTo, o.ToVersion)
		if o.FromVersion != "" {
			step = t.Lookup(textObserveStep, o.FromVersion, o.ToVersion)
		}
		out = append(out, row(kittui.Escape(t.Lookup(textObserveStepLabel)), kittui.StyleText, strings.TrimSpace(o.Variable+" "+step)))
	}
	return append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textObserveExplain), width)...)
}
