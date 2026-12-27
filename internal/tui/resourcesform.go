package tui

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/resourcealert"
)

// formResources is the form of one rule of the page Alerts, or of the forecast.
const formResources formKind = formAssessReason + 1

const (
	fieldResWarning  = "warning"
	fieldResCritical = "critical"
	fieldResHold     = "hold"
	fieldResForecast = "forecast"
	fieldResDays     = "days"
)

// resourcesOpen is enter on a row: the form of the rule with the values in force.
func (m *Model) resourcesOpen() tea.Cmd {
	k, ok := m.selectedResource()
	if !ok {
		return nil
	}
	s := *m.sys.res.cur
	var fields []kittui.FormField
	lead, pct := textLeadResRule, textHintResPercent
	switch k {
	case resourcealert.KindForecast:
		on := histChoiceOff
		if s.Forecast.Enabled {
			on = histChoiceOn
		}
		fields = []kittui.FormField{
			choiceField(fieldResForecast, textFieldResForecast, textHintResForecast, []kittui.Choice{choice(histChoiceOn, textHistOn), choice(histChoiceOff, textHistOff)}, on),
			textField(fieldResDays, textFieldResDays, textHintResDays, strconv.Itoa(s.Forecast.HorizonDays))}
		lead = textLeadResForecast
	default:
		if k == resourcealert.KindLoad {
			pct = textHintResLoad
		}
		r := resourceRule(k, s)
		fields = []kittui.FormField{
			textField(fieldResWarning, textFieldResWarning, pct, formatThreshold(r.Warning)),
			textField(fieldResCritical, textFieldResCritical, pct, formatThreshold(r.Critical)),
			textField(fieldResHold, textFieldResHold, textHintResHold, formatHold(r.DurationSeconds))}
	}
	form := m.newSettingsForm(formResources, textTitleResources, fields)
	if form == nil {
		return nil
	}
	form.form.SetLead(lead)
	form.titleArg = m.resourceName(k)
	m.sys.res.editing = k
	return m.openForm(form)
}

// resourceChange compares the form with the settings read and returns the arguments after qhost that set what
// changed, or nil when nothing did. A text that is no number or duration comes back as the problem of its field;
// the bounds are the host service's to check.
func (m *Model) resourceChange(k resourcealert.Kind, v map[kittui.FieldID]kittui.FormValue) (args []string, problem *kittui.FormProblem) {
	s := *m.sys.res.cur
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	fail := func(field string, label kittui.TextID, bad string) *kittui.FormProblem {
		p := m.bad(field, textResBadValue, m.text.Lookup(label), kittui.Escape(bad))
		return &p
	}
	if k == resourcealert.KindForecast {
		if on := v[fieldResForecast].Choice == histChoiceOn; on != s.Forecast.Enabled {
			args = append(args, "--forecast="+strconv.FormatBool(on))
		}
		days, err := strconv.Atoi(text(fieldResDays))
		if err != nil {
			return nil, fail(fieldResDays, textFieldResDays, text(fieldResDays))
		}
		if days != s.Forecast.HorizonDays {
			args = append(args, "--forecast-days="+strconv.Itoa(days))
		}
		return args, nil
	}
	cur := resourceRule(k, s)
	prefix := "--" + string(k) + "-"
	for _, f := range []struct {
		id, flag string
		label    kittui.TextID
		cur      float64
	}{{fieldResWarning, "warning", textFieldResWarning, cur.Warning}, {fieldResCritical, "critical", textFieldResCritical, cur.Critical}} {
		n, err := strconv.ParseFloat(text(f.id), 64)
		if err != nil {
			return nil, fail(f.id, f.label, text(f.id))
		}
		if n != f.cur {
			args = append(args, prefix+f.flag+"="+formatThreshold(n))
		}
	}
	d, err := time.ParseDuration(text(fieldResHold))
	if err != nil || d < 0 {
		return nil, fail(fieldResHold, textFieldResHold, text(fieldResHold))
	}
	if int(d/time.Second) != cur.DurationSeconds {
		args = append(args, prefix+"duration="+d.String())
	}
	return args, nil
}

// submitResources asks to change the rule; nothing changed closes the form.
func (m *Model) submitResources(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	k := m.sys.res.editing
	args, problem := m.resourceChange(k, v)
	if problem != nil {
		f.problems(*problem)
		return nil
	}
	m.dropForm()
	if args == nil {
		m.info(m.text.Lookup(textResNothing))
		return nil
	}
	m.askResources(k, append(append([]string{"host", "resource-alert-settings", "set"}, args...), "--output", "json"))
	return nil
}

// askResources asks to change the settings; y runs the command through sudo and reads the settings again.
func (m *Model) askResources(k resourcealert.Kind, args []string) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleResAsk, question: t.Lookup(textAskResources, m.resourceName(k)), consequence: t.Lookup(textWhatResources), args: args,
		done: func(r sudoRun) tea.Cmd {
			var v map[string]any
			if !r.decode(&v) {
				m.failAs("resources:"+string(k), r.problem)
				return nil
			}
			m.msgs.Settle("resources:" + string(k))
			m.done(t.Lookup(textResSaved))
			return m.readResources()
		}})
}
