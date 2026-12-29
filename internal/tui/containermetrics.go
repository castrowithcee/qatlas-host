package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Each deploy service keeps the history of the container resources of its stacks and the retention of its hourly
// values. The field sits in Settings > Host after the usage history of the host, one per service, and is read
// with the free switch. Changing it is `sudo qhost container metrics-settings set` on that service's instance.

// fieldMetrics is the start of the ID of a field; the engine follows it.
const fieldMetrics = "metrics.hours."

// metricsRead is what one deploy service answered. Without an answer, as from an older service that does not know
// the command or one that cannot be reached, nothing is kept and the field is missing. broken holds the message
// of a service whose settings file cannot be used.
type metricsRead struct {
	engine string
	broken string
	hours  int64
}

// metricsJob is one deploy service to ask, with the context that reaches only it.
type metricsJob struct {
	engine string
	ctx    context.Context
}

// metricsJobs lists the services to ask: none when the backend cannot read the setting.
func (m *Model) metricsJobs() []metricsJob {
	if _, ok := m.backend.(ContainerMetricsBackend); !ok {
		return nil
	}
	var jobs []metricsJob
	for _, e := range m.engines() {
		jobs = append(jobs, metricsJob{engine: e, ctx: m.engineCtx(e)})
	}
	return jobs
}

// readMetrics reads the setting of each service off the event loop.
func readMetrics(b Backend, jobs []metricsJob) []metricsRead {
	r, ok := b.(ContainerMetricsBackend)
	if !ok {
		return nil
	}
	var out []metricsRead
	for _, j := range jobs {
		res, err := r.ContainerMetricsSettings(j.ctx)
		var remote *control.Error
		switch {
		case err == nil:
			out = append(out, metricsRead{engine: j.engine, hours: res.HourSeconds})
		case errors.As(err, &remote) && remote.Code == control.CodeInternal:
			out = append(out, metricsRead{engine: j.engine, broken: remote.Message})
		}
	}
	return out
}

// metricsLabel is the label of the field of a service; with several services it names the instance.
func (m *Model) metricsLabel(engine string) string {
	if m.multiEngine() {
		return m.text.Lookup(textFieldMetricsOf, kittui.Escape(engine))
	}
	return m.text.Lookup(textFieldMetrics)
}

// metricsFields are the fields of Settings > Host: a text field per service, or a read-only line naming the
// broken file.
func (m *Model) metricsFields() []kittui.FormField {
	var out []kittui.FormField
	for _, r := range m.free.metrics {
		f := textField(fieldMetrics+r.engine, textFieldMetrics, textHintMetrics, control.FormatRetention(r.hours))
		if m.multiEngine() {
			f.Label, f.LabelText = "", m.metricsLabel(r.engine)
		}
		if r.broken != "" {
			f.Kind, f.Hint, f.Value.Text = kittui.FieldReadOnly, textHintMetricsBroken, r.broken
		}
		out = append(out, f)
	}
	return out
}

// metricsChange are the changes of the retention that v asks for, one for each service whose value changed. A text that is
// no duration is a problem; the bounds are the deploy service's to check. A field v does not hold, as one read after the
// form was built, is left alone.
func (m *Model) metricsChange(v fieldValues) (changes []paneChange, problems []kittui.FormProblem) {
	for i, r := range m.free.metrics {
		id := kittui.FieldID(fieldMetrics + r.engine)
		f, ok := v[id]
		if !ok || r.broken != "" {
			continue
		}
		text := strings.TrimSpace(f.Text)
		d, err := control.ParseRetention(text)
		if err != nil {
			problems = append(problems, m.bad(string(id), textHistBadDuration, m.metricsLabel(r.engine), kittui.Escape(text)))
			continue
		}
		if hours := int64(d.Seconds()); hours != r.hours {
			args := m.engineArgs(r.engine, []string{"container", "metrics-settings", "set", "--hours", text, "--output", "json"})
			lead := m.text.Lookup(textChangeLine, m.metricsLabel(r.engine), control.FormatRetention(r.hours), control.FormatRetention(hours))
			saved := func() {
				if i < len(m.free.metrics) && m.free.metrics[i].engine == r.engine {
					m.free.metrics[i].hours = hours // until the read below answers
				}
			}
			changes = append(changes, paneChange{fields: []kittui.FieldID{id}, ask: func(then func()) { m.askMetrics(args, lead, saved, then) }})
		}
	}
	return changes, problems
}

// askMetrics asks to change the retention of one service; y runs the command through sudo and reads the settings
// again. then runs after the question ended however it ended.
func (m *Model) askMetrics(args []string, change string, saved, then func()) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleMetrics, question: t.Lookup(textAskMetrics), consequence: t.Lookup(textWhatMetrics), lead: dialogLines([]string{change}), args: args, drop: then,
		done: func(r sudoRun) tea.Cmd {
			defer then()
			var v map[string]any
			if !r.decode(&v) {
				m.failAs("metrics", r.problem)
				return nil
			}
			m.msgs.Settle("metrics")
			saved()
			m.done(t.Lookup(textMetricsSaved))
			return m.readFreeSwitch()
		}})
}
