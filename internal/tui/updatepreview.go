package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// maxAwaitedChangelogs is the most stacks whose changelogs are read before the preview of an update takes a yes. They
// are read one after another, which takes minutes for hundreds of stacks.
const maxAwaitedChangelogs = 20

// openPreview shows what an update would change and reads the changelog of the stacks that have an update.
// The yes answer exists once every changelog is read or has failed, for a few stacks; see maxAwaitedChangelogs.
// A covered update reads no changelog, since the service asks GitHub for root only, and calls the service on yes.
func (m *Model) openPreview(p plan, covered bool) tea.Cmd {
	md := &modal{kind: modalPreview, screen: p.kind.screen(), plan: p, changelogs: map[string]*changelogEntry{}}
	if covered {
		md.yes = func() tea.Cmd { return m.start(p) }
	}
	m.modalGen++
	md.gen = m.modalGen
	var wanted []string
	for i, name := range p.stacks {
		if !covered && (p.to != nil || m.hasUpdate(p.engineAt(i), name)) {
			md.changelogs[name] = &changelogEntry{}
			wanted = append(wanted, name)
		}
	}
	if !m.setPreviewDialog(md) {
		return nil
	}
	m.modal = md
	return m.readChangelog(md, wanted)
}

// hasUpdate reports whether the stored detection knows an update for the stack.
func (m *Model) hasUpdate(engine, stack string) bool {
	items, _ := m.versionItems(engine, stack)
	return hasUpdate(items)
}

func hasUpdate(items []versionItem) bool {
	return slices.ContainsFunc(items, func(it versionItem) bool { return it.status == "update" })
}

// setPreviewDialog builds the dialog of a preview: with the yes answer once the changelogs are in.
func (m *Model) setPreviewDialog(md *modal) bool {
	answers := []kittui.Answer{{Action: actNo, Label: textAnswerCancel}}
	if md.offersYes() {
		answers = []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}}
	}
	dialog, err := m.confirmDialog(md.plan, answers)
	if err != nil {
		m.fail(err.Error())
		return false
	}
	md.dialog = dialog
	return true
}

// offersYes reports whether the preview takes a yes: a person who updates a few stacks sees their notes first.
func (md *modal) offersYes() bool {
	if len(md.changelogs) > maxAwaitedChangelogs {
		return true
	}
	for _, e := range md.changelogs {
		if !e.done {
			return false
		}
	}
	return true
}

// readChangelog reads the changelog of the first of stacks; the next is read when it answers, so the service
// is never asked for several at once.
func (m *Model) readChangelog(md *modal, stacks []string) tea.Cmd {
	if len(stacks) == 0 {
		return nil
	}
	b, stack, gen := m.backend, stacks[0], md.gen
	ctx := m.engineCtx(md.plan.engineOf(stack))
	return func() tea.Msg {
		res, err := b.Changelog(ctx, md.plan.changelogArgs(stack))
		return previewMsg{gen: gen, stack: stack, res: res, err: err}
	}
}

func (m *Model) applyPreview(msg previewMsg) tea.Cmd {
	md := m.modal
	if md == nil || md.kind != modalPreview || md.gen != msg.gen {
		return nil
	}
	e, ok := md.changelogs[msg.stack]
	if !ok || e.done {
		return nil
	}
	if needsRoot(msg.err) {
		// An older service reads the changelog for root only, and so does the update behind it: say so at once.
		m.modal = nil
		m.warnAs("changelog:"+msg.stack, m.serviceText(msg.err))
		return nil
	}
	if msg.err == nil {
		m.msgs.Settle("changelog:" + msg.stack)
	}
	offered := md.offersYes()
	e.res, e.err, e.done = msg.res, msg.err, true
	for i, name := range md.plan.stacks {
		if name == msg.stack {
			delete(md.blocks, i)
		}
	}
	if !offered && md.offersYes() {
		m.setPreviewDialog(md)
	}
	var rest []string
	for _, name := range md.plan.stacks {
		if c, ok := md.changelogs[name]; ok && !c.done {
			rest = append(rest, name)
		}
	}
	return m.readChangelog(md, rest)
}

// previewLines is the update question, then per stack the versions that change and the changelog. The lines of a stack
// are kept until its changelog arrives or the service is read again, as drawing those of a thousand takes too long for a key.
func (m *Model) previewLines(width int) []string {
	md, t := m.modal, m.text
	info := kindTexts[kindUpdate]
	ask, what := t.Lookup(info.ask, m.subject(md.plan)), t.Lookup(info.consequence)
	if md.plan.to != nil {
		ask, what = m.majorQuestion(md.plan)
	}
	lines := m.questionLines(ask, what, width, true)
	if md.blocks == nil || md.blocksWidth != width {
		md.blocks, md.blocksWidth = map[int][]string{}, width
	}
	for i := range md.plan.stacks {
		if _, ok := md.blocks[i]; !ok {
			md.blocks[i] = m.previewStackLines(md, i, width)
		}
		lines = append(lines, md.blocks[i]...)
	}
	return lines
}

// previewStackLines are the versions that change in the stack at index i of the plan and its changelog.
func (m *Model) previewStackLines(md *modal, i, width int) []string {
	t, name, engine := m.text, md.plan.stacks[i], md.plan.engineAt(i)
	lines := []string{"", m.line(detailMargin, kittui.StyleActive, name, width)}
	lines = append(lines, m.versionLines(engine, name, width)...)
	items, _ := m.versionItems(engine, name)
	if md.plan.to != nil {
		lines = append(lines, m.line(detailIndent, kittui.StyleWarn, t.Lookup(textMajorTarget, md.plan.to.variable, md.plan.to.version), width))
	} else if !hasUpdate(items) {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPreviewNoUpdate), width)...)
	}
	if md.plan.to == nil && slices.ContainsFunc(items, func(it versionItem) bool { return it.major != "" }) {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPreviewMajor), width)...)
	}
	e, ok := md.changelogs[name]
	if !ok {
		return lines
	}
	lines = append(lines, "", m.heading(textDetailChangelog, width))
	switch {
	case !e.done:
		return append(lines, m.line(detailIndent, kittui.StyleHint, t.Lookup(textDetailLoading), width))
	case e.err != nil:
		return append(lines, m.previewFailLines(md.plan, e.err, width)...)
	}
	return append(lines, m.previewNoteLines(md.plan, e, width)...)
}
