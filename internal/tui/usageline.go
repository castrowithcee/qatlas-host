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

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// liveLoadEvery is the one tick of every live display of the host load: the usage line and the stream of the
// overview. A shorter tick makes the CPU share over 200 ms jump without saying more. Whole seconds, as the stream
// takes them.
const liveLoadEvery = 2 * time.Second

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

// usageFed tells that the host service feeds the line: its stream is open and has given a measurement, so the
// line measures nothing itself. Until then, and after the stream broke, the line measures with its own source.
func (m *Model) usageFed() bool {
	return m.ov.usage.shown && m.ov.usage.cancel != nil && m.ov.usage.live
}

// usageCmd keeps the stream of the host service and the own measuring chain in line with what shows, so start,
// the settings form, the command, the refresh and the stream share one path.
func (m *Model) usageCmd() tea.Cmd { return tea.Batch(m.syncUsage(), m.ownUsageCmd()) }

// ownUsageCmd starts or ends the own measuring chain: it runs for a visible line the host service does not feed.
// Without a visible line, or while the service feeds it, nothing is measured and no timer runs. The measurement
// runs in a command, never in Update, so a slow source cannot block the screen.
func (m *Model) ownUsageCmd() tea.Cmd {
	switch want := m.usageShown() && !m.usageFed(); {
	case want && !m.usage.on:
		m.usage.on = true
		m.usage.gen++
		return m.sampleCmd()
	case !want && m.usage.on:
		m.usage.on = false
		m.usage.gen++ // the pending tick or result of the earlier run ends the chain
	}
	if !m.usageShown() {
		m.usage.values = nil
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
		m.setUsageValues(s.snap)
	}
	gen := s.gen
	return m.after(liveLoadEvery, func(time.Time) tea.Msg { return usageTick{gen} })
}

func (m *Model) setUsageValues(snap hostmetrics.Snapshot) {
	charset := m.charset
	if m.prefs.Icons == uiprefs.IconsNone {
		charset = kittui.CharsetASCII
	}
	m.usage.values, _ = hostusage.Values(snap, hostusage.Options{Charset: charset}) // the default thresholds never fail
}

// feedUsage shows a measurement of the host service in the line. The disk is the root file system, which is
// what the own measurement reads. Network and GPU are absent from an older service or one without a source, and
// then show no value.
func (m *Model) feedUsage(r control.HostUsageResult) {
	if !m.usageShown() {
		return
	}
	snap := hostmetrics.Snapshot{}
	if r.CPUPercent != nil {
		snap.CPU = hostmetrics.Load{Percent: *r.CPUPercent, Available: true}
	}
	snap.Memory = usageOf(r.Memory)
	snap.Swap = usageOf(r.Swap)
	for _, fs := range r.Filesystems {
		if fs.Mount == "/" && fs.TotalBytes > 0 {
			snap.Filesystems = []hostmetrics.Filesystem{{Path: fs.Mount, Usage: usageOf(&usage.Memory{TotalBytes: fs.TotalBytes, UsedBytes: fs.UsedBytes})}}
		}
	}
	if n := r.Network; n != nil {
		snap.Network = hostmetrics.Network{ReceivedPerSecond: n.ReceivedBytesPerSecond, SentPerSecond: n.SentBytesPerSecond, Available: true}
	}
	for _, g := range r.GPUs {
		gpu := hostmetrics.GPU{Name: g.Name, Memory: usageOf(g.Memory)}
		if g.UtilizationPercent != nil {
			gpu.Utilization = hostmetrics.Load{Percent: *g.UtilizationPercent, Available: true}
		}
		snap.GPUs = append(snap.GPUs, gpu)
	}
	m.setUsageValues(snap)
}

// usageOf maps a measurement of the host service; memory is used as Total minus Available on both sides.
func usageOf(mem *usage.Memory) hostmetrics.Usage {
	if mem == nil {
		return hostmetrics.Usage{}
	}
	u := hostmetrics.Usage{Used: mem.UsedBytes, Total: mem.TotalBytes, Available: true}
	if mem.TotalBytes > 0 {
		u.Percent = float64(mem.UsedBytes) / float64(mem.TotalBytes) * 100
	}
	return u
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
