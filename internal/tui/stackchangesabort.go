package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The conflict of a stack folder in the view Changes: a merge, rebase or other operation left open, or unmerged paths
// without one. The action Abort conflict takes the folder back to before it; it needs root like the other actions of
// the view, and binds to the operation and the paths as the list read them.

// actAbort is the action of the view that aborts the conflict; it is offered only while the list holds one.
const actAbort kittui.ActionID = "abortconflict"

// abortKey is the b of abort, the first letter of its name that no other action of the Stacks area holds.
const abortKey = "b"

func abortKeys() []kittui.Action {
	return []kittui.Action{act(actAbort, kittui.LevelLetter, textKeyAbort, abortKey)}
}

var _ ChangesBackend = (*ChannelBackend)(nil)

func (b *ChannelBackend) SourceAbort(ctx context.Context, args control.SourceAbortArgs) (res control.SourceAbortResult, err error) {
	err = client.Do(ctx, b.endpoint, remoteCallLimit, control.SourceAbortCommand, args, &res)
	return res, err
}

// conflictOf is the operation left open and the unmerged paths of the list, as the abort binds to them.
func (c *stackChanges) conflictOf() (operation string, files []string) {
	for _, ch := range c.res.Changes {
		if ch.Kind == control.ChangeConflict {
			files = append(files, ch.Path)
		}
	}
	return c.res.Operation, files
}

// hasConflict reports whether the list holds a conflict.
func (c *stackChanges) hasConflict() bool {
	op, files := c.conflictOf()
	return op != "" || len(files) > 0
}

// operationText is the words for an open operation; without one, for the unmerged paths alone.
func (m *Model) operationText(op string) string {
	id := textOpConflict
	switch op {
	case "merge":
		id = textOpMerge
	case "cherry-pick":
		id = textOpCherryPick
	case "revert":
		id = textOpRevert
	case "rebase":
		id = textOpRebase
	case "am":
		id = textOpAm
	}
	return m.text.Lookup(id)
}

// aborted is a conflict that was taken back.
type aborted struct{ control.SourceAbortResult }

func (a aborted) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneAborted, a.Path))
	return tea.Batch(m.reloadNow(), m.readChanges())
}

// abortRefused is an abort the service refused because the conflict is gone or not the one that was read.
type abortRefused struct{ text kittui.TextID }

func (r abortRefused) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	m.tell(textTitleAbort, m.text.Lookup(r.text), nil)
	return tea.Batch(m.reloadNow(), m.readChanges())
}

// conflictRefused is a commit or discard the service refused because the folder holds a conflict; it names the way out.
type conflictRefused struct{}

func (conflictRefused) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	m.tell(textTitleConflictOpen, m.text.Lookup(textRefusedConflict, abortKey), nil)
	return tea.Batch(m.reloadNow(), m.readChanges())
}

// isConflictRefusal reports whether a refusal is the one for a folder with a conflict, which names qhost source abort.
func isConflictRefusal(code, message string) bool {
	return code == control.CodeInvalid && strings.Contains(message, "qhost source abort")
}

// abortAnswer turns a refusal of the service into its words; any other failure stays one.
func abortAnswer(res control.SourceAbortResult, err error) (any, error) {
	if text, ok := abortRefusals[errorCode(err)]; ok {
		return abortRefused{text}, nil
	}
	if err != nil {
		return nil, err
	}
	return aborted{res}, nil
}

var abortRefusals = map[string]kittui.TextID{
	control.CodeNoConflict: textRefusedNoConflict, control.CodeConflictChanged: textRefusedConflictChanged,
	control.CodeRunActive: textRefusedAbortRun,
}

// askAbort asks to abort the conflict of the list, with the operation and the paths in the question.
func (m *Model) askAbort() tea.Cmd {
	c, t := &m.sf.changes, m.text
	operation, files := c.conflictOf()
	if len(files) == 0 && operation == "" {
		return nil
	}
	if len(files) > control.MaxAbortPaths {
		m.warn(t.Lookup(textChangesCut))
		return nil
	}
	f, ab := c.folder, control.SourceAbortArgs{Path: c.folder.Path, Operation: operation, Files: files}
	details := append([]string{m.operationText(operation)}, files[:min(len(files), shownEntries)]...)
	if len(files) > shownEntries {
		details = append(details, t.Lookup(textMoreEntries, len(files)-shownEntries))
	}
	ctx := m.engineCtx(f.Engine)
	cb, can := m.backend.(ChangesBackend)
	if !can {
		return nil
	}
	m.askSetting(settingChange{title: textTitleAbort, question: t.Lookup(textAskAbort, f.Path),
		consequence: t.Lookup(textWhatAbort), details: details, danger: true, op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			res, err := cb.SourceAbort(ctx, ab)
			return abortAnswer(res, err)
		},
		args: m.engineArgs(f.Engine, []string{"source", "abort", "--yes", "--output", "json", "--", f.Path}),
		decode: func(r sudoRun) (any, bool) {
			var res control.SourceAbortResult
			if r.decode(&res) && res.Path != "" {
				return aborted{res}, true
			}
			if text, ok := abortRefusals[r.code]; ok {
				return abortRefused{text}, true
			}
			return nil, false
		}})
	return nil
}
