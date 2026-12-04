package tui

import (
	"context"
	"errors"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The resolution of an open merge in the view Changes: each file that is in conflict is taken from the checked-out
// branch (mine), from the merged one (theirs) or as the person edited it, and once no file is left the merge is
// committed. Only a merge is offered this; any other open operation can only be aborted. Both actions need root like
// the others of the view and bind to the head and merge head as the list read them.

// The actions of the view that settle a merge. Each key is a sign no other action of the Stacks area uses.
const (
	actTakeMine     kittui.ActionID = "takemine"
	actTakeTheirs   kittui.ActionID = "taketheirs"
	actEditConflict kittui.ActionID = "editconflict"
	actCommitMerge  kittui.ActionID = "commitmerge"
)

const (
	takeMineKey, takeTheirsKey, editConflictKey, commitMergeKey = "(", ")", "}", "{"

	takeMine, takeTheirs, takeWorking = "mine", "theirs", "working"
)

func resolveKeys() []kittui.Action {
	return []kittui.Action{
		act(actTakeMine, kittui.LevelLetter, textKeyTakeMine, takeMineKey),
		act(actTakeTheirs, kittui.LevelLetter, textKeyTakeTheirs, takeTheirsKey),
		act(actEditConflict, kittui.LevelLetter, textKeyEditConflict, editConflictKey),
		act(actCommitMerge, kittui.LevelLetter, textKeyCommitMerge, commitMergeKey),
	}
}

func (b *ChannelBackend) SourceResolve(ctx context.Context, args control.SourceResolveArgs) (res control.SourceResolveResult, err error) {
	err = b.call(ctx, control.SourceResolveCommand, args, &res)
	return res, err
}

// SourceCommitMerge pushes the merge, so it has the limit of a call that reaches the remote.
func (b *ChannelBackend) SourceCommitMerge(ctx context.Context, args control.SourceCommitMergeArgs) (res control.SourceCommitMergeResult, err error) {
	err = client.Do(ctx, b.endpoint, remoteCallLimit, control.SourceCommitMergeCommand, args, &res)
	return res, err
}

// openMerge reports a merge left open that the service named the commits of, which is the only one to settle here.
func (c *stackChanges) openMerge() bool {
	return c.res.Operation == "merge" && c.res.Head != "" && c.res.MergeHead != ""
}

// mergeReady reports an open merge without a file in conflict, which only its commit is left of.
func (c *stackChanges) mergeReady() bool {
	if !c.openMerge() {
		return false
	}
	for _, ch := range c.res.Changes {
		if ch.Kind == control.ChangeConflict {
			return false
		}
	}
	return true
}

// selectedConflict is the marked file of the list while it is one of an open merge that can be settled.
func (m *Model) selectedConflict(c *stackChanges) (control.SourceChange, bool) {
	ch, ok := m.selectedChange()
	return ch, ok && ch.Kind == control.ChangeConflict && c.openMerge()
}

// resolveAction acts on the keys that settle a merge, only where the list offers them.
func (m *Model) resolveAction(c *stackChanges, id kittui.ActionID) (tea.Cmd, bool) {
	if id == actCommitMerge {
		if !c.mergeReady() {
			return nil, false
		}
		return m.askCommitMerge(), true
	}
	ch, ok := m.selectedConflict(c)
	if !ok {
		return nil, false
	}
	switch id {
	case actTakeMine:
		return m.askResolve(ch.Path, takeMine), true
	case actTakeTheirs:
		return m.askResolve(ch.Path, takeTheirs), true
	case actEditConflict:
		return m.editConflict(ch.Path), true
	}
	return nil, false
}

// resolveButtons are the buttons that settle the merge of the list. The commit and the discard are left out while a
// merge is open: the service refuses both.
func (m *Model) resolveButtons(c *stackChanges) []kittui.Hint {
	switch {
	case c.mergeReady():
		return []kittui.Hint{{Action: actCommitMerge, Label: textKeyCommitMerge}}
	case c.openMerge():
		if _, ok := m.selectedConflict(c); ok {
			return []kittui.Hint{{Action: actTakeMine, Label: textKeyTakeMine}, {Action: actTakeTheirs, Label: textKeyTakeTheirs},
				{Action: actEditConflict, Label: textKeyEditConflict}}
		}
	}
	return nil
}

// resolved is a file that was settled; mergeCommitted a merge that was committed and published.
type resolved struct{ control.SourceResolveResult }

func (r resolved) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneResolved, r.File))
	return tea.Batch(m.reloadNow(), m.readChanges())
}

type mergeCommitted struct {
	control.SourceCommitMergeResult
}

func (r mergeCommitted) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneMergeCommitted, r.Path, short(r.Commit)))
	return tea.Batch(m.reloadNow(), m.readChanges())
}

// mergeRefused is a resolve or a merge commit the service refused, with the words for its code.
type mergeRefused struct {
	title kittui.TextID
	text  kittui.TextID
	arg   string
}

func (r mergeRefused) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	text := m.text.Lookup(r.text)
	if r.arg != "" {
		text = m.text.Lookup(r.text, r.arg)
	}
	m.tell(r.title, text, nil)
	return tea.Batch(m.reloadNow(), m.readChanges())
}

// mergeRefusals are the refusals by code that need no look at the message.
var mergeRefusals = map[string]mergeRefused{
	control.CodeHeadMoved:       {textTitleResolve, textRefusedMergeChanged, ""},
	control.CodeConflictChanged: {textTitleResolve, textRefusedMergeChanged, ""},
	control.CodeNoConflict:      {textTitleResolve, textRefusedMergeChanged, ""},
	control.CodeNotChanged:      {textTitleResolve, textRefusedMergeChanged, ""},
	control.CodeRunActive:       {textTitleResolve, textRefusedMergeRun, ""},
	control.CodeSecrets:         {textTitleCommitRefused, textRefusedSecrets, ""},
	control.CodePushRejected:    {textTitleCommitRefused, textRefusedPush, ""},
	control.CodeUnreadable:      {textTitleCommitRefused, textRefusedUnreadable, ""},
	codeConfigInvalid:           {textTitleCommitRefused, textRefusedUnreadable, ""},
}

// mergeRefusal turns the code and message of a refusal into its words; file names the path of a resolve.
func mergeRefusal(code, message, file string) (mergeRefused, bool) {
	if r, ok := mergeRefusals[code]; ok {
		return r, true
	}
	if code != control.CodeInvalid {
		return mergeRefused{}, false
	}
	switch {
	case strings.Contains(message, "conflict markers"):
		return mergeRefused{textTitleResolve, textRefusedMarkers, file}, true
	case strings.Contains(message, "still to be resolved"):
		return mergeRefused{textTitleCommitRefused, textRefusedUnresolved, ""}, true
	case isConflictRefusal(code, message):
		return mergeRefused{textTitleResolve, textRefusedNotMerge, ""}, true
	}
	return mergeRefused{}, false
}

// resolveAnswer and commitMergeAnswer turn a refusal of the service into its words; any other failure stays one.
func resolveAnswer(res control.SourceResolveResult, err error, file string) (any, error) {
	if r, ok := refusalOf(err, file); ok {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	return resolved{res}, nil
}

func commitMergeAnswer(res control.SourceCommitMergeResult, err error) (any, error) {
	if r, ok := refusalOf(err, ""); ok {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	return mergeCommitted{res}, nil
}

func refusalOf(err error, file string) (mergeRefused, bool) {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return mergeRefused{}, false
	}
	return mergeRefusal(remote.Code, remote.Message, file)
}

// askResolve asks to settle the file of the open merge with take, at the commits the list was read at.
func (m *Model) askResolve(file, take string) tea.Cmd {
	c, t := &m.sf.changes, m.text
	cb, can := m.backend.(ChangesBackend)
	if !can || !c.openMerge() {
		return nil
	}
	ask, what := textAskResolveMine, textWhatResolveMine
	switch take {
	case takeTheirs:
		ask, what = textAskResolveTheirs, textWhatResolveTheirs
	case takeWorking:
		ask, what = textAskResolveWorking, textWhatResolveWorking
	}
	f := c.folder
	a := control.SourceResolveArgs{Path: f.Path, File: file, Take: take, Head: c.res.Head, MergeHead: c.res.MergeHead}
	ctx := m.engineCtx(f.Engine)
	m.askSetting(settingChange{title: textTitleResolve, question: t.Lookup(ask, file), consequence: t.Lookup(what),
		danger: take != takeWorking, op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			res, err := cb.SourceResolve(ctx, a)
			return resolveAnswer(res, err, file)
		},
		args: m.engineArgs(f.Engine, []string{"source", "resolve", "--take", take, "--yes", "--output", "json", "--", f.Path, file}),
		decode: func(r sudoRun) (any, bool) {
			var res control.SourceResolveResult
			if r.decode(&res) && res.Path != "" {
				return resolved{res}, true
			}
			if ref, ok := mergeRefusal(r.code, r.problem, file); ok {
				return ref, true
			}
			return nil, false
		}})
	return nil
}

// askCommitMerge asks to commit the merge whose files are all settled, with the warning that it is pushed.
func (m *Model) askCommitMerge() tea.Cmd {
	c, t := &m.sf.changes, m.text
	cb, can := m.backend.(ChangesBackend)
	if !can || !c.mergeReady() {
		return nil
	}
	f, head, mergeHead := c.folder, c.res.Head, c.res.MergeHead
	what, remote := textWhatCommitMergeLocal, ""
	if f.Kind == control.SourceKindRemote {
		what, remote = textWhatCommitMergeRemote, t.Lookup(textSudoRemoteGit)
	}
	ctx, uid := m.engineCtx(f.Engine), uint32(m.humanUID())
	m.askSetting(settingChange{title: textTitleCommitMerge, question: t.Lookup(textAskCommitMerge, short(mergeHead), short(head), f.Path),
		consequence: t.Lookup(what), remote: remote, danger: true, op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			res, err := cb.SourceCommitMerge(ctx, control.SourceCommitMergeArgs{Path: f.Path, Head: head, MergeHead: mergeHead, SudoUID: uid})
			return commitMergeAnswer(res, err)
		},
		args: m.engineArgs(f.Engine, []string{"source", "commit-merge", "--head", head, "--merge-head", mergeHead, "--yes", "--output", "json", "--", f.Path}),
		decode: func(r sudoRun) (any, bool) {
			var res control.SourceCommitMergeResult
			if r.decode(&res) && res.Commit != "" {
				return mergeCommitted{res}, true
			}
			if ref, ok := mergeRefusal(r.code, r.problem, ""); ok {
				return ref, true
			}
			return nil, false
		}})
	return nil
}

// editConflict hands the file to the editor as the browser of the folder does, and asks to settle it with the file as
// the editor left it. Without a change in the editor it asks as well, for a file that was edited elsewhere; a file
// that still has markers is refused by the service with the words for it.
func (m *Model) editConflict(file string) tea.Cmd {
	c := &m.sf.changes
	f := c.folder
	v := m.stackViewOf(f.Path)
	cmd := m.editFile(v, path.Join(f.Path, file), kittui.FileRegular)
	if v.edit != nil {
		v.edit.after = func() tea.Cmd {
			if c.open && c.folder.Path == f.Path && c.openMerge() {
				return m.askResolve(file, takeWorking)
			}
			return nil
		}
	}
	return cmd
}

// conflictWarning is the line over the list while a conflict is open; for a merge it names the keys that settle it.
func (m *Model) conflictWarning(c *stackChanges) string {
	t, op := m.text, m.operationText(c.res.Operation)
	switch {
	case c.mergeReady():
		return t.Lookup(textMergeReady, op, commitMergeKey, abortKey)
	case c.openMerge():
		return t.Lookup(textMergeOpen, op, takeMineKey, takeTheirsKey, editConflictKey, commitMergeKey, abortKey)
	}
	return t.Lookup(textConflictOpen, op, abortKey)
}
