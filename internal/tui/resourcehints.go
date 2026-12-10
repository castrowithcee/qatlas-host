package tui

import (
	"slices"
	"strconv"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

// resourcesKey starts the key of a line of the situations in the Overview, which opens Monitoring > Alerts.
const resourcesKey = "hint:resources"

// overviewResourceLines is how many situations the Overview names; the last line counts the rest.
const overviewResourceLines = 3

// resourceHint are the lines of the situations the watch for scarce resources reports now: the most severe and
// oldest first. It is none while nothing stands.
func (m *Model) resourceHint() []ovLine {
	t := m.text
	active := slices.Clone(m.alerts.resources)
	if len(active) == 0 {
		return nil
	}
	rank := func(a resourcealert.Alert) int {
		if a.Level == resourcealert.LevelCritical {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(active, func(a, b resourcealert.Alert) int {
		if r := rank(a) - rank(b); r != 0 {
			return r
		}
		return a.Since.Compare(b.Since)
	})
	shown := active[:min(len(active), overviewResourceLines)]
	out := make([]ovLine, len(shown))
	for i, a := range shown {
		level, tone := textOvResWarning, kittui.StyleWarn
		if rank(a) == 0 {
			level, tone = textOvResCritical, kittui.StyleFail
		}
		value, limit, since := m.resourceNumber(a.Kind, a.Value), m.resourceNumber(a.Kind, a.Threshold), a.Since.In(m.loc).Format("01-02 15:04")
		subject := t.Lookup(resourceNames[a.Kind])
		if a.Mount != "" {
			subject += " " + a.Mount
		}
		word := t.Lookup(textOvResUsed, subject, value, limit, since)
		if a.Kind == resourcealert.KindForecast {
			word = t.Lookup(textOvResForecast, a.Mount, value, limit, since)
		}
		if more := len(active) - len(shown); more > 0 && i == len(shown)-1 {
			word = t.Lookup(textOvRebootMore, word, more)
		}
		out[i] = ovLine{key: resourcesKey + ":" + strconv.Itoa(i), label: t.Lookup(level), word: m.styles.Glyph(kittui.GlyphWarning) + " " + kittui.Escape(word),
			tone: tone, area: areaSystem}
	}
	return out
}

// resourceNumber is a value or threshold of a situation with its unit: percent, a multiple of the cores, or days.
func (m *Model) resourceNumber(k resourcealert.Kind, v float64) string {
	switch k {
	case resourcealert.KindLoad:
		return strconv.FormatFloat(v, 'f', 1, 64) + "x"
	case resourcealert.KindForecast:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + " %"
}
