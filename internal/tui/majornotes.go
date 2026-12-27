package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// majorNotesMsg carries the release notes above the ceiling of the stack shown in the detail.
type majorNotesMsg struct {
	stack string
	gen   int
	res   control.ChangelogResult
	err   error
}

// readMajorNotes reads the notes of the newer major versions of the stack shown, once the stored detection knows
// one; a read under way is not asked twice.
func (m *Model) readMajorNotes() tea.Cmd {
	d := &m.detail
	if d.mj.loading || d.stack == "" {
		return nil
	}
	if _, ok := m.majorTarget(d.engine, d.stack); !ok {
		return nil
	}
	d.mj.loading = true
	ctx, b, stack, gen := m.engineCtx(d.engine), m.backend, d.stack, d.gen
	return func() tea.Msg {
		res, err := b.Changelog(ctx, control.ChangelogArgs{Stack: stack, Major: true})
		return majorNotesMsg{stack: stack, gen: gen, res: res, err: err}
	}
}

func (msg majorNotesMsg) applyTo(m *Model) {
	d := &m.detail
	if msg.gen != d.gen || msg.stack != d.stack {
		return
	}
	d.mj.loading = false
	if d.mj.err = msg.err; msg.err != nil {
		d.mj.loaded, d.major = false, control.ChangelogResult{}
		return
	}
	d.mj.loaded, d.major = true, msg.res
}

// majorShown reports whether the detail has a Major section: the read of the notes was asked for.
func (m *Model) majorShown() bool {
	mj := m.detail.mj
	return mj.loading || mj.loaded || mj.err != nil
}

func (m *Model) majorLines(width int) []string {
	d := &m.detail
	if note, ready := m.partNote(d.mj, width); !ready {
		return note
	}
	return m.majorNoteLines(d.major, "", width, m.foldRelease("major"))
}

// majorNoteLines is the notes of the major releases of the items of variable (all when empty): per release its link
// and the excerpt about breaking changes and migration, never the whole note. The excerpt is text of the release
// author, so it stands under a line that says so.
func (m *Model) majorNoteLines(res control.ChangelogResult, variable string, width int, release releaseBlock) []string {
	t := m.text
	var out []string
	for _, it := range res.Items {
		if variable != "" && it.Variable != variable {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, m.line(detailIndent, kittui.StyleText, it.Variable+"  "+it.Current+" -> "+it.Target, width))
		if it.Source != "" {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textChangelogSource, it.Source), width)...)
		}
		if len(it.Releases) == 0 {
			out = append(out, m.wrapped(detailIndent+2, m.carded(kittui.StyleWarn), t.Lookup(textMajorUnread), width)...)
			if it.Reason != "" {
				out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, it.Reason, width)...)
			}
		}
		for i, rel := range it.Releases {
			out = append(out, release(len(out), it.Variable, i, rel, width, func(indent, width int) []string {
				return m.majorBodyLines(rel, indent, width)
			})...)
		}
		if it.Omitted > 0 {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textChangelogOmitted, it.Omitted), width)...)
		}
		if it.Link != "" {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textChangelogLink, it.Link), width)...)
		}
	}
	if len(out) == 0 {
		return m.wrapped(detailIndent, m.carded(kittui.StyleWarn), t.Lookup(textMajorUnread), width)
	}
	return out
}

// majorBodyLines is the link of a major release and its excerpt.
func (m *Model) majorBodyLines(rel control.ChangelogRelease, indent, width int) []string {
	t := m.text
	var out []string
	if rel.URL != "" {
		out = m.wrapped(indent, kittui.StyleHint, t.Lookup(textChangelogLink, rel.URL), width)
	}
	if rel.Excerpt == "" {
		return append(out, m.wrapped(indent, kittui.StyleHint, t.Lookup(textMajorNoExcerpt), width)...)
	}
	out = append(out, m.wrapped(indent, kittui.StyleHint, t.Lookup(textMajorForeign), width)...)
	return append(out, m.bodyLines(rel.Excerpt, indent+2, width)...)
}

// releaseHead is the version, name and date of a release.
func (m *Model) releaseHead(rel control.ChangelogRelease) string {
	head := rel.Version
	if rel.Name != "" && rel.Name != rel.Version {
		head += "  " + rel.Name
	}
	if !rel.Published.IsZero() {
		head += "  " + rel.Published.In(m.loc).Format("2006-01-02")
	}
	return head
}

// previewNoteLines is the notes of a preview: the whole notes up to the ceiling for an update, the excerpts of the
// major releases for a jump.
func (m *Model) previewNoteLines(p plan, e *changelogEntry, width int) []string {
	if p.to == nil {
		return m.changelogItemLines(e.res, width, m.flatRelease)
	}
	return m.majorNoteLines(e.res, p.to.variable, width, m.flatRelease)
}

// previewFailLines is the failure of reading the notes of a preview; a jump says that the notes are not read, and
// still offers yes.
func (m *Model) previewFailLines(p plan, err error, width int) []string {
	lines := m.wrapped(detailIndent, kittui.StyleFail, m.errorText(err), width)
	if p.to != nil {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, m.text.Lookup(textMajorUnread), width)...)
	}
	return lines
}

// majorCheckMsg carries the settings of the stack of a jump, which say what its check proves.
type majorCheckMsg struct {
	p   plan
	res control.StackSettingsResult
	err error
}

// readMajorCheck reads the settings of the stack and then opens the preview of the jump.
func (m *Model) readMajorCheck(p plan) tea.Cmd {
	ctx, b, stack := m.engineCtx(p.engineOf(p.stacks[0])), m.backend, p.stacks[0]
	return func() tea.Msg {
		res, err := b.StackSettings(ctx, stack)
		return majorCheckMsg{p: p, res: res, err: err}
	}
}

func (msg majorCheckMsg) step(m *Model) tea.Cmd {
	if m.modal != nil {
		return nil
	}
	if msg.err != nil {
		m.warnAs("major.read:"+msg.p.stacks[0], m.serviceText(msg.err))
		return nil
	}
	m.msgs.Settle("major.read:" + msg.p.stacks[0])
	if c := settingsOf(msg.res).Check; c != nil && c.HTTP != nil {
		h := *c.HTTP
		msg.p.to.http = &h
	}
	return m.openPreview(msg.p, false)
}

// majorProof is what the check of the stack proves after a jump, and what it does not.
func (m *Model) majorProof(to *updateTarget) string {
	t, h := m.text, to.http
	if h == nil {
		return t.Lookup(textMajorProofNone)
	}
	where := h.URL
	if where == "" {
		path := h.Path
		if path == "" {
			path = "/"
		}
		where = fmt.Sprintf("%s:%d%s", h.Service, h.Port, path)
	}
	if h.Contains != "" {
		return t.Lookup(textMajorProofText, where, h.Contains)
	}
	return t.Lookup(textMajorProofHTTP, where)
}
