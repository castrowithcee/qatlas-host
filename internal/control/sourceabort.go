package control

// SourceAbortCommand takes a folder back to its state before the merge, rebase, cherry-pick, revert or mailbox
// apply that was left open in it, or restores just the unmerged paths when no operation is open (a conflicting
// stash pop); the stash stays and untracked and ignored files are never touched. Operation and Files are the
// conflict as SourceChangesCommand listed it, with the paths of kind ChangeConflict: when the folder has another
// conflict now, it is refused with CodeConflictChanged and nothing is changed, and CodeNoConflict answers a
// folder with none. Every stack of the folder, or of the paths without an operation, must have no active run
// (CodeRunActive). Only root may run it.
const SourceAbortCommand = "source.abort"

// MaxAbortPaths bounds the files of one SourceAbortCommand.
const MaxAbortPaths = 1000

// SourceAbortArgs are the arguments of SourceAbortCommand. Operation is empty for unmerged paths without an
// operation.
type SourceAbortArgs struct {
	Path      string   `json:"path"`
	Operation string   `json:"operation,omitempty"`
	Files     []string `json:"files,omitempty"`
}

// SourceAbortResult answers SourceAbortCommand with the operation that was aborted.
type SourceAbortResult struct {
	Path      string `json:"path"`
	Operation string `json:"operation,omitempty"`
}
