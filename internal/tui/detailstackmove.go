package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The move check of the stack detail shows 'qhost stack move-check' as a sheet of its own: the verdict first, then
// what blocks the move, what the move leaves behind, what goes along and what could not be checked. It only reads.

// actMoveCheck opens the sheet.
const actMoveCheck kittui.ActionID = "movecheck"

func moveCheckKeys() []kittui.Action {
	return []kittui.Action{act(actMoveCheck, kittui.LevelLetter, textKeyMoveCheck, "X")}
}

// moveCheckState is the report one sheet shows. The sheet owns it, so an answer that comes after the sheet was
// closed fills a state nobody reads.
type moveCheckState struct {
	part
	res control.StackMoveCheckResult
}

type moveCheckMsg struct {
	st  *moveCheckState
	res control.StackMoveCheckResult
	err error
}

func (msg moveCheckMsg) applyTo(*Model) {
	msg.st.loading, msg.st.err = false, msg.err
	if msg.err == nil {
		msg.st.loaded, msg.st.res = true, msg.res
	}
}

// openMoveCheck opens the sheet at once, with the loading note, and reads the report.
func (m *Model) openMoveCheck() tea.Cmd {
	b, ok := m.backend.(MoveCheckBackend)
	stack, found := m.detailStack()
	if !ok || !found || m.detailBusy() {
		return nil
	}
	st := &moveCheckState{part: part{loading: true}}
	t := m.text
	m.askSheet(textTitleMoveCheck, t.Lookup(textAskMoveCheck, stack), t.Lookup(textWhatMoveCheck),
		func(width int) []string { return m.moveCheckLines(st, width) }, nil, nil)
	ctx := m.engineCtx(m.detail.engine)
	return func() tea.Msg {
		res, err := b.StackMoveCheck(ctx, stack)
		return moveCheckMsg{st: st, res: res, err: err}
	}
}

func (m *Model) moveCheckLines(st *moveCheckState, width int) []string {
	if note, ready := m.partNote(st.part, width); !ready {
		return append([]string{""}, note...)
	}
	res, t := st.res, m.text
	head := func(id kittui.TextID, n int) string {
		return m.line(detailMargin, kittui.StyleActive, t.Lookup(id, n), width)
	}
	note := func(id kittui.TextID) []string { return m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(id), width) }
	lines := append([]string{"", m.heading(textHeadMoveVerdict, width)}, m.moveVerdict(res, width)...)
	if len(res.Blocks) > 0 {
		lines = append(append(lines, "", head(textHeadMoveBlocks, len(res.Blocks))), note(textMcBlocksNote)...)
		lines = append(lines, m.moveIssues(res.Blocks, kittui.StyleFail, width)...)
	}
	if len(res.Warnings) > 0 {
		lines = append(append(lines, "", head(textHeadMoveWarnings, len(res.Warnings))), note(textMcWarningsNote)...)
		lines = append(lines, m.moveIssues(res.Warnings, kittui.StyleWarn, width)...)
	}
	return append(lines, m.moveGoesAlongLines(res, width)...)
}

// moveGoesAlongLines are the routes, ports and images that go along and what could not be checked.
func (m *Model) moveGoesAlongLines(res control.StackMoveCheckResult, width int) []string {
	t := m.text
	var lines []string
	text := func(indent int, style kittui.TextStyle, s string) []string { return m.wrapped(indent, style, s, width) }
	head := func(id kittui.TextID, n int) string {
		return m.line(detailMargin, kittui.StyleActive, t.Lookup(id, n), width)
	}
	if len(res.Routes) > 0 {
		lines = append(lines, "", head(textHeadMoveRoutes, len(res.Routes)))
		for _, r := range res.Routes {
			lines = append(lines, text(detailIndent, kittui.StyleText, t.Lookup(textMcRoute, r.Domain, r.Service))...)
		}
	}
	if len(res.Ports) > 0 {
		lines = append(lines, "", head(textHeadMovePorts, len(res.Ports)))
		for _, p := range res.Ports {
			port, id := strconv.Itoa(p.Port), textMcPortClosed
			args := []any{port, p.Service}
			if res.FirewallUnchecked() {
				id = textMcPortUnknown
			}
			if p.Open {
				id = textMcPortOpen
				if p.Reason != "" {
					id, args = textMcPortReason, append(args, p.Reason)
				}
			}
			lines = append(lines, text(detailIndent, kittui.StyleText, t.Lookup(id, args...))...)
		}
	}
	if len(res.Images) > 0 {
		lines = append(lines, "", head(textHeadMoveImages, len(res.Images)))
		for _, i := range res.Images {
			arch := i.Architecture
			if arch == "" {
				arch = t.Lookup(textMcArchUnknown)
			}
			lines = append(lines, text(detailIndent, kittui.StyleText, t.Lookup(textMcImage, i.Image, arch))...)
		}
	}
	if len(res.NotChecked) > 0 {
		lines = append(lines, "", head(textHeadMoveUnchecked, len(res.NotChecked)))
		for _, n := range res.NotChecked {
			lines = append(lines, text(detailIndent, kittui.StyleWarn, m.moveUncheckedText(n))...)
			if n.Blocker {
				lines = append(lines, text(detailIndent+2, kittui.StyleHint, t.Lookup(textMcUncheckedBlock))...)
			}
		}
	}
	return lines
}

// moveVerdict says whether the stack can be exported and whether it can be imported into a source that exists.
func (m *Model) moveVerdict(res control.StackMoveCheckResult, width int) []string {
	t := m.text
	export, tone := textMcExportOK, kittui.StyleOK
	imp, impTone := textMcImportOK, kittui.StyleOK
	switch {
	case res.UnconditionalBlock():
		export, tone, imp, impTone = textMcBlocked, kittui.StyleFail, textMcBlocked, kittui.StyleFail
	case res.BlockerUnchecked():
		export, tone, imp, impTone = textMcUnclear, kittui.StyleWarn, textMcUnclear, kittui.StyleWarn
	case !res.CanImportIntoExisting():
		imp, impTone = textMcImportOwn, kittui.StyleWarn
	}
	var lines []string
	if strings.HasPrefix(res.Engine, hostchange.RootlessPrefix) {
		lines = append(lines, m.pair(detailIndent, t.Lookup(textMcEngine), kittui.Escape(res.Engine), kittui.StyleText, width))
	}
	lines = append(lines,
		m.pair(detailIndent, t.Lookup(textMcExport), t.Lookup(export), tone, width),
		m.pair(detailIndent, t.Lookup(textMcImport), t.Lookup(imp), impTone, width))
	if res.BlockerUnchecked() && !res.UnconditionalBlock() {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textMcUnclearNote), width)...)
	}
	return lines
}

// moveIssues are blocks or warnings: what it is, what to do and what it concerns. A code this version does not
// know shows the words of the service.
func (m *Model) moveIssues(list []control.StackMoveIssue, style kittui.TextStyle, width int) []string {
	t := m.text
	var lines []string
	for _, i := range list {
		reason, fix := i.Reason, i.Fix
		if _, known := moveIssueTexts[i.Code]; known {
			reason, fix = t.Lookup(moveIssueID(i.Code, "reason")), t.Lookup(moveIssueID(i.Code, "fix"))
		}
		lines = append(lines, m.wrapped(detailIndent, style, reason, width)...)
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleText, t.Lookup(textMcFix, fix), width)...)
		if len(i.Items) > 0 {
			lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textMcItems, strings.Join(i.Items, ", ")), width)...)
		}
		if i.Condition == control.StackMoveIntoExisting {
			lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textMcOnlyExisting), width)...)
		}
	}
	return lines
}

// moveUncheckedText says what could not be checked. Three parts name what stopped them after the colon of the
// service's reason.
func (m *Model) moveUncheckedText(n control.StackMoveUnchecked) string {
	if _, known := moveUncheckedTexts[n.What]; !known {
		return m.text.Lookup(textMcUnknown, n.What, n.Reason)
	}
	id := moveUncheckedID(n.What)
	if moveUncheckedItems[n.What] {
		_, items, _ := strings.Cut(n.Reason, ": ")
		return m.text.Lookup(id, items)
	}
	return m.text.Lookup(id)
}
