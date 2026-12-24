package tui

import (
	"encoding/json"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// handoverResult is what the last run of `proposal approve` prints for a handover; a field is set for the kind that
// prints it.
type handoverResult struct {
	Proposal       string          `json:"proposal"`
	Handover       string          `json:"handover"`
	Stack          string          `json:"stack"`
	State          string          `json:"state"`
	Size           int64           `json:"size"`
	SHA256         string          `json:"sha256"`
	KeyFingerprint string          `json:"key_fingerprint"`
	JournalID      string          `json:"journal_id"`
	Folder         string          `json:"folder"`
	Source         string          `json:"source"`
	Engine         string          `json:"engine"`
	Commit         string          `json:"commit"`
	Parts          json.RawMessage `json:"parts"`
}

// handoverApplied is the answer of an approved handover proposal.
type handoverApplied struct {
	kind string
	handoverResult
}

// finish tells what the work came to. The fingerprint of the key and the checksum stand out, with the sentence to
// compare them with the other host.
func (r handoverApplied) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	t := m.text
	texts := handoverKindTexts[r.kind]
	var lines []kittui.DialogLine
	add := func(style kittui.TextStyle, id kittui.TextID, args ...any) {
		lines = append(lines, kittui.DialogLine{Text: t.Lookup(id, args...), Style: style})
	}
	switch r.kind {
	case control.ProposalKindStackHandoverExport:
		add(kittui.StyleText, textDetailHovSize, humanSize(r.Size))
		add(kittui.StyleWarn, textDetailHovKey, r.KeyFingerprint)
		add(kittui.StyleHint, textHovCompareKeyHint)
	case control.ProposalKindStackHandoverImport:
		add(kittui.StyleText, textDetailHovFolder, kittui.Escape(r.Folder))
		add(kittui.StyleText, textDetailHovSource, kittui.Escape(r.Source))
		add(kittui.StyleWarn, textDetailHovSum, r.SHA256)
		add(kittui.StyleHint, textHovCompareSumHint)
	default:
		if r.Commit != "" {
			add(kittui.StyleText, textDetailHead, short(r.Commit))
		}
		var parts []control.StackRemovePart
		if json.Unmarshal(r.Parts, &parts) == nil {
			for _, p := range parts {
				add(kittui.StyleText, textRmPart, p.Part, strings.TrimSpace(p.State+" "+p.Detail))
			}
		}
	}
	m.afterWrite()
	m.tellStyled(textSettingDoneTitle, t.Lookup(texts.done, kittui.Escape(proposalShort(r.Stack))), lines)
	return m.reloadNow()
}

// tellStyled reports the result of a change in a notice dialog with lines of their own style.
func (m *Model) tellStyled(title kittui.TextID, text string, lines []kittui.DialogLine) {
	if len(lines) == 0 {
		m.result = text
		return
	}
	dialog, err := m.newDialog(kittui.DialogSpec{Title: title, Question: text, Notice: true, Details: lines,
		Answers: []kittui.Answer{{Action: actNo, Label: textAnswerClose}}, Default: actNo, Keys: dialogScrollKeys()})
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return
	}
	m.modal = &modal{kind: modalAsk, screen: titleScreen(title), dialog: dialog}
}
