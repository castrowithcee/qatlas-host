package control

// SourceFollowRemoteCommand lets a bound stack folder whose working copy has commits the remote branch lacks follow
// the remote again. It saves those commits under a ref of its own, refs/qhost/kept/<time>, and moves the branch to the
// remote commit; changes that are not committed stay, and nothing that would overwrite one is done. Without Head and
// Remote it is the preview: it changes nothing and answers the commits that would be left behind and the stacks
// the next poll deploys again, with the head and the remote commit to pass back. With both it follows, and it
// refuses with CodeHeadMoved when either is another commit now. It also refuses while a run is active
// (CodeRunActive), when a stack it touches or deploys again has local changes (CodeLocalChanges), while a merge,
// rebase or cherry-pick is open (CodeInvalid) and when the branch has no commit the remote lacks (CodeInvalid).
// Only root may run it, and it can never be granted.
const SourceFollowRemoteCommand = "source.follow-remote"

// SourceFollowRemoteArgs are the arguments of SourceFollowRemoteCommand: the bound stack folder and the full
// commit ids the preview showed, both empty for the preview.
type SourceFollowRemoteArgs struct {
	Path   string `json:"path"`
	Head   string `json:"head,omitempty"`
	Remote string `json:"remote,omitempty"`
}

// SourceFollowCommit is a local commit that a follow leaves behind. Author and Subject are foreign text with the
// characters replaced that a terminal would act on.
type SourceFollowCommit struct {
	ID      string `json:"id"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

// SourceFollowRemoteResult answers SourceFollowRemoteCommand. Head and Remote are the commits the plan is bound
// to, Commits the local commits (Truncated: there are more), Redeploy the stacks the poll deploys again. Followed
// and Ref are set once the branch followed: Ref holds the local commits.
type SourceFollowRemoteResult struct {
	Path      string               `json:"path"`
	Head      string               `json:"head"`
	Remote    string               `json:"remote"`
	Commits   []SourceFollowCommit `json:"commits"`
	Truncated bool                 `json:"truncated,omitempty"`
	Redeploy  []string             `json:"redeploy"`
	Followed  bool                 `json:"followed,omitempty"`
	Ref       string               `json:"ref,omitempty"`
}

// SourceFollowUndoCommand takes a follow back: it moves the branch to the commit kept under Ref, which stays in
// place. It only works while the branch is at Head, the commit the follow moved it to, and that is still the remote
// commit (CodeHeadMoved otherwise or CodeInvalid), with the refusals of SourceFollowRemoteCommand for a run, local
// changes and an open merge. An unknown ref is CodeNotFound. Only root may run it.
const SourceFollowUndoCommand = "source.follow-undo"

// SourceFollowUndoArgs are the arguments of SourceFollowUndoCommand.
type SourceFollowUndoArgs struct {
	Path string `json:"path"`
	Ref  string `json:"ref"`
	Head string `json:"head"`
}

// SourceFollowUndoResult answers SourceFollowUndoCommand.
type SourceFollowUndoResult struct {
	Path string `json:"path"`
	Ref  string `json:"ref"`
}
