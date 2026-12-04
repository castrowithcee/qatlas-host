package control

// SourceMoveCommand previews the move of a running Compose project from a folder outside every source into a
// source that exists. It only reads: no file is written, no container is touched and nothing is fetched.
const SourceMoveCommand = "source.move"

// The codes of SourceMoveIssue. A code names one condition, in Blocks or in Warnings.
const (
	// MoveRootStack: the source is one root stack, so no second stack fits.
	MoveRootStack = "root-stack"
	// MoveSourceUnreadable: the stacks of the source cannot be read.
	MoveSourceUnreadable = "source-unreadable"
	// MoveTargetExists: the target folder exists already, or cannot be told to exist.
	MoveTargetExists = "target-exists"
	// MoveTargetOverlaps: the target folder overlaps the stack folder of another source.
	MoveTargetOverlaps = "target-overlaps"
	// MoveTargetName: the folder name cannot be the name of a stack folder.
	MoveTargetName = "target-name"
	// MoveOtherFilesystem: the project folder and the source are on different file systems.
	MoveOtherFilesystem = "other-filesystem"
	// MoveEngineDiffers: the project runs in another Docker engine than the source.
	MoveEngineDiffers = "engine-differs"
	// MoveNameTaken: a stack of that name exists already.
	MoveNameTaken = "name-taken"
	// MoveProjectName: the Compose project name would change.
	MoveProjectName = "project-name-changes"
	// MoveAbsoluteBind: a bind mount names a path inside the old folder as an absolute path.
	MoveAbsoluteBind = "absolute-bind-mount"
	// MoveSecretsInEnv: .env holds values of secret-like keys.
	MoveSecretsInEnv = "secrets-in-env"
	// MoveFolderRejected: the folder cannot be looked at as a project folder (overlaps a source, lies in a repository...).
	MoveFolderRejected = "folder-rejected"
	// MoveNotAProject: the folder is not one Compose project with its compose file at the root.
	MoveNotAProject = "not-a-project"
	// MoveIsRepository: the folder has a repository of its own.
	MoveIsRepository = "project-is-repository"
	// MoveStackUnreadable: the project cannot be read.
	MoveStackUnreadable = "stack-unreadable"
	// MoveFixedTags: images with a fixed tag, which qhost cannot update.
	MoveFixedTags = "fixed-tags"
	// MoveDowntime: the containers are recreated.
	MoveDowntime = "downtime"
	// MoveNotChecked: an engine or a deploy service could not be asked, or the containers were not read.
	MoveNotChecked = "not-checked"
)

// SourceMoveArgs are the arguments of SourceMoveCommand. Path is the folder of the project and Into the folder
// of a source of this service. Include is the choice of files as for SourceInspectArgs.
type SourceMoveArgs struct {
	Path    string   `json:"path"`
	Into    string   `json:"into"`
	Include []string `json:"include,omitempty"`
}

// SourceMoveIssue is a block or a warning: the condition, why it matters and what to do. Items are the keys,
// paths or names the condition is about; they are data of the folder, and never hold a value of an env file.
type SourceMoveIssue struct {
	Code   string   `json:"code"`
	Reason string   `json:"reason"`
	Fix    string   `json:"fix"`
	Items  []string `json:"items,omitempty"`
}

// SourceMoveRunning is a container that runs from the folder of the project, in the engine of the service.
type SourceMoveRunning struct {
	Container string `json:"container"`
	Project   string `json:"project"`
}

// SourceMoveResult answers SourceMoveCommand. Target is the folder the project would get in the source. Project
// is the Compose project name now, from the running containers, else from the folder; NewProject is the name the
// target would give it, empty when it cannot be told. Included holds the files that were chosen with Include,
// among PlannedFiles, with the reason they would be left out for. PlannedFiles, Excluded and Ignore are what the commit
// into the source would hold and what it would leave out, as source.inspect lists them for a folder of files,
// relative to the project folder; BindMounts are the bind-mount sources of the project below its folder, relative to
// it, whose group and mode the move leaves alone; PublishedPorts are the host ports the project publishes over tcp,
// sorted, without those given by a variable. SourceKind is SourceKindRemote or SourceKindLocal. Running lists the
// containers of the folder in the engine of the service; ContainersChecked and ContainersError say whether the
// engine could be asked. The client adds Engine, the Docker engine of the source, ProjectEngines, the engines in
// which containers of the folder run, and EnginesNotChecked.
//
// Stack is the check of the stack as source.inspect shows it for a folder: the verdict per function and the
// findings. It informs and never blocks; it is nil when the project cannot be read.
//
// A project can be moved when Blocks is empty. Every block and warning names its reason and the fix.
type SourceMoveResult struct {
	Path              string              `json:"path"`
	Into              string              `json:"into"`
	Target            string              `json:"target,omitempty"`
	SourceKind        string              `json:"source_kind,omitempty"`
	Engine            string              `json:"engine,omitempty"`
	Project           string              `json:"project,omitempty"`
	NewProject        string              `json:"new_project,omitempty"`
	Blocks            []SourceMoveIssue   `json:"blocks"`
	Warnings          []SourceMoveIssue   `json:"warnings"`
	PlannedFiles      []string            `json:"planned_files,omitempty"`
	BindMounts        []string            `json:"bind_mounts,omitempty"`
	PublishedPorts    []int               `json:"published_ports,omitempty"`
	Excluded          []SourceExcluded    `json:"excluded,omitempty"`
	Included          []SourceExcluded    `json:"included,omitempty"`
	Ignore            *SourceIgnore       `json:"ignore,omitempty"`
	Running           []SourceMoveRunning `json:"running,omitempty"`
	ProjectEngines    []string            `json:"project_engines,omitempty"`
	ContainersChecked bool                `json:"containers_checked"`
	ContainersError   string              `json:"containers_error,omitempty"`
	EnginesNotChecked []EngineNotChecked  `json:"engines_not_checked,omitempty"`
	SecretsEnv        *SecretsEnvChange   `json:"secrets_env,omitempty"`
	Stack             *SourceStack        `json:"stack,omitempty"`
}

// SecretsEnvChange is the change the move plans for a secrets.env that other users can reach: Path is the file in
// the folder as it is now, From and To its mode before and after, as four octal digits, GroupRead whether the
// group of the service account also gets read permission (a rootless engine). The owner never changes. The client
// adds it to the preview; no content is part of it.
type SecretsEnvChange struct {
	Path      string `json:"path"`
	From      string `json:"from"`
	To        string `json:"to"`
	GroupRead bool   `json:"group_read"`
}

// SourceFolderCommitCommand commits a project folder that lies in a source and is not versioned yet, with a
// push when the source has a remote. The service plans the files of the folder as the preview of SourceMoveCommand
// does and refuses unless Files is exactly that plan, and unless Head is still the head of the working copy
// (CodeHeadMoved). It writes the lines of the plan into the .gitignore of the folder, which the commit holds.
// The folder is a plain name below the source. A push the remote did not take gives CodePushRejected and
// secret-like files CodeSecrets; a refusal leaves the folder as it was. Only root may run it.
const SourceFolderCommitCommand = "source.commit-folder"

// SourceFolderCommitArgs are the arguments of SourceFolderCommitCommand. Path is the folder of the source,
// Folder the name of the project folder in it, Files the planned files relative to Folder, as the preview lists
// them, Include the files chosen in it. SudoUID is the person behind the sudo call, named in the commit message.
type SourceFolderCommitArgs struct {
	Path    string   `json:"path"`
	Folder  string   `json:"folder"`
	Files   []string `json:"files"`
	Include []string `json:"include,omitempty"`
	Head    string   `json:"head"`
	SudoUID uint32   `json:"sudo_uid,omitempty"`
}

// SourceFolderCommitResult answers SourceFolderCommitCommand with the new commit, the committed files relative
// to the source, and the change to the .gitignore of the folder, nil when there was none.
type SourceFolderCommitResult struct {
	Path      string        `json:"path"`
	Folder    string        `json:"folder"`
	Commit    string        `json:"commit"`
	Committed []string      `json:"committed"`
	Ignore    *SourceIgnore `json:"ignore,omitempty"`
}

// SourceFolderRevertCommand takes back the commit of SourceFolderCommitCommand after the folder was moved out of
// the source again: a commit on the branch that removes the folder as Commit added it, pushed when the source has
// a remote, which the working copy then follows. The folder must be gone from the source, so following the revert
// deletes none of its files; the working copy may have no other change. A branch whose folder changed after
// Commit gives CodeInvalid and nothing is pushed. Only root may run it.
const SourceFolderRevertCommand = "source.revert-folder"

// SourceFolderRevertArgs are the arguments of SourceFolderRevertCommand: the folder of the source, the name of
// the project folder in it and the commit that added it.
type SourceFolderRevertArgs struct {
	Path    string `json:"path"`
	Folder  string `json:"folder"`
	Commit  string `json:"commit"`
	SudoUID uint32 `json:"sudo_uid,omitempty"`
}

// SourceFolderRevertResult answers SourceFolderRevertCommand. Revert is the new commit, empty when the branch did
// not hold the folder any more; Head is the commit the working copy is at afterwards.
type SourceFolderRevertResult struct {
	Path   string `json:"path"`
	Folder string `json:"folder"`
	Revert string `json:"revert,omitempty"`
	Head   string `json:"head"`
}

// SourceProjectCommand takes a Compose project down or up in its folder outside every source, in the engine of
// the service: SourceProjectDown runs docker compose down without removing volumes, SourceProjectUp docker
// compose up -d. The folder must hold one project with its compose file at its root and the name Project. The
// move of a project into a source uses it at the old folder. Only root may run it.
const SourceProjectCommand = "source.project"

// The actions of SourceProjectArgs.
const (
	SourceProjectDown = "down"
	SourceProjectUp   = "up"
)

// SourceProjectArgs are the arguments of SourceProjectCommand.
type SourceProjectArgs struct {
	Path    string `json:"path"`
	Project string `json:"project"`
	Action  string `json:"action"`
}

// SourceProjectResult answers SourceProjectCommand.
type SourceProjectResult struct {
	Path    string `json:"path"`
	Project string `json:"project"`
	Action  string `json:"action"`
}
