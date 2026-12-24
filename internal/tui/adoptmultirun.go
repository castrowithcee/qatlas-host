package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/movebatch"
)

// multiOutcome is what `qhost source move` with several folders prints at its end; with one folder it prints the
// outcome of that move, which Result and the fields below it carry, and multiOutcome.projects makes of it.
type multiOutcome struct {
	Projects []multiProject `json:"projects"`
	moveOutcome
}

type multiProject struct {
	Path      string   `json:"path"`
	Outcome   string   `json:"outcome"`
	Reason    string   `json:"reason"`
	Target    string   `json:"target"`
	Remaining []string `json:"remaining"`
}

// projects are the projects of the outcome. The move of one folder names no path, so it is the folder asked for.
func (o multiOutcome) projects(dirs []string) []multiProject {
	if len(o.Projects) > 0 || o.Result == "" {
		return o.Projects
	}
	p := multiProject{Path: dirs[0], Target: o.Target, Outcome: o.Result, Remaining: o.Remaining}
	if o.Result != moveMoved {
		p.Reason = strings.TrimSpace(o.FailedStep + " " + o.Error)
	}
	return []multiProject{p}
}

// multiMoved is the answer of the move.
type multiMoved struct {
	dirs []string
	res  multiOutcome
}

func multiMoveArgs(into string, dirs []string) []string {
	return slices.Concat([]string{"source", "move", "--into", into, "--yes", "--output", "json", "--"}, dirs)
}

// askMultiMove asks once for every ticked project: where it goes, whether it is down meanwhile and what stays out
// of the commit. Nothing changes before the answer.
func (m *Model) askMultiMove() tea.Cmd {
	rows := m.tickedRows()
	if len(rows) == 0 {
		m.warn(m.text.Lookup(textMultiNoneTicked))
		return nil
	}
	return m.withOver(m.adm.engine, len(rows), func(note string) tea.Cmd { m.askMultiRows(rows, note); return nil })
}

// askMultiRows asks to move the projects of rows; note names the limits they go over.
func (m *Model) askMultiRows(rows []multiRow, note string) {
	var dirs []string
	for _, r := range rows {
		dirs = append(dirs, r.src.dir)
	}
	t, into := m.text, m.adm.into
	body := func(width int) []string {
		var lines []string
		for _, r := range rows {
			down := t.Lookup(textMultiNoDown)
			if multiDowntime(*r.prev) {
				down = t.Lookup(textMultiDown)
			}
			lines = append(lines, "")
			lines = append(lines, m.wrapped(detailMargin, kittui.StyleText, t.Lookup(textMultiLine, r.src.dir, r.prev.Target, down), width)...)
			if len(r.prev.Excluded) > 0 {
				var left []string
				for _, e := range r.prev.Excluded {
					left = append(left, e.Path)
				}
				lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textMultiLeftOut, strings.Join(left, ", ")), width)...)
			}
		}
		lines = append(lines, m.overLines(note, width)...)
		if m.euid() != 0 {
			lines = append(lines, m.commandLines(multiMoveArgs(into, dirs), width)...)
		}
		return lines
	}
	yes := []kittui.Answer{{Action: actYes, Label: textAnswerYes}, {Action: actNo, Label: textAnswerCancel}}
	m.askSheet(textTitleMulti, t.Lookup(textAskMulti, len(rows), into), t.Lookup(textWhatMulti), body, yes,
		func() tea.Cmd { return m.runMultiMove(into, dirs) })
}

// runMultiMove runs the move of the folders as one command; yes to the question is the only way here.
func (m *Model) runMultiMove(into string, dirs []string) tea.Cmd {
	gen := m.beginSetting()
	return m.runSudo(multiMoveArgs(into, dirs), func(r sudoRun) tea.Cmd {
		msg := settingMsg{gen: gen, op: opMultiMove, name: into}
		// A project that was taken back makes the command exit with a failure, and it still prints its result.
		var got multiOutcome
		if !r.decode(&got) || len(got.projects(dirs)) == 0 {
			msg.err = sudoProblem(r.problem)
		} else {
			msg.res = multiMoved{dirs: dirs, res: got}
		}
		return m.applySetting(msg)
	})
}

// multiDone says what became of each project. A project that did not finish its way back stops the rest, and what
// is left to do by hand is listed; the lists are read again, as even a move that did not finish changed what runs.
func (m *Model) multiDone(res multiMoved, done func(string, ...string)) []tea.Cmd {
	t := m.text
	cmds := []tea.Cmd{m.reloadNow(), m.rereadForeign()}
	projects := res.res.projects(res.dirs)
	moved, halted := 0, ""
	var details []string
	for _, p := range projects {
		switch p.Outcome {
		case movebatch.Moved:
			moved++
			details = append(details, t.Lookup(textMultiMoved, p.Path, p.Target))
		case movebatch.RolledBack:
			details = append(details, t.Lookup(textMultiRolledBack, p.Path, p.Reason))
		case movebatch.Skipped:
			details = append(details, t.Lookup(textMultiSkipped, p.Path, p.Reason))
		case movebatch.NotAttempted:
			details = append(details, t.Lookup(textMultiNotTried, p.Path))
		default:
			halted = p.Path
			details = append(details, t.Lookup(textMultiIncomplete, p.Path, p.Reason))
			for _, r := range p.Remaining {
				details = append(details, t.Lookup(textMoveRemaining, r))
			}
		}
	}
	switch {
	case halted != "":
		m.tell(textTitleMulti, t.Lookup(textMultiHalted, halted), details)
	case moved == len(projects):
		done(t.Lookup(textMultiDone, moved, len(projects)), details...)
	default:
		m.tell(textTitleMulti, t.Lookup(textMultiNotAll, moved, len(projects)), details)
	}
	return cmds
}
