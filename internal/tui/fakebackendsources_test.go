package tui

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (f *fakeBackend) SourceInspect(ctx context.Context, path, url string, include []string) (control.SourceInspectResult, error) {
	f.count("sourceinspect")
	f.mu.Lock()
	f.inspectEngines = append(f.inspectEngines, EngineOf(ctx))
	f.mu.Unlock()
	if err := f.fail("sourceinspect", path); err != nil {
		return control.SourceInspectResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inspectIncludes = append(f.inspectIncludes, slices.Clone(include))
	f.inspectURLs = append(f.inspectURLs, url)
	if res, ok := f.inspectsURL[path]; ok && url != "" {
		return res, nil
	}
	if res, ok := f.inspects[path]; ok {
		return planWithInclude(res, include)
	}
	return control.SourceInspectResult{Path: path, Case: control.SourceCaseReject, Reason: "no such folder in the fake",
		Stacks: []control.SourceStack{}}, nil
}

func (f *fakeBackend) SourceCompare(_ context.Context, args control.SourceCompareArgs) (control.SourceCompareResult, error) {
	f.count("sourcecompare")
	if err := f.fail("sourcecompare", args.Path); err != nil {
		return control.SourceCompareResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.compares = append(f.compares, args)
	return f.compare, nil
}

func (f *fakeBackend) SourceRemote(ctx context.Context, args control.SourceRemoteArgs) (control.SourceRemoteResult, error) {
	if err := f.actCtx(ctx, "sourceremote", args.Path); err != nil {
		return control.SourceRemoteResult{}, err
	}
	f.mu.Lock()
	f.remotes = append(f.remotes, args)
	f.mu.Unlock()
	return control.SourceRemoteResult{ID: "demo-id", Path: args.Path, URL: args.URL, State: args.ExpectState, Branch: "main",
		Head: commitA, Pushed: args.ExpectState != control.SourceRemoteEqual}, nil
}

func (f *fakeBackend) SourceAdd(ctx context.Context, args control.SourceAddArgs) (control.SourceAddResult, error) {
	if err := f.actCtx(ctx, "sourceadd", args.Path); err != nil {
		return control.SourceAddResult{}, err
	}
	f.mu.Lock()
	f.sourceAdds = append(f.sourceAdds, args)
	f.mu.Unlock()
	return control.SourceAddResult{ID: "demo-id", Path: args.Path, Kind: "local", Head: commitA}, nil
}

func (f *fakeBackend) SourceList(context.Context) (control.SourceListResult, error) {
	f.count("sourcelist")
	if err := f.fail("sourcelist", ""); err != nil {
		return control.SourceListResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.folderList, nil
}

func (f *fakeBackend) SourceRemove(ctx context.Context, path string) (control.SourceRemoveResult, error) {
	if err := f.actCtx(ctx, "sourceremove", path); err != nil {
		return control.SourceRemoveResult{}, err
	}
	f.mu.Lock()
	f.removes = append(f.removes, path)
	f.mu.Unlock()
	return control.SourceRemoveResult{ID: "demo-id", Path: path}, nil
}

// SourceChanges answers from changes by path; a folder without an entry has none.
func (f *fakeBackend) SourceChanges(_ context.Context, path string) (control.SourceChangesResult, error) {
	if err := f.fail("sourcechanges", path); err != nil {
		return control.SourceChangesResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	res := control.SourceChangesResult{Path: path, Changes: slices.Clone(f.changes[path]), Operation: f.operations[path]}
	if res.Operation == "merge" {
		res.Head, res.MergeHead = commitA, commitB
	}
	return res, nil
}

// fakeChanges is what the fake keeps of the uncommitted changes: the list source.changes gives by folder, the diff
// by file, and the discards and commits that reached it.
type fakeChanges struct {
	changes  map[string][]control.SourceChange
	diffs    map[string]string
	discards []control.SourceDiscardArgs
	commits  []control.SourceCommitArgs
	// operations is the operation left open by folder, aborts the abort calls that reached it.
	operations map[string]string
	aborts     []control.SourceAbortArgs
	// resolves and mergeCommits are the calls that settle an open merge.
	resolves     []control.SourceResolveArgs
	mergeCommits []control.SourceCommitMergeArgs
	follows      []control.SourceFollowRemoteArgs
	merges       []control.SourceMergeRemoteArgs
	// allChanges is what source.changes.all answers by engine; without an entry the groups come from changes.
	allChanges map[string]control.SourceChangesAllResult
}

// SourceChangesAll groups the files of every folder of the engine by their stack, each group ready.
func (f *fakeBackend) SourceChangesAll(ctx context.Context) (control.SourceChangesAllResult, error) {
	engine := EngineOf(ctx)
	if err := f.act("sourcechangesall", engine); err != nil {
		return control.SourceChangesAllResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if res, ok := f.allChanges[engine]; ok {
		return res, nil
	}
	var res control.SourceChangesAllResult
	for _, src := range f.status.Engine.Sources {
		if src.Engine != "" && engine != "" && src.Engine != engine {
			continue
		}
		folder := control.SourceFolderChanges{ID: src.ID, Path: src.Path, Head: src.Head, Groups: []control.SourceChangeGroup{}}
		for _, c := range f.changes[src.Path] {
			stacks := []string{}
			if c.Stack != "" {
				stacks = append(stacks, c.Stack)
			}
			i := slices.IndexFunc(folder.Groups, func(g control.SourceChangeGroup) bool { return slices.Equal(g.Stacks, stacks) })
			if i < 0 {
				i = len(folder.Groups)
				folder.Groups = append(folder.Groups, control.SourceChangeGroup{Stacks: stacks, Ready: true})
			}
			folder.Groups[i].Files = append(folder.Groups[i].Files, c)
		}
		for i := range folder.Groups {
			folder.Groups[i].State = stateOfFiles(folder.Groups[i].Files)
		}
		res.Folders = append(res.Folders, folder)
	}
	return res, nil
}

// stateOfFiles is an invented state of a group: the same files have the same one.
func stateOfFiles(files []control.SourceChange) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Append(nil, files)))
}

func (f *fakeBackend) SourceDiff(_ context.Context, path, file string) (control.SourceDiffResult, error) {
	if err := f.act("sourcediff", file); err != nil {
		return control.SourceDiffResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return control.SourceDiffResult{Path: path, File: file, Diff: f.diffs[file]}, nil
}

// SourceDiscard takes the files out of the list of their folder.
func (f *fakeBackend) SourceDiscard(_ context.Context, path string, files []string) (control.SourceDiscardResult, error) {
	if err := f.act("sourcediscard", path); err != nil {
		return control.SourceDiscardResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discards = append(f.discards, control.SourceDiscardArgs{Path: path, Files: files})
	f.changes[path] = slices.DeleteFunc(f.changes[path], func(c control.SourceChange) bool { return slices.Contains(files, c.Path) })
	return control.SourceDiscardResult{Path: path, Discarded: files}, nil
}

// SourceCommit empties the list of the folder and answers with commitB.
func (f *fakeBackend) SourceCommit(_ context.Context, args control.SourceCommitArgs) (control.SourceCommitResult, error) {
	if err := f.act("sourcecommit", args.Path); err != nil {
		return control.SourceCommitResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits = append(f.commits, args)
	delete(f.changes, args.Path)
	return control.SourceCommitResult{Path: args.Path, Commit: commitB, Committed: args.Files}, nil
}

// SourceAbort drops the conflict of the folder: the unmerged paths and the open operation.
func (f *fakeBackend) SourceAbort(_ context.Context, args control.SourceAbortArgs) (control.SourceAbortResult, error) {
	if err := f.act("sourceabort", args.Path); err != nil {
		return control.SourceAbortResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.aborts = append(f.aborts, args)
	f.changes[args.Path] = slices.DeleteFunc(f.changes[args.Path], func(c control.SourceChange) bool { return c.Kind == control.ChangeConflict })
	delete(f.operations, args.Path)
	return control.SourceAbortResult{Path: args.Path, Operation: args.Operation}, nil
}

// SourceResolve settles the file: it is a modified file of the list afterwards.
func (f *fakeBackend) SourceResolve(_ context.Context, args control.SourceResolveArgs) (control.SourceResolveResult, error) {
	if err := f.act("sourceresolve", args.Path); err != nil {
		return control.SourceResolveResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resolves = append(f.resolves, args)
	for i, c := range f.changes[args.Path] {
		if c.Path == args.File {
			f.changes[args.Path][i].Kind = control.ChangeModified
		}
	}
	return control.SourceResolveResult{Path: args.Path, File: args.File, Take: args.Take}, nil
}

// SourceCommitMerge ends the merge once no file is left in conflict, as the service does.
func (f *fakeBackend) SourceCommitMerge(_ context.Context, args control.SourceCommitMergeArgs) (control.SourceCommitMergeResult, error) {
	if err := f.act("sourcecommitmerge", args.Path); err != nil {
		return control.SourceCommitMergeResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mergeCommits = append(f.mergeCommits, args)
	for _, c := range f.changes[args.Path] {
		if c.Kind == control.ChangeConflict {
			return control.SourceCommitMergeResult{}, &control.Error{Code: control.CodeInvalid, Message: "some files of the merge are still to be resolved; nothing was committed"}
		}
	}
	f.changes[args.Path] = nil
	delete(f.operations, args.Path)
	return control.SourceCommitMergeResult{Path: args.Path, Commit: commitB}, nil
}

// SourceFollowRemote answers the plan of followRemote, and the follow once head and remote are passed.
func (f *fakeBackend) SourceFollowRemote(_ context.Context, args control.SourceFollowRemoteArgs) (control.SourceFollowRemoteResult, error) {
	if err := f.act("sourcefollow", args.Path); err != nil {
		return control.SourceFollowRemoteResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.follows = append(f.follows, args)
	res := control.SourceFollowRemoteResult{Path: args.Path, Head: commitA, Remote: commitB,
		Commits:  []control.SourceFollowCommit{{ID: commitA, Author: "Ada", Subject: "local tweak"}},
		Redeploy: []string{"web"}}
	if args.Head != "" {
		res.Followed, res.Ref = true, "refs/qhost/kept/20261204T000000Z"
	}
	return res, nil
}

// SourceMergeRemote answers the plan of the merge, and the merge once head and remote are passed.
func (f *fakeBackend) SourceMergeRemote(_ context.Context, args control.SourceMergeRemoteArgs) (control.SourceMergeRemoteResult, error) {
	if err := f.act("sourcemerge", args.Path); err != nil {
		return control.SourceMergeRemoteResult{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.merges = append(f.merges, args)
	res := control.SourceMergeRemoteResult{Path: args.Path, Head: commitA, Remote: commitB,
		Commits:  []control.SourceFollowCommit{{ID: commitA, Author: "Ada", Subject: "local tweak"}},
		Redeploy: []string{"web"}}
	if args.Head != "" {
		res.Merged, res.Commit = true, mergeCommit
	}
	return res, nil
}
