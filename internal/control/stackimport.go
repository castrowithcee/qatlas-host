package control

import "time"

// StackImportCheckCommand reports what on this host stands against the import of a stack from an archive, as a source of
// its own or as a folder of a source that exists: the name, what the container engine has of it, the folder, the state of
// the source and the architecture of its images. The archive stays with the client, which names what it read there. It
// only reads, also at the registries. It takes StackImportCheckArgs and answers StackImportCheckResult.
const StackImportCheckCommand = "stack.import.check"

// StackImportCommitCommand takes an imported stack into a source that exists: in one step that no poll comes between it
// gives the stack the stopped mark, moves its folder from StackImportPlace to its place, writes its settings file and
// commits both, with a push when the source has a remote. After a refusal the folder is back in StackImportPlace and
// nothing is in the source. Only when it is not certain whether the branch has the commit does the folder stay, stopped.
// It takes StackImportCommitArgs and answers StackImportCommitResult. Only root may run it.
const StackImportCommitCommand = "stack.import.commit"

// StackImportPlace is the hidden folder of a source in which an import puts the stack folder, under the name of the stack,
// and its settings as StackImportSettingsFile, until StackImportCommitCommand takes them. Git ignores it.
const (
	StackImportPlace        = ".qhost-import"
	StackImportSettingsFile = "settings.yaml"
)

// StackImportLoadCommand prepares an imported stack for its first run, under its run slot: it pulls the images, creates
// the containers of the named databases without starting anything else, and loads into each the dump that lies in the
// folder of the restores for it (package dbdump, StageDirName). The stack must carry the stopped mark and have never
// run; it keeps the mark. It takes StackImportLoadArgs and answers StackImportLoadResult. Only root may run it.
const StackImportLoadCommand = "stack.import.load"

// StackImportStartCommand takes the stopped mark from an imported stack that never ran and starts its run in one step.
// When the run does not start, the mark stays. It takes StackActionArgs and answers DeployResult. Only root may run it.
const StackImportStartCommand = "stack.import.start"

// StackImportLoadTimeout is how long a client should wait for StackImportLoadCommand.
const StackImportLoadTimeout = BackupDumpsTimeout

// StackImportCheckTimeout is how long a client should wait for StackImportCheckCommand, which asks registries.
const StackImportCheckTimeout = 2 * time.Minute

// The codes of the conflicts of StackImportCheckResult.
const (
	// StackImportNotSystem: the service serves a rootless engine.
	StackImportNotSystem = "engine-not-system"
	// StackImportNameTaken: a source has a stack of this name.
	StackImportNameTaken = "name-taken"
	// StackImportRemoving: a removal of a stack of this name did not finish.
	StackImportRemoving = "removal-unfinished"
	// StackImportProject: the engine has containers, networks or volumes of a Compose project of this name.
	StackImportProject = "project-exists"
	// StackImportVolume: the engine has a volume of one of the names.
	StackImportVolume = "volume-exists"
	// StackImportFolder: the folder cannot be a source, for example because it overlaps one.
	StackImportFolder = "folder-unusable"
	// StackImportSettings: the source has a settings file for a stack of this name already.
	StackImportSettings = "settings-exist"
	// StackImportIgnored: the ignore rules of the source cover the folder or the settings file.
	StackImportIgnored = "source-ignores"
	// StackImportSource: the source cannot take a commit now, for example because its remote cannot be fetched.
	StackImportSource = "source-not-ready"
	// StackImportArchitecture: an image is there, but not for the architecture of this host.
	StackImportArchitecture = "architecture"
)

// StackImportSourceInfo is the source that exists an imported stack goes into; Remote says that the import pushes its commit.
type StackImportSourceInfo struct {
	ID     string `json:"id,omitempty"`
	Path   string `json:"path"`
	Remote bool   `json:"remote"`
	URL    string `json:"url,omitempty"`
}

// StackImportCheckArgs are the arguments of StackImportCheckCommand. Folder is the folder the stack will get, Volumes
// the Docker names of its volumes and Images its image references. Into is the folder of the source the stack goes into,
// empty for a source of its own; Folder is then the folder named like the stack in it. SecretKeys are the secret-like keys
// with a value in the .env of the stack, without their values.
type StackImportCheckArgs struct {
	Stack      string   `json:"stack"`
	Folder     string   `json:"folder"`
	Into       string   `json:"into,omitempty"`
	Volumes    []string `json:"volumes,omitempty"`
	Images     []string `json:"images,omitempty"`
	SecretKeys []string `json:"secret_keys,omitempty"`
}

// StackImportCheckResult answers StackImportCheckCommand. Every conflict stops the import. NotChecked names the images
// nobody could tell about, which stops nothing, and parts a conflict may hide in, marked as Blocker. Into is set for an
// import into a source that exists, whose conflicts have the codes of SourceMoveResult as well; Warnings stop nothing.
type StackImportCheckResult struct {
	Stack string `json:"stack"`
	// Architecture is the platform of this host as "os/architecture".
	Architecture string               `json:"architecture"`
	Conflicts    []StackMoveIssue     `json:"conflicts"`
	Warnings     []StackMoveIssue     `json:"warnings,omitempty"`
	Images       []StackImportImage   `json:"images"`
	NotChecked   []StackMoveUnchecked `json:"not_checked,omitempty"`

	Into *StackImportSourceInfo `json:"into,omitempty"`
}

// StackImportCommitArgs are the arguments of StackImportCommitCommand. Source is the folder of the source, Versioned the
// files of the stack folder Git tracked on the old host, which are committed unless they hold data or a secret. SudoUID is
// the person behind the sudo call, named in the commit message.
type StackImportCommitArgs struct {
	Stack     string   `json:"stack"`
	Source    string   `json:"source"`
	Versioned []string `json:"versioned,omitempty"`
	SudoUID   uint32   `json:"sudo_uid,omitempty"`
}

// StackImportCommitResult answers StackImportCommitCommand with the commit.
type StackImportCommitResult struct {
	Stack  string `json:"stack"`
	Commit string `json:"commit"`
}

// The states of a StackImportImage.
const (
	ImageLocal     = "local"     // the engine has it for this architecture
	ImageAvailable = "available" // its registry has it for this architecture
	ImageOther     = "other-architecture"
	ImageUnknown   = "unknown" // Reason says why
)

// StackImportImage says whether an image can be had for the architecture of this host.
type StackImportImage struct {
	Image  string `json:"image"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// StackImportLoadArgs are the arguments of StackImportLoadCommand. Services are the databases whose dump is loaded;
// none only pulls the images. Cancel ends a load of the stack that is going on and does nothing else: the service goes on
// with a load whose client is gone.
type StackImportLoadArgs struct {
	Stack    string   `json:"stack"`
	Services []string `json:"services,omitempty"`
	Cancel   bool     `json:"cancel,omitempty"`
}

// StackImportLoadResult answers StackImportLoadCommand with the dumps that were loaded, in the order of Services.
type StackImportLoadResult struct {
	Stack  string         `json:"stack"`
	Loaded []DumpLoadArgs `json:"loaded"`
}
