package control

// SourceChangesAllCommand lists the local changes of every bound stack folder of the deploy service, grouped by
// stack, each group with whether SourceCommitCommand would take it as it is. Like SourceChangesCommand it only
// reads and shows no content; root and administrators may run it. A folder that cannot be read carries an error
// and leaves the others as they are.
const SourceChangesAllCommand = "source.changes.all"

// The values of SourceChangeGroup.Reason.
const (
	// ChangesHeldConflict is an unresolved merge, or an operation left open in the folder, which holds every group.
	ChangesHeldConflict = "conflict"
	// ChangesHeldRun is a stack of the group with an active run.
	ChangesHeldRun = "run-active"
	// ChangesHeldUnreadable is a stack of the group that does not load.
	ChangesHeldUnreadable = "unreadable"
	// ChangesHeldNotRegular is a path that is no regular file, such as a link.
	ChangesHeldNotRegular = "not-regular"
	// ChangesHeldSecret is a file that looks like a secret, in a folder with a remote.
	ChangesHeldSecret = "secret-like"
	// ChangesHeldTooMany is a group of more than MaxDiscardPaths files.
	ChangesHeldTooMany = "too-many-files"
)

// SourceChangesAllResult answers SourceChangesAllCommand with every bound folder in the order it was bound,
// also one without changes. Groups stop at a budget of encoded bytes well below MaxResponseBytes, and Truncated
// says groups were left out; a group is never cut.
type SourceChangesAllResult struct {
	Folders   []SourceFolderChanges `json:"folders"`
	Truncated bool                  `json:"truncated,omitempty"`
}

// SourceFolderChanges is one bound stack folder. Head is the commit the changes were read at, which
// SourceCommitCommand is bound to. Operation is as in SourceChangesResult. Error says why the folder could not
// be read; it then has no groups.
type SourceFolderChanges struct {
	ID        string              `json:"id"`
	Path      string              `json:"path"`
	Head      string              `json:"head,omitempty"`
	Operation string              `json:"operation,omitempty"`
	Error     string              `json:"error,omitempty"`
	Groups    []SourceChangeGroup `json:"groups"`
}

// SourceChangeGroup is the changes of one stack, or of several stacks that share a changed file. A group without
// a stack holds the files of the folder that belong to none. Reason is empty exactly when Ready is true; Detail
// explains it in words, naming the stack or file it is about. State is a sha256 over the paths, kinds and
// contents of the files of the group, independent of the head, so it tells whether the group is still as it was
// seen; it is empty when a file cannot be hashed (a link out of the folder, too large, gone) or the group has more
// than MaxDiscardPaths files. It holds no content.
type SourceChangeGroup struct {
	Stacks []string       `json:"stacks"`
	Ready  bool           `json:"ready"`
	Reason string         `json:"reason,omitempty"`
	Detail string         `json:"detail,omitempty"`
	State  string         `json:"state,omitempty"`
	Files  []SourceChange `json:"files"`
}
