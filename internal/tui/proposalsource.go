package tui

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxProposalDiffs is how many files of a source-changes proposal show their diff; the rest is named.
const maxProposalDiffs = 20

// sourceEffect is what the view knows of a proposal of the kind source-changes: its content, the stacks the files
// belong to now, and for root the diff of the files. A diff can hold secrets: it lives only here, is drawn only
// as root and never reaches the signature, a message or a log.
type sourceEffect struct {
	content control.ProposalSourceChanges
	stacks  []string
	// moved is set when the head or the list of changed files is not what the proposal was submitted at.
	moved bool
	root  bool
	diffs map[string]sourceDiff
}

type sourceDiff struct {
	text      string
	truncated bool
	err       error
}

// sourceResult is what `proposal approve` prints for the kind source-changes.
type sourceResult struct {
	Proposal  string   `json:"proposal"`
	Path      string   `json:"path"`
	Commit    string   `json:"commit"`
	Committed []string `json:"committed"`
	Discarded []string `json:"discarded"`
}

// loadSourceChanges reads the content of a proposal of the kind source-changes into msg and, while it is open,
// compares it with the folder as it is now. It only reads.
func loadSourceChanges(ctx context.Context, b Backend, msg *proposalMsg, root bool) {
	var c control.ProposalSourceChanges
	if json.Unmarshal(msg.res.Content, &c) != nil || !c.Valid() || !filepath.IsAbs(c.Source) || filepath.Clean(c.Source) != c.Source {
		msg.bad = true
		return
	}
	src := &sourceEffect{content: c, root: root}
	eff := &kindEffect{kind: msg.res.Kind, src: src}
	msg.kind = eff
	if msg.res.State != control.ProposalOpen {
		return
	}
	if msg.effectErr = src.read(ctx, b); msg.effectErr != nil {
		return
	}
	sig, _ := json.Marshal(struct {
		Content control.ProposalSourceChanges
		Stacks  []string
		Moved   bool
	}{c, src.stacks, src.moved})
	eff.worked, eff.sig = !src.moved, string(sig)
}

// read finds the stacks of the files and whether the folder still is as proposed, and for root reads the diffs.
// The service checks the hashes of the files again when it applies; this is what a person can see.
func (s *sourceEffect) read(ctx context.Context, b Backend) error {
	list, err := b.SourceChanges(ctx, s.content.Source)
	if err != nil {
		return err
	}
	s.match(list.Changes)
	sources, err := b.SourceList(ctx)
	if err != nil {
		return err
	}
	for _, st := range sources.Sources {
		s.moved = s.moved || st.Path == s.content.Source && st.Head != s.content.Head
	}
	if cb, ok := b.(ChangesBackend); ok && s.root && !s.moved {
		s.readDiffs(ctx, cb)
	}
	return nil
}

// match sets the stacks of the files and moved when a file is no longer among the changes.
func (s *sourceEffect) match(changes []control.SourceChange) {
	byPath := map[string]control.SourceChange{}
	for _, ch := range changes {
		byPath[ch.Path] = ch
	}
	for _, f := range s.content.Files {
		ch, ok := byPath[f]
		s.moved = s.moved || !ok
		if ok && ch.Stack != "" && !slices.Contains(s.stacks, ch.Stack) {
			s.stacks = append(s.stacks, ch.Stack)
		}
	}
	slices.Sort(s.stacks)
}

// readDiffs reads the diff of the first files, as root only.
func (s *sourceEffect) readDiffs(ctx context.Context, cb ChangesBackend) {
	s.diffs = map[string]sourceDiff{}
	for _, f := range s.content.Files[:min(len(s.content.Files), maxProposalDiffs)] {
		res, err := cb.SourceDiff(ctx, s.content.Source, f)
		s.diffs[f] = sourceDiff{text: res.Diff, truncated: res.Truncated, err: err}
	}
}

// sourceContentLines is the folder, the action and the files, all text of the submitter.
func (m *Model) sourceContentLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.src.content
	action, style := textPropSrcActionCommit, kittui.StyleText
	if c.Action == control.SourceChangesDiscard {
		action, style = textPropSrcActionDiscard, kittui.StyleFail
	}
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropSrcFolder, proposalShort(c.Source)), width)
	lines = append(lines, m.wrapped(detailIndent, style, t.Lookup(action), width)...)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropSrcFiles, len(c.Files)), width)...)
	for _, f := range c.Files {
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleText, proposalShort(f), width)...)
	}
	return lines
}

// sourceEffectLines is what approving would do: the stacks, the consequence, and the diff of each file for root.
func (m *Model) sourceEffectLines(eff *kindEffect, width int) []string {
	t, s := m.text, eff.src
	stacks := t.Lookup(textPropSrcNoStacks)
	if len(s.stacks) > 0 {
		stacks = t.Lookup(textPropSrcStacks, strings.Join(s.stacks, ", "))
	}
	lines := m.wrapped(detailIndent, kittui.StyleText, stacks, width)
	if s.content.Action == control.SourceChangesDiscard {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleFail, t.Lookup(textPropSrcLoss), width)...)
	} else {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropSrcRuns), width)...)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropSrcPush), width)...)
	}
	if !s.root {
		return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropSrcDiffRoot), width)...)
	}
	lines = append(lines, "")
	for _, f := range s.content.Files {
		d, ok := s.diffs[f]
		if !ok {
			continue
		}
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleActive, proposalShort(f), width)...)
		lines = append(lines, m.sourceDiffLines(d, width)...)
	}
	if n := len(s.content.Files) - len(s.diffs); n > 0 {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textPropSrcDiffMore, n), width)...)
	}
	return lines
}

// sourceDiffLines draws one diff, marked with + and - as well as coloured; the text is escaped where it is drawn.
func (m *Model) sourceDiffLines(d sourceDiff, width int) []string {
	if d.err != nil {
		return m.wrapped(detailIndent+3, kittui.StyleFail, m.text.Lookup(textPropSrcDiffFailed, m.serviceText(d.err)), width)
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(d.text, "\n"), "\n") {
		style := kittui.StyleHint
		switch {
		case strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++"):
			style = kittui.StyleOK
		case strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "---"):
			style = kittui.StyleFail
		}
		lines = append(lines, m.wrapped(detailIndent+3, style, l, width)...)
	}
	if d.truncated {
		lines = append(lines, m.wrapped(detailIndent+3, kittui.StyleHint, m.text.Lookup(textDiffCut), width)...)
	}
	return lines
}

// askSourceChangesSudo asks to approve the proposal with its effect shown; y runs the command through sudo, which
// approves the proposal for the fingerprint shown and then commits or discards the files.
func (m *Model) askSourceChangesSudo(eff *kindEffect, shown *proposalCtx) {
	t, c := m.text, eff.src.content
	ask, what := textAskProposalSrcCommit, textWhatProposalSrcCommit
	if c.Action == control.SourceChangesDiscard {
		ask, what = textAskProposalSrcDiscard, textWhatProposalSrcDiscard
	}
	var gen int
	m.askSudo(sudoAsk{title: textTitleProposalApprove,
		question:    m.askedWithReason(m.openReason(shown.id), t.Lookup(ask, kittui.Escape(proposalShort(shown.id)))),
		consequence: t.Lookup(what),
		danger:      c.Action == control.SourceChangesDiscard,
		body: func(width int) []string {
			return append(m.sourceContentLines(eff, width), m.sourceEffectLines(eff, width)...)
		},
		args:  m.engineArgs(shown.engine, proposalApproveArgs(shown)),
		begin: func() { gen = m.beginSetting() },
		done: func(r sudoRun) tea.Cmd {
			msg := settingMsg{gen: gen, op: opProposalApply, name: shown.id}
			var res sourceResult
			if r.decode(&res) && res.Proposal != "" {
				msg.res = proposalDone{res: kindApplied{eff: eff, source: res}}
			} else {
				// The proposal may be locked or failed by now, so the view reads it again.
				msg.res = proposalDone{err: sudoFailed(r.problem, r.code)}
			}
			return m.applySetting(msg)
		}})
}

// sourceChangesDone says what an approved proposal of the kind source-changes did.
func (m *Model) sourceChangesDone(res kindApplied, done func(text string, details ...string)) []tea.Cmd {
	t, r := m.text, res.source
	if res.eff.src.content.Action == control.SourceChangesDiscard {
		done(t.Lookup(textDonePropSrcDiscarded, len(r.Discarded)))
	} else {
		done(t.Lookup(textDoneCommitted, len(r.Committed), short(r.Commit)))
	}
	return []tea.Cmd{m.reloadNow()}
}
