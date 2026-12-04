package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Merging the remote into the local commits of a diverged stack folder: the same two steps as following it (the
// preview, then the question bound to the head and remote commit the preview showed), offered on the same folders.

// actMerge merges the remote; a sign, since every letter is the key of an action already.
const actMerge kittui.ActionID = "merge"

type mergePreview struct {
	folder control.SourceStatus
	res    control.SourceMergeRemoteResult
}

type mergeDone struct {
	path string
	res  control.SourceMergeRemoteResult
}

// askMergeRemote asks to read what merging the remote into the marked folder would do.
func (m *Model) askMergeRemote() tea.Cmd {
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
	m.askSetting(settingChange{title: textTitleMerge, question: t.Lookup(textAskMergePreview, f.Path),
		consequence: t.Lookup(textWhatMergePreview), op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			res, err := cb.SourceMergeRemote(ctx, control.SourceMergeRemoteArgs{Path: f.Path})
			return mergePreview{f, res}, err
		},
		args: m.engineArgs(f.Engine, []string{"source", "merge-remote", "--output", "json", "--", f.Path}),
		decode: func(r sudoRun) (any, bool) {
			var res control.SourceMergeRemoteResult
			if !r.decode(&res) || res.Head == "" || res.Remote == "" {
				return nil, false
			}
			return mergePreview{f, res}, true
		}})
	return nil
}

// finish shows the plan and asks to merge it.
func (p mergePreview) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	t, f, res := m.text, p.folder, p.res
	cb, ctx := m.backend.(ChangesBackend), m.engineCtx(f.Engine)
	args := control.SourceMergeRemoteArgs{Path: f.Path, Head: res.Head, Remote: res.Remote}
	m.askSetting(settingChange{title: textTitleMerge, question: t.Lookup(textAskMerge, len(res.Commits), f.Path),
		consequence: t.Lookup(textWhatMerge), details: m.planDetails(res.Commits, res.Truncated, res.Redeploy), op: opChanges, name: f.Path,
		direct: func(Backend) (any, error) {
			r, err := cb.SourceMergeRemote(ctx, args)
			return mergeDone{f.Path, r}, err
		},
		args: m.engineArgs(f.Engine, []string{"source", "merge-remote", "--head", res.Head, "--remote", res.Remote,
			"--output", "json", "--", f.Path}),
		decode: func(r sudoRun) (any, bool) {
			var out control.SourceMergeRemoteResult
			if !r.decode(&out) || !out.Merged {
				return nil, false
			}
			return mergeDone{f.Path, out}, true
		}})
	return nil
}

// finish names the merge commit.
func (d mergeDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(m.text.Lookup(textDoneMerged, d.path), kittui.Escape(d.res.Commit))
	return m.reloadNow()
}
