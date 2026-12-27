package engine

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// folderComparer is implemented by a WorkingCopy that can compare many folders, each with a commit of its own, at
// once; see gitrepo.Repo.ChangedSince.
type folderComparer interface {
	ChangedSince(ctx context.Context, to string, folders []gitrepo.FolderSince) (map[gitrepo.FolderSince]bool, error)
}

// diffCache asks git once per pair of commits.
type diffCache struct {
	ctx  context.Context
	copy WorkingCopy
	memo map[[2]string][]string
	// known are the answers of ask by the commit the folders were compared with.
	known map[string]map[gitrepo.FolderSince]bool
}

func newDiffCache(ctx context.Context, wc WorkingCopy) *diffCache {
	return &diffCache{ctx: ctx, copy: wc, memo: map[[2]string][]string{}, known: map[string]map[gitrepo.FolderSince]bool{}}
}

// ask compares the deployed commits of the stacks with each of the commits with one git each. After updates every stack
// has a deployed commit of its own, so without it changed would run git for each of them. What stays open here,
// changed asks for.
func (d *diffCache) ask(s State, list []stacks.Stack, to ...string) *diffCache {
	c, ok := d.copy.(folderComparer)
	if !ok {
		return d
	}
	for _, commit := range slices.Compact(to) {
		var folders []gitrepo.FolderSince
		for _, st := range list {
			if from := s.Stacks[st.Name].Deployed; from != "" && from != commit {
				folders = append(folders, gitrepo.FolderSince{Folder: st.Folder, Commit: from})
			}
		}
		if len(folders) < 2 {
			continue
		}
		if got, err := c.ChangedSince(d.ctx, commit, folders); err == nil {
			d.known[commit] = got
		}
	}
	return d
}

// changed reports whether the stack differs between its deployed commit and to; a stack without a deployed
// commit always does.
func (d *diffCache) changed(deployed, to, name string) (bool, error) {
	if deployed == "" {
		return true, nil
	}
	if deployed == to {
		return false, nil
	}
	if changed, ok := d.known[to][gitrepo.FolderSince{Folder: name, Commit: deployed}]; ok {
		return changed, nil
	}
	key := [2]string{deployed, to}
	list, ok := d.memo[key]
	if !ok {
		var err error
		if list, err = d.copy.ChangedFolders(d.ctx, deployed, to); err != nil {
			return false, err
		}
		d.memo[key] = list
	}
	return slices.Contains(list, name), nil
}
