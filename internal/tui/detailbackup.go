package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The backups section of the stack detail: where the backup comes from, then the backups there are.

type backupsMsg struct {
	stack string
	gen   int
	res   control.BackupListResult
	err   error
}

// originMsg answers the read of the settings, which tell where the backup of the stack comes from.
type originMsg struct {
	stack string
	gen   int
	res   control.StackSettingsResult
	err   error
}

// readBackups reads the backups of the stack shown; a read under way is not asked twice.
func (m *Model) readBackups() tea.Cmd {
	d := &m.detail
	if d.stack == "" || d.bk.loading {
		return nil
	}
	d.bk.loading = true
	ctx, b, stack, gen := m.engineCtx(d.engine), m.backend, d.stack, d.gen
	return func() tea.Msg {
		res, err := b.Backups(ctx, stack)
		return backupsMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

func (m *Model) applyBackups(msg backupsMsg) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.bk.loading = false
	if d.bk.err = msg.err; msg.err != nil {
		d.bk.loaded, d.backups = false, control.BackupListResult{}
		return
	}
	d.bk.loaded, d.backups = true, msg.res
}

// readOrigin reads where the backup of the stack shown comes from; a read under way is not asked twice.
func (m *Model) readOrigin() tea.Cmd {
	d := &m.detail
	if d.stack == "" || d.origin.loading {
		return nil
	}
	d.origin.loading = true
	ctx, b, stack, gen := m.engineCtx(d.engine), m.backend, d.stack, d.gen
	return func() tea.Msg {
		res, err := b.StackSettings(ctx, stack)
		return originMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

// applyTo keeps the origin; without one (a failed read, an older service) the section shows none.
func (msg originMsg) applyTo(m *Model) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.origin.loading = false
	d.origin.res = nil
	if msg.err == nil {
		d.origin.res = msg.res.Backup
	}
}

// originLines say where the backup of the stack comes from.
func (m *Model) originLines(width int) []string {
	o := m.detail.origin.res
	if o == nil {
		return nil
	}
	t := m.text
	id, style := textOriginNone, kittui.StyleHint
	switch o.Source {
	case control.BackupSourceConfigured:
		id, style = textOriginConfigured, kittui.StyleText
	case control.BackupSourceDefault:
		id, style = textOriginDefault, kittui.StyleText
	case control.BackupSourceOffStack:
		id, style = textOriginOffStack, kittui.StyleWarn
	case control.BackupSourceOffHost:
		id, style = textOriginOffHost, kittui.StyleWarn
	}
	if o.Source == control.BackupSourceConfigured || o.Source == control.BackupSourceDefault {
		return m.wrapped(detailIndent, style, t.Lookup(id, m.backupOriginText(o)), width)
	}
	return m.wrapped(detailIndent, style, t.Lookup(id), width)
}

func (m *Model) backupLines(width int) []string {
	t, d := m.text, &m.detail
	out := append(m.originLines(width), m.dumpLines(width)...)
	if note, ready := m.partNote(d.bk, width); !ready {
		return append(out, note...)
	}
	if len(d.backups.Backups) == 0 {
		return append(out, m.line(detailIndent, kittui.StyleHint, t.Lookup(textBackupsNone), width))
	}
	for _, b := range d.backups.Backups {
		out = append(out, m.line(detailIndent, kittui.StyleText, b.ID, width))
		var facts []string
		if !b.Created.IsZero() {
			facts = append(facts, b.Created.In(m.loc).Format(lastRunLayout))
		}
		facts = append(facts, humanSize(b.Size))
		out = append(out, m.line(detailIndent+2, kittui.StyleHint, strings.Join(facts, "  "), width))
		if b.Incomplete {
			out[len(out)-1] += "  " + m.styles.Render(kittui.StyleWarn, kittui.Escape(t.Lookup(textBackupIncomplete)))
		}
	}
	return out
}

// originState is the read of the backup origin of the stack shown; res stays nil when it is not known.
type originState struct {
	loading bool
	res     *control.BackupOrigin
	dumps   dumpsState
}
