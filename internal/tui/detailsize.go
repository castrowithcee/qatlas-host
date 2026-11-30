package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Size section of the stack detail shows the stored measurement of the stack: the sizes of data/, volumes and
// images, the backup, the free space and the time of the measurement. The detail only reads it, when it opens
// and on reload; the service measures. A stack without a measurement, or a service that cannot answer, shows no
// section.

// sizeState is the stored measurement of the stack shown.
type sizeState struct {
	part
	res control.StackSizeResult
}

type sizesMsg struct {
	stack string
	gen   int
	res   control.StackSizeResult
	err   error
}

// readSizes reads the stored measurement of the stack shown; a read under way is not asked twice. A backend
// without sizes shows no section.
func (m *Model) readSizes() tea.Cmd {
	d := &m.detail
	b, ok := m.backend.(SizeBackend)
	if !ok || d.stack == "" || d.sizes.loading {
		return nil
	}
	d.sizes.loading = true
	ctx, stack, gen := m.engineCtx(d.engine), d.stack, d.gen
	return func() tea.Msg {
		res, err := b.StackSizes(ctx, stack)
		return sizesMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

func (msg sizesMsg) applyTo(m *Model) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.sizes.loading = false
	if d.sizes.err = msg.err; msg.err != nil {
		d.sizes.loaded, d.sizes.res = false, control.StackSizeResult{}
		return
	}
	d.sizes.loaded, d.sizes.res = true, msg.res
}

// sizeSection is the framed Size section, nil while there is nothing to show.
func (m *Model) sizeSection(width int) []string {
	d := &m.detail
	if !d.sizes.loaded || len(d.sizes.res.Sizes) == 0 {
		return nil
	}
	s := d.sizes.res.Sizes[0]
	return m.framed(m.text.Lookup(textDetailSize), "", width, 0, func(w int) []string { return m.sizeLines(s, w) })
}

func (m *Model) sizeLines(s control.StackSize, width int) []string {
	t := m.text
	var out []string
	add := func(style kittui.TextStyle, text string) {
		out = append(out, m.wrapped(detailIndent, style, text, width)...)
	}
	if s.Data != nil {
		add(kittui.StyleText, t.Lookup(textSizeData, m.sizeText(*s.Data)))
	}
	for _, v := range s.Volumes {
		add(kittui.StyleText, t.Lookup(textSizeVolume, v.Key, m.sizeText(v.SizePart)))
	}
	if len(s.Images) > 0 {
		var sum control.SizePart
		for _, i := range s.Images {
			sum.Bytes += i.Bytes
			sum.AtLeast = sum.AtLeast || i.AtLeast
		}
		add(kittui.StyleText, t.Lookup(textSizeImages, len(s.Images), m.sizeText(sum)))
	}
	if s.LastBackup != nil {
		add(kittui.StyleText, t.Lookup(textSizeBackup, humanSize(s.LastBackup.Bytes)))
	}
	add(kittui.StyleText, t.Lookup(textSizeExpected, m.sizeText(s.Expected.SizePart), m.sizeFrom(s.Expected.From)))
	if s.Free != nil {
		add(kittui.StyleText, t.Lookup(textSizeFree, humanSize(*s.Free)))
	}
	if s.Low {
		add(kittui.StyleWarn, t.Lookup(textSizeLow))
	}
	if len(s.Missing) > 0 {
		add(kittui.StyleHint, t.Lookup(textSizeMissing, strings.Join(s.Missing, ", ")))
	}
	add(kittui.StyleHint, t.Lookup(textSizeMeasured, s.Measured.In(m.loc).Format(lastRunLayout)))
	return out
}

// sizeText writes a measured part; a lower bound says so.
func (m *Model) sizeText(p control.SizePart) string {
	if p.AtLeast {
		return m.text.Lookup(textSizeAtLeast, humanSize(p.Bytes))
	}
	return humanSize(p.Bytes)
}

func (m *Model) sizeFrom(from string) string {
	switch from {
	case control.ExpectedFromBackup:
		return m.text.Lookup(textSizeFromBkp)
	case control.ExpectedFromSettings:
		return m.text.Lookup(textSizeFromSet)
	case control.ExpectedFromDefault:
		return m.text.Lookup(textSizeFromDef)
	}
	return m.text.Lookup(textSizeFromNone)
}
