package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/hostusage"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// usageEvery is the tick of the usage line. The kit starts no timer, so the interface owns it and runs it only
// while the line shows.
const usageEvery = 2 * time.Second

// The fields of the usage line and the footer in the General form.
const (
	fieldUsage  = "usage"
	fieldFooter = "footer"
)

// sampler measures the host once; Run takes hostmetrics.Sampler.Sample, a test an invented source.
type sampler func(context.Context) (hostmetrics.Snapshot, error)

// usageTick asks for the next measurement of run gen; usageSampled is its result.
type (
	usageTick    struct{ gen int }
	usageSampled struct {
		gen  int
		snap hostmetrics.Snapshot
		err  error
	}
)

// usageState is what the usage line keeps: the source, the values on show and the state of the tick chain.
type usageState struct {
	sample sampler
	values []kittui.UsageValue
	// on tells that the chain of run gen is going; a tick or result of an earlier run is dropped.
	on  bool
	gen int
}

// usageShown tells whether the line is wanted and has a source.
func (m *Model) usageShown() bool { return m.usage.sample != nil && m.prefs.UsageLine }

// usageCmd starts or ends the measuring chain to match what shows, so start, the settings form and the command
// share one path. Without a visible line nothing is measured and no timer runs. The measurement runs in a
// command, never in Update, so a slow source cannot block the screen.
func (m *Model) usageCmd() tea.Cmd {
	switch want := m.usageShown(); {
	case want && !m.usage.on:
		m.usage.on = true
		m.usage.gen++
		return m.sampleCmd()
	case !want && m.usage.on:
		m.usage.on, m.usage.values = false, nil
		m.usage.gen++ // the pending tick or result of the earlier run ends the chain
	}
	return nil
}

func (m *Model) sampleCmd() tea.Cmd {
	gen, sample := m.usage.gen, m.usage.sample
	return func() tea.Msg {
		snap, err := sample(context.Background())
		return usageSampled{gen, snap, err}
	}
}

func (t usageTick) step(m *Model) tea.Cmd {
	if !m.usage.on || t.gen != m.usage.gen {
		return nil
	}
	return m.sampleCmd()
}

// step keeps the values of a measurement and asks for the next tick; a failed measurement keeps the last values.
func (s usageSampled) step(m *Model) tea.Cmd {
	if !m.usage.on || s.gen != m.usage.gen {
		return nil
	}
	if s.err == nil {
		charset := m.charset
		if m.prefs.Icons == uiprefs.IconsNone {
			charset = kittui.CharsetASCII
		}
		m.usage.values, _ = hostusage.Values(s.snap, hostusage.Options{Charset: charset}) // the default thresholds never fail
	}
	gen := s.gen
	return m.after(usageEvery, func(time.Time) tea.Msg { return usageTick{gen} })
}

// footerRows is the preference as the frame takes it.
func (m *Model) footerRows() int { return max(m.prefs.FooterRows, 1) }

// usageFields are the General fields of the usage line and the footer.
func (m *Model) usageFields() []kittui.FormField {
	usage, footer := mouseChoiceOff, "1"
	if m.prefs.UsageLine {
		usage = mouseChoiceOn
	}
	if m.footerRows() == 2 {
		footer = "2"
	}
	return []kittui.FormField{
		{ID: fieldUsage, Kind: kittui.FieldChoice, Label: textFieldUsage, Hint: textHintUsage,
			Choices: []kittui.Choice{choice(mouseChoiceOn, kittui.TextValueOn), choice(mouseChoiceOff, kittui.TextValueOff)},
			Value:   kittui.FormValue{Choice: kittui.ChoiceID(usage)}},
		{ID: fieldFooter, Kind: kittui.FieldChoice, Label: textFieldFooter, Hint: textHintFooter,
			Choices: []kittui.Choice{choice("1", textFooterOne), choice("2", textFooterTwo)},
			Value:   kittui.FormValue{Choice: kittui.ChoiceID(footer)}},
	}
}

// takeUsageFields sets the two preferences from the submitted form values.
func takeUsageFields(p *uiprefs.Prefs, v map[kittui.FieldID]kittui.FormValue) {
	p.UsageLine = v[fieldUsage].Choice == mouseChoiceOn
	p.FooterRows = 1
	if v[fieldFooter].Choice == "2" {
		p.FooterRows = 2
	}
}

// toggleUsage is the command usage: it switches the line, saves the choice and starts or ends the measuring.
func (m *Model) toggleUsage() tea.Cmd {
	t := m.text
	if m.savePrefs == nil {
		m.notice = t.Lookup(textGeneralCannotSave)
		return nil
	}
	next := m.prefs
	next.UsageLine = !next.UsageLine
	if err := m.savePrefs(next); err != nil {
		m.notice = t.Lookup(textGeneralSaveFailed, err.Error())
		return nil
	}
	m.prefs = next
	if f := m.set.form; f != nil && f.kind == formGeneral {
		m.set.form = m.generalForm()
	}
	m.notice, m.result = "", t.Lookup(textUsageHidden)
	if next.UsageLine {
		m.result = t.Lookup(textUsageShown)
	}
	return m.usageCmd()
}

// usageCommand is the entry of the command line.
func (m *Model) usageCommand() kittui.Command {
	names := strings.Split(m.text.Lookup(textCmdUsageName), "|")
	return kittui.Command{Name: names[0], Aliases: names[1:], Kind: kittui.CommandDo, Description: kittui.TextCommandUsage,
		Action: kittui.ActionUsage, Available: kittui.Always}
}
