package control

// SourceMergeRemoteCommand lets a bound stack folder whose working copy has commits the remote branch lacks keep
// them: it merges the remote commit into the branch without touching the working copy (git merge-tree, git 2.38
// or later), makes a merge commit with the branch as first and the remote commit as second parent, scans every
// commit that is not on the remote branch for secrets, pushes the merge as a fast-forward and moves the branch to
// it; changes that are not committed stay. Without Head and Remote it is the preview and answers like
// SourceFollowRemoteCommand: it changes nothing and gives the local commits, the stacks the next poll deploys again
// and the head and remote commit to pass back. With both it merges, and it refuses with CodeHeadMoved when either
// is another commit now. It also refuses while a run is active (CodeRunActive), when a stack it touches or deploys
// again has local changes (CodeLocalChanges) or does not load (CodeUnreadable), while a merge, rebase or
// cherry-pick is open, when the branch has nothing to merge (CodeInvalid), with git before 2.38 (CodeInvalid, the
// text names source.follow-remote), on a conflict (CodeInvalid, the text lists the files) and on a secret
// (CodeSecrets); in each case nothing was pushed. There is no undo once it is pushed. Only root may run it, and it
// can never be granted.
const SourceMergeRemoteCommand = "source.merge-remote"

// SourceMergeRemoteArgs are the arguments of SourceMergeRemoteCommand: the bound stack folder and the full commit
// ids the preview showed, both empty for the preview.
type SourceMergeRemoteArgs struct {
	Path   string `json:"path"`
	Head   string `json:"head,omitempty"`
	Remote string `json:"remote,omitempty"`
}

// SourceMergeRemoteResult answers SourceMergeRemoteCommand. The preview fields are those of
// SourceFollowRemoteResult (the Commits are the local commits the merge keeps). Merged and Commit are set once the
// merge is pushed and the branch is at Commit.
type SourceMergeRemoteResult struct {
	Path      string               `json:"path"`
	Head      string               `json:"head"`
	Remote    string               `json:"remote"`
	Commits   []SourceFollowCommit `json:"commits"`
	Truncated bool                 `json:"truncated,omitempty"`
	Redeploy  []string             `json:"redeploy"`
	Merged    bool                 `json:"merged,omitempty"`
	Commit    string               `json:"commit,omitempty"`
}
