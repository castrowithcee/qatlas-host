package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/hostusage"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/usage"
)

// HostUsage reads the load of the host from the host service.
type HostUsage interface {
	// UsageStream calls each with every measurement of the stream until ctx ends, each fails or the service ends it.
	UsageStream(ctx context.Context, each func(control.HostUsageResult) error) error
	// Usage reads one measurement.
	Usage(ctx context.Context) (control.HostUsageResult, error)
}

// UsageStream implements HostUsage with the tick of every live display of the load.
func (h *HostChannel) UsageStream(ctx context.Context, each func(control.HostUsageResult) error) error {
	return client.StreamUsage(ctx, h.endpoint, int(liveLoadEvery/time.Second), each)
}

// Usage implements HostUsage.
func (h *HostChannel) Usage(ctx context.Context) (res control.HostUsageResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.HostUsageCommand, nil, &res)
	return res, err
}

// ovUsageState is the live reading of the load, the one source of the overview and the usage line. The stream
// runs while either shows, on every page; without it the section reads one measurement per refresh and says why.
type ovUsageState struct {
	shown  bool               // a display wants the stream
	live   bool               // the open stream has given a measurement
	cancel context.CancelFunc // set while a stream is open
	gen    int                // separates the messages of a stream that was closed
	cur    *control.HostUsageResult
	err    error
	reason kittui.TextID // why single reads replace the stream; empty while the stream is used
}

// usageMsg is a measurement or the end of the stream of generation gen; single marks a read of one measurement.
type usageMsg struct {
	gen    int
	single bool
	res    control.HostUsageResult
	err    error
	done   bool
}

// syncUsage opens the stream when the overview or the usage line becomes visible and closes it when neither is.
func (m *Model) syncUsage() tea.Cmd {
	u := &m.ov.usage
	want := m.usageSrc != nil && (m.area == areaOverview || m.usageShown() || m.usagePageShown())
	switch {
	case want && !u.shown:
		u.shown, u.err, u.reason = true, nil, ""
		return m.openUsage()
	case !want && u.shown:
		u.shown = false
		m.closeUsage()
	}
	return nil
}

func (m *Model) closeUsage() {
	u := &m.ov.usage
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.live = false
	u.gen++
}

// openUsage starts the stream. The goroutine reports through m.send, which Run sets to the program; the command
// itself returns at once.
func (m *Model) openUsage() tea.Cmd {
	u := &m.ov.usage
	u.gen++
	ctx, cancel := context.WithCancel(m.ctx)
	u.cancel = cancel
	gen, src, send := u.gen, m.usageSrc, m.send
	return func() tea.Msg {
		go func() {
			err := src.UsageStream(ctx, func(r control.HostUsageResult) error {
				if send != nil {
					send(usageMsg{gen: gen, res: r})
				}
				return ctx.Err()
			})
			if ctx.Err() == nil && send != nil {
				send(usageMsg{gen: gen, err: err, done: true})
			}
		}()
		return nil
	}
}

// readUsage reads one measurement for the overview; the line has its own source in that case.
func (m *Model) readUsage() tea.Cmd {
	u := &m.ov.usage
	if m.area != areaOverview {
		return nil
	}
	ctx, src, gen := m.ctx, m.usageSrc, u.gen
	return func() tea.Msg {
		res, err := src.Usage(ctx)
		return usageMsg{gen: gen, single: true, res: res, err: err}
	}
}

// usageTick is the part of the periodic refresh that belongs to the load: single reads while the service has no
// stream, a new try of the stream after it broke or was refused, which also brings the line back to the service.
func (m *Model) usageTick() tea.Cmd {
	u := &m.ov.usage
	switch {
	case !u.shown || u.cancel != nil:
		return nil
	case u.reason == textUsageNoStream:
		return m.readUsage()
	}
	return m.openUsage()
}

// step applies the message; a measurement takes the own chain of the line and the end of the stream hands it back.
func (msg usageMsg) step(m *Model) tea.Cmd {
	next := msg.apply(m)
	return tea.Batch(next, m.ownUsageCmd())
}

func (msg usageMsg) apply(m *Model) tea.Cmd {
	u := &m.ov.usage
	if msg.gen != u.gen || !u.shown || msg.single && u.cancel != nil {
		return nil
	}
	if msg.err == nil && !msg.done && !msg.single {
		u.cur, u.err, u.reason, u.live = &msg.res, nil, "", true
		m.feedUsage(msg.res)
		return nil
	}
	if msg.single {
		if msg.err != nil {
			u.err = msg.err
			return nil
		}
		u.cur, u.err = &msg.res, nil
		return nil
	}
	// The stream ended. Only a service that cannot offer it again changes to single reads for good.
	u.cancel, u.live = nil, false
	var remote *control.Error
	if errors.As(msg.err, &remote) {
		switch remote.Code {
		case control.CodeUnknownCommand:
			u.reason = textUsageNoStream
		case control.CodeBusy:
			u.reason = textUsageStreamsBusy
		}
	}
	if u.reason != "" {
		return m.readUsage()
	}
	u.err = msg.err
	return nil
}

// Levels at which a value turns to a warning and to a failure, in percent.
const (
	usageWarnAt = 75
	usageFailAt = 90
)

// usageKey begins the key of every card of the load.
const usageKey = "usage:"

// cardMetric is the value of the page Usage a card of the load stands for: the file systems share one.
func cardMetric(card string) string {
	if strings.HasPrefix(card, "fs:") {
		return hostusage.Disk
	}
	return card
}

// usageCards is a card per value of the load, none before the first measurement; notes say why there are none or
// why the values may be old. A card of the load opens Monitoring > Usage.
func (m *Model) usageCards(width int) (cards []ovCard, notes []string) {
	u := &m.ov.usage
	t := m.text
	hint := func(s string) []string {
		return m.wrapped(2, kittui.StyleHint, s, width)
	}
	switch {
	case u.cur == nil && u.err != nil:
		return nil, m.wrapped(2, kittui.StyleWarn, t.Lookup(textUsageUnreachable, m.errorText(u.err)), width)
	case u.cur == nil && m.usageSrc == nil:
		return nil, hint(t.Lookup(textUsageNoSource))
	case u.cur == nil:
		return nil, hint(t.Lookup(textUsageLoading))
	}
	cur := u.cur
	cpuCard := m.emptyCard("cpu", t.Lookup(textUsageCPU))
	if cur.CPUPercent != nil {
		cpuCard.value, cpuCard.tone = fmt.Sprintf("%.0f %%", *cur.CPUPercent), usageTone(*cur.CPUPercent)
	}
	load := m.emptyCard("load", t.Lookup(textUsageLoad))
	if l := cur.Load; l != nil {
		load.value = fmt.Sprintf("%.2f", l.One)
		if cur.Cores > 0 {
			load.note, load.tone = t.Lookup(textUsageCores, cur.Cores), usageTone(l.One/float64(cur.Cores)*100)
		}
	}
	cards = []ovCard{cpuCard, load, m.memoryCard("memory", textUsageMemory, cur.Memory), m.memoryCard("swap", textUsageSwap, cur.Swap)}
	for _, fs := range cur.Filesystems {
		cards = append(cards, m.sizedCard("fs:"+fs.Mount, kittui.Escape(fs.Mount), fs.UsedBytes, fs.TotalBytes))
	}
	for i := range cards {
		cards[i].key, cards[i].area = usageKey+cards[i].key, areaSystem
	}
	switch {
	case u.reason != "":
		notes = hint(t.Lookup(u.reason, int(refreshInterval.Seconds())))
	case u.err != nil:
		notes = m.wrapped(2, kittui.StyleWarn, t.Lookup(textUsageStale, m.errorText(u.err)), width)
	}
	return cards, notes
}

// usageTone is the style of a value at its warning level, the standard one below.
func usageTone(percent float64) kittui.TextStyle {
	switch {
	case percent >= usageFailAt:
		return kittui.StyleFail
	case percent >= usageWarnAt:
		return kittui.StyleWarn
	}
	return kittui.StyleText
}

func (m *Model) emptyCard(key, title string) ovCard {
	return ovCard{key: key, title: title, value: m.text.Lookup(textNoValue)}
}

// memoryCard is empty for a value the host does not provide, as without swap.
func (m *Model) memoryCard(key string, title kittui.TextID, mem *usage.Memory) ovCard {
	if mem == nil {
		return m.emptyCard(key, m.text.Lookup(title))
	}
	return m.sizedCard(key, m.text.Lookup(title), mem.UsedBytes, mem.TotalBytes)
}

func (m *Model) sizedCard(key, title string, used, total uint64) ovCard {
	if total == 0 {
		return m.emptyCard(key, title)
	}
	percent := float64(used) / float64(total) * 100
	u, t := humanSize(int64(used)), humanSize(int64(total))
	// The unit stands once when both sizes share it, so the note fits a narrow card.
	if n, unit, ok := strings.Cut(u, " "); ok && strings.HasSuffix(t, " "+unit) {
		u = n
	}
	return ovCard{key: key, title: title, value: fmt.Sprintf("%.0f %%", percent), note: u + "/" + t, tone: usageTone(percent)}
}
