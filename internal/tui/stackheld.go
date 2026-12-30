package tui

import (
	"context"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The new stacks a limit holds back. They run nowhere and are in no list of stacks, so the Stacks area names them
// above its list, one entry per source with their number and the limit they go over. The entry leads to the view that
// lists them, where the person lets some or all of them start once, raises the limit or leaves them as they are.

const (
	// actHeld opens the view, and in it the one of the next source that holds stacks back.
	actHeld kittui.ActionID = "held"
	// actAdmit lets the ticked stacks of the view start, actAdmitAll every one of them.
	actAdmit    kittui.ActionID = "admit"
	actAdmitAll kittui.ActionID = "admitall"
)

func heldKeys() []kittui.Action {
	return []kittui.Action{act(actHeld, kittui.LevelLetter, textKeyHeld, "W"), act(actAdmit, kittui.LevelLetter, textKeyAdmit, "l"),
		act(actAdmitAll, kittui.LevelLetter, textKeyAdmitAll, "z")}
}

// heldView is the view while open is set: the source as the status names it and its stacks as read last. gen
// separates a read from an older one.
type heldView struct {
	open bool
	src  control.SourceStatus
	list *kittui.List
	read part
	res  control.HeldSource
	gen  int
}

// readHeldLimits reads the limits of the services that hold stacks back. The status carries those of one service
// only, so with several each is asked; one that does not answer is missing.
func readHeldLimits(ctx context.Context, b Backend, s snapshot) map[string]control.StackLimits {
	lb, ok := b.(StackLimitsBackend)
	out := map[string]control.StackLimits{}
	for _, src := range s.status.Engine.Sources {
		if _, done := out[src.Engine]; done || src.Held == nil {
			continue
		}
		switch l := s.status.Engine.Limits; {
		case len(s.engines) < 2 && l != nil:
			out[src.Engine] = *l
		case ok:
			c := ctx
			if src.Engine != "" {
				c = WithEngine(ctx, src.Engine)
			}
			if res, err := lb.StackLimits(c, control.StackLimitsShowArgs{}); err == nil {
				out[src.Engine] = res.StackLimits
			}
		}
	}
	return out
}

// heldSources are the stack folders that hold new stacks back.
func (m *Model) heldSources() []control.SourceStatus {
	if !m.stackDataRead() {
		return nil
	}
	var out []control.SourceStatus
	for _, src := range m.snap.status.Engine.Sources {
		if src.Held != nil {
			out = append(out, src)
		}
	}
	return out
}

// heldLimits names the limits the stacks of src go over, with their values; empty when they are not known.
func (m *Model) heldLimits(src control.SourceStatus) string {
	l, ok := m.snap.limits[src.Engine]
	if !ok {
		return ""
	}
	parts := make([]string, len(src.Held.Limits))
	for i, name := range src.Held.Limits {
		parts[i] = m.text.Lookup(textLimitTotal, l.MaxStacks)
		if name == control.StackLimitNew {
			parts[i] = m.text.Lookup(textLimitNew, l.MaxNew)
		}
	}
	return m.text.Lookup(textHeldLimit, strings.Join(parts, ", "))
}

// heldPlace is the folder of src, with its engine where the host has several.
func (m *Model) heldPlace(src control.SourceStatus) string {
	if m.multiEngine() && src.Engine != "" {
		return src.Path + " (" + src.Engine + ")"
	}
	return src.Path
}

// heldHints are the lines of the overview about stacks held back; each opens the view of its source.
func (m *Model) heldHints() []ovLine {
	var out []ovLine
	for _, src := range m.heldSources() {
		out = append(out, ovLine{key: heldKey(src), label: kittui.Escape(m.heldCount(src)), tone: kittui.StyleWarn, area: areaStacks,
			word: m.styles.Glyph(kittui.GlyphWarning) + " " + m.text.Lookup(textOvHeld)})
	}
	return out
}

func (m *Model) heldCount(src control.SourceStatus) string {
	if src.Held.Count == 1 {
		return m.text.Lookup(textHeldOne, m.heldPlace(src))
	}
	return m.text.Lookup(textHeldMany, src.Held.Count, m.heldPlace(src))
}

const heldPrefix = "held:"

func heldKey(src control.SourceStatus) string { return heldPrefix + src.Engine + "/" + src.ID }

// openHeldKey opens the view of the source with the key of heldKey, for a line of the overview.
func (m *Model) openHeldKey(key string) tea.Cmd {
	cmd := m.enter(areaStacks)
	m.ov.from = areaStacks
	for _, src := range m.heldSources() {
		if heldKey(src) == key {
			return tea.Batch(cmd, m.openHeld(src))
		}
	}
	return cmd
}

// heldLineRows is the most rows the entries take of the Stacks area, so the list below them keeps its room.
const heldLineRows = 6

// heldLines are the entries above the list, one per source; a click on one opens its view.
func (m *Model) heldLines(width, height int) []string {
	room := min(heldLineRows, height-minListRows)
	var lines []string
	for _, src := range m.heldSources() {
		text := m.styles.Glyph(kittui.GlyphWarning) + " " + strings.TrimSpace(m.heldWaits(src)+" "+m.heldLimits(src))
		entry := m.wrapped(detailMargin, kittui.StyleWarn, text, width)
		if len(lines)+len(entry) > room {
			break
		}
		at := kittui.Rect{Y: len(lines), Width: width, Height: len(entry)}
		m.parts = append(m.parts, mousePart{rect: at, click: func(kittui.MouseResult) tea.Cmd { return m.openHeld(src) },
			targets: []kittui.Target{m.keyTip(kittui.Target{Rect: kittui.Rect{Width: width, Height: len(entry)}, Zone: kittui.ZoneRows, Item: heldKey(src)}, textTipHeld, actHeld)}})
		lines = append(lines, entry...)
	}
	return lines
}

func (m *Model) heldWaits(src control.SourceStatus) string {
	if src.Held.Count == 1 {
		return m.text.Lookup(textHeldWaitsOne, m.heldPlace(src))
	}
	return m.text.Lookup(textHeldWaits, src.Held.Count, m.heldPlace(src))
}

// belowHeld draws the list of the Stacks area below the entries about stacks held back.
func (m *Model) belowHeld(width, height int) string {
	var cards []tuiparts.Card
	for _, sec := range m.secs {
		if sec.reason != "" {
			cards = append(cards, m.engineCard(sec.engine, sec.reason))
		}
	}
	return m.cardsOver(m.list, cards, width, height, func(height int) string { return m.heldAndList(width, height) })
}

// heldAndList draws the list below the entries about stacks held back.
func (m *Model) heldAndList(width, height int) string {
	head := m.heldLines(width, height)
	from := len(m.parts)
	view := m.stackListView(width, height-len(head))
	for i := from; i < len(m.parts); i++ {
		m.parts[i].rect.Y += len(head)
	}
	return strings.Join(append(head, view), "\n")
}

// shownHeld is the view while the Stacks area shows it, nil otherwise.
func (m *Model) shownHeld() *heldView {
	if m.area != areaStacks || !m.sf.held.open || m.set.keyOpen {
		return nil
	}
	return &m.sf.held
}

// openNextHeld opens the view: for the source of the marked row where it holds stacks back, else for the first one.
// In the view it goes on to the next source.
func (m *Model) openNextHeld() (tea.Cmd, bool) {
	list := m.heldSources()
	if len(list) == 0 {
		return nil, false
	}
	at := 0
	f, marked := m.selectedFolder()
	if !marked {
		f, _, marked = m.rowFolder()
	}
	v := m.shownHeld()
	for i, src := range list {
		switch {
		case v != nil && heldKey(v.src) == heldKey(src):
			at = (i + 1) % len(list)
		case v == nil && marked && heldKey(f) == heldKey(src):
			at = i
		}
	}
	return m.openHeld(list[at]), true
}

func (m *Model) openHeld(src control.SourceStatus) tea.Cmd {
	keys := listKeys()
	keys.Toggle = actToggle
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Keys: keys, Search: kittui.SearchByKey, Ticks: true, AllRow: true, Empty: textHeldEmpty,
		Columns: []kittui.Column{{Title: textColStack}, {Title: textColMultiFolder, Optional: true},
			{Title: textColHeldState, Flex: true, Tone: m.heldTone}}}, m.pageKeys(), m.text)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	l.SetFocused(true)
	m.sf.open, m.sf.changes.open, m.sf.history.open = false, false, false
	m.sf.held = heldView{open: true, src: src, list: l, gen: m.sf.held.gen}
	return m.readHeld()
}

func (m *Model) heldTone(cell string) kittui.TextStyle {
	if cell == m.text.Lookup(textHeldStarts) {
		return kittui.StyleOK
	}
	return kittui.StyleWarn
}

// heldMsg carries the stacks the services of one engine hold back.
type heldMsg struct {
	gen int
	res control.HeldStacksResult
	err error
}

// readHeld reads the stacks of the source of the view.
func (m *Model) readHeld() tea.Cmd {
	v := &m.sf.held
	b, ok := m.backend.(StackLimitsBackend)
	if !ok || !v.open {
		return nil
	}
	v.gen++
	v.read.loading = true
	gen, ctx := v.gen, m.engineCtx(v.src.Engine)
	return func() tea.Msg {
		res, err := b.HeldStacks(ctx)
		return heldMsg{gen: gen, res: res, err: err}
	}
}

// applyTo fills the view. Once the source holds nothing back any more, the view closes.
func (msg heldMsg) applyTo(m *Model) {
	v := &m.sf.held
	if msg.gen != v.gen || !v.open {
		return
	}
	v.read = part{loaded: msg.err == nil, err: msg.err}
	if msg.err != nil {
		return
	}
	for _, src := range msg.res.Sources {
		if src.Source == v.src.ID {
			v.res = src
			m.fillHeld()
			return
		}
	}
	v.open = false
	m.join(kittui.MessageResult, m.text.Lookup(textHeldGone, v.src.Path))
}

func (m *Model) fillHeld() {
	v := &m.sf.held
	items := make([]kittui.ListItem, len(v.res.Stacks))
	for i, s := range v.res.Stacks {
		items[i] = kittui.ListItem{ID: kittui.ItemID(s.Name + "/" + s.Folder), Cells: []string{s.Name, s.Folder, m.heldState(s)}}
	}
	if err := v.list.SetItems(items); err != nil {
		m.fail(err.Error())
	}
}

// heldBlocks are the words for what keeps a stack from running even when it is let in.
var heldBlocks = map[string]kittui.TextID{"unreadable": textHeldUnreadable, "local-changes": textHeldChanged, "name-collision": textHeldCollision}

func (m *Model) heldState(s control.HeldStack) string {
	if s.Blocked == "" {
		return m.text.Lookup(textHeldStarts)
	}
	if id, ok := heldBlocks[s.Blocked]; ok {
		return m.text.Lookup(id)
	}
	return m.text.Lookup(textHeldBlocked, s.Blocked)
}

// heldRefreshed follows a refresh of the area: the open view reads its stacks again when what the status tells of them
// changed.
func (m *Model) heldRefreshed() tea.Cmd {
	v := m.shownHeld()
	if v == nil || !m.stackDataRead() {
		return nil
	}
	for _, src := range m.heldSources() {
		if heldKey(src) == heldKey(v.src) && src.Held.ID == v.res.ID && src.Held.Count == v.res.Count {
			return nil
		}
	}
	return m.readHeld()
}
