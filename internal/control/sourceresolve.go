package control

// SourceResolveCommand resolves one unmerged path of a merge that was left open in a bound stack folder: Take
// is "mine" (the checked-out branch), "theirs" (the merged branch) or "working" (the file as the folder has it,
// refused with CodeInvalid while it still has conflict markers). Head and MergeHead are the full commit ids
// SourceChangesCommand named for the merge; another head is refused with CodeHeadMoved, another merge with
// CodeConflictChanged, a folder without a conflict with CodeNoConflict, a path that is no unresolved conflict
// with CodeNotChanged, and any other open operation (a rebase, a cherry-pick) with CodeInvalid: those can only
// be aborted. The stack of the path must have no active run (CodeRunActive). Only root may run it, and no grant
// covers it.
const SourceResolveCommand = "source.resolve"

// SourceResolveArgs are the arguments of SourceResolveCommand.
type SourceResolveArgs struct {
	Path      string `json:"path"`
	File      string `json:"file"`
	Take      string `json:"take"`
	Head      string `json:"head"`
	MergeHead string `json:"merge_head"`
}

// SourceResolveResult answers SourceResolveCommand with the path that was resolved and how.
type SourceResolveResult struct {
	Path string `json:"path"`
	File string `json:"file"`
	Take string `json:"take"`
}

// SourceCommitMergeCommand ends a merge whose paths are all resolved: it commits it with the two parents, scans
// the commits it would publish for secrets (CodeSecrets), pushes it as a fast-forward when the source has a
// remote (CodePushRejected) and only then moves the branch. There is no undo after the push. Head and MergeHead
// are bound as for SourceResolveCommand; a path that is still unresolved is refused with CodeInvalid. Every
// stack of the folder must have no active run (CodeRunActive) and must load (CodeUnreadable), and nothing
// overrides that. Only root may run it, and no grant covers it.
const SourceCommitMergeCommand = "source.commit-merge"

// SourceCommitMergeArgs are the arguments of SourceCommitMergeCommand. SudoUID is the person behind the sudo
// call, named in the commit message; only root reaches the command, so the field is as trustworthy as the caller.
type SourceCommitMergeArgs struct {
	Path      string `json:"path"`
	Head      string `json:"head"`
	MergeHead string `json:"merge_head"`
	SudoUID   uint32 `json:"sudo_uid,omitempty"`
}

// SourceCommitMergeResult answers SourceCommitMergeCommand with the merge commit.
type SourceCommitMergeResult struct {
	Path   string `json:"path"`
	Commit string `json:"commit"`
}
