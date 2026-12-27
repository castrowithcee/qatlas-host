package control

// SourceRestoreFilesCommand commits the state the named files of a bound stack folder have in the earlier commit
// Commit, with a push when the source has a remote. The files in the folder are neither read nor changed: one that
// differs is a local change afterwards, so its stack gets no run until a person commits or discards it. The undo of a
// change that wrote over a change made by hand uses it. A commit the repository does not have any more is refused with
// CodeNotFound, a stack of the files with an active run with CodeRunActive, and a push as in SourceCommitCommand. Only
// root may run it.
const SourceRestoreFilesCommand = "source.restore-files"

// SourceRestoreFilesArgs are the arguments of SourceRestoreFilesCommand. Files are paths relative to the stack folder
// Path. SudoUID is the person behind the sudo call, named in the commit message.
type SourceRestoreFilesArgs struct {
	Path    string   `json:"path"`
	Files   []string `json:"files"`
	Commit  string   `json:"commit"`
	SudoUID uint32   `json:"sudo_uid,omitempty"`
}

// SourceRestoreFilesResult answers SourceRestoreFilesCommand. Commit is the new commit, empty when the branch had the
// files in that state already.
type SourceRestoreFilesResult struct {
	Path   string `json:"path"`
	Commit string `json:"commit,omitempty"`
}
