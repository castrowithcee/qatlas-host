package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Following the remote of a stack folder whose working copy has commits the branch lacks. The service has no flag for
// the state, but the failed poll names the command; that is the offer. The key first asks for the preview (both
// steps need root, so without it they run `source follow-remote` through sudo), shows the local commits and the stacks
// that are deployed again, and then asks to follow, bound to the head and remote commit the preview showed.

// actFollow follows the remote; a sign, since every letter is the key of an action already.
const actFollow kittui.ActionID = "follow"

func followKeys() []kittui.Action {
	return []kittui.Action{act(actFollow, kittui.LevelLetter, textKeyFollow, "~"), act(actMerge, kittui.LevelLetter, textKeyMerge, "_")}
}

// followCommand is the word of the command that the failed poll of a diverged folder names.
const followCommand = "source follow-remote"

// folderDiverged reports whether the poll of the folder f failed for commits the remote lacks.
func folderDiverged(f control.SourceStatus) bool {
	return f.Kind == control.SourceKindRemote && strings.Contains(f.PollError, followCommand)
}

// followHint is the key where the marked folder has diverged.
func (m *Model) followHint(f control.SourceStatus) []kittui.Hint {
	if !folderDiverged(f) {
		return nil
	}
	return []kittui.Hint{{Action: actFollow, Label: textKeyFollow, Priority: 2}, {Action: actMerge, Label: textKeyMerge, Priority: 2}}
}

// followPreview is the answer of the first step; followDone the answer of the second.
type followPreview struct {
	folder control.SourceStatus
	res    control.SourceFollowRemoteResult
}

type followDone struct {
	path string
	res  control.SourceFollowRemoteResult
}

// askFollowRemote asks to read what following the remote of the marked folder would do.
func (m *Model) askFollowRemote() tea.Cmd {
	f, ok := m.selectedFolder()
	cb, can := m.backend.(ChangesBackend)
	if !ok || !can {
		return nil
	}
	if !folderDiverged(f) {
		m.warn(m.text.Lookup(textFollowNone, f.Path))
		return nil
	}
	t, ctx := m.text, m.engineCtx(f.Engine)
	m.askSetting(settingChange{title: textTitleFollow, question: t.Lookup(textAskFollowPreview, f.Path),
		consequence: t.Lookup(textWhatFollowPreview), op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			res, err := cb.SourceFollowRemote(ctx, control.SourceFollowRemoteArgs{Path: f.Path})
			return followPreview{f, res}, err
		},
		args: m.engineArgs(f.Engine, []string{"source", "follow-remote", "--output", "json", "--", f.Path}),
		decode: func(r sudoRun) (any, bool) {
			var res control.SourceFollowRemoteResult
			if !r.decode(&res) || res.Head == "" || res.Remote == "" {
				return nil, false
			}
			return followPreview{f, res}, true
		}})
	return nil
}

// planDetails lists the local commits and the stacks deployed again, as the follow and the merge show them.
func (m *Model) planDetails(commits []control.SourceFollowCommit, truncated bool, redeploy []string) []string {
	t := m.text
	var details []string
	for _, c := range commits {
		details = append(details, t.Lookup(textFollowCommit, short(c.ID), kittui.Escape(c.Subject), kittui.Escape(c.Author)))
	}
	if truncated {
		details = append(details, t.Lookup(textFollowMore))
	}
	if len(redeploy) > 0 {
		details = append(details, t.Lookup(textFollowRedeploy, kittui.Escape(strings.Join(redeploy, ", "))))
	}
	return details
}

// finish shows the plan and asks to follow it.
func (p followPreview) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	t, f, res := m.text, p.folder, p.res
	details := m.planDetails(res.Commits, res.Truncated, res.Redeploy)
	cb, ctx := m.backend.(ChangesBackend), m.engineCtx(f.Engine)
	args := control.SourceFollowRemoteArgs{Path: f.Path, Head: res.Head, Remote: res.Remote}
	m.askSetting(settingChange{title: textTitleFollow, question: t.Lookup(textAskFollow, len(res.Commits), f.Path),
		consequence: t.Lookup(textWhatFollow), details: details, op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			r, err := cb.SourceFollowRemote(ctx, args)
			return followDone{f.Path, r}, err
		},
		args: m.engineArgs(f.Engine, []string{"source", "follow-remote", "--head", res.Head, "--remote", res.Remote,
			"--output", "json", "--", f.Path}),
		decode: func(r sudoRun) (any, bool) {
			var out control.SourceFollowRemoteResult
			if !r.decode(&out) || !out.Followed {
				return nil, false
			}
			return followDone{f.Path, out}, true
		}})
	return nil
}

// finish names the ref that holds the local commits.
func (d followDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneFollowed, d.path), kittui.Escape(d.res.Ref))
	return m.reloadNow()
}
