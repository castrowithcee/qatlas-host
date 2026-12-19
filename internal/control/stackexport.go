package control

// StackExportPrepareCommand gets a stack ready to be written into an archive for the move to another host, under the
// run slot of the stack. It refuses a stack that the check of StackMoveCheckCommand does not let go, a volume the
// archive cannot take and a file inside the data of the stack, all before anything is stopped. Then it stops the
// containers of the stack except its databases, dumps the databases into a private folder of its own and stops the
// stack, which stays stopped until a start; with KeepRunning it only dumps. A failure after the stop starts the stack
// again when it ran before. It takes StackExportArgs and answers StackExportParts. Only root may run it.
const StackExportPrepareCommand = "stack.export.prepare"

// StackExportFinishCommand ends what StackExportPrepareCommand began: it removes the dumps and, with Start, starts the
// stack again. With Commit it checks that the stack folder, its settings and, for a stopped stack, the containers are
// still as they were prepared, and refuses with CodeStackAction otherwise. It takes StackExportFinishArgs and answers
// them. Only root may run it.
const StackExportFinishCommand = "stack.export.finish"

// StackExportTimeout is how long a client should wait for StackExportPrepareCommand.
const StackExportTimeout = BackupDumpsTimeout

// StackExportArgs are the arguments of StackExportPrepareCommand. File is the archive the caller will write, an
// absolute path without a link. Handover says that the caller writes it into the folder of a handover of the service;
// File is empty then. CheckOnly runs every check and changes nothing; the answer then has no Dumps.
type StackExportArgs struct {
	Stack       string `json:"stack"`
	File        string `json:"file"`
	Handover    bool   `json:"handover,omitempty"`
	KeepRunning bool   `json:"keep_running,omitempty"`
	CheckOnly   bool   `json:"check_only,omitempty"`
}

// StackExportParts answers StackExportPrepareCommand with what the archive is made of.
type StackExportParts struct {
	// Check is the check of the move, without what only the client can read.
	Check StackMoveCheckResult `json:"check"`
	// Running says the stack ran before, so a failed export starts it again.
	Running bool `json:"running"`
	// Source is the folder of the source, Folder the folder of the stack in it, empty for a stack that is the whole
	// source, and Settings the settings file of the stack in it, empty when there is none.
	Source   string `json:"source"`
	Folder   string `json:"folder"`
	Settings string `json:"settings"`
	// Commit is the commit the source is at, and Versioned are the files of the stack folder Git tracks.
	Commit       string              `json:"commit"`
	Versioned    []string            `json:"versioned"`
	Folders      []string            `json:"folders"`
	Volumes      []StackExportVolume `json:"volumes"`
	Images       []StackExportImage  `json:"images"`
	Architecture string              `json:"architecture"`
	// DumpDir is the private folder of Dumps, whose File is the name in it.
	DumpDir string     `json:"dump_dir"`
	Dumps   []DumpInfo `json:"dumps"`
}

// StackExportVolume is a named volume of the stack; Missing says Docker has not created it yet.
type StackExportVolume struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Mountpoint string `json:"mountpoint,omitempty"`
	Missing    bool   `json:"missing,omitempty"`
}

// StackExportImage is an image of the stack with its fingerprint, empty when the engine does not have it locally.
type StackExportImage struct {
	Image        string   `json:"image"`
	ID           string   `json:"id,omitempty"`
	Digests      []string `json:"digests,omitempty"`
	Architecture string   `json:"architecture,omitempty"`
}

// StackExportFinishArgs are the arguments and the answer of StackExportFinishCommand. Start starts the stack after a
// failed export; otherwise Commit and KeepRunning are those of the preparation, and no Commit checks nothing.
type StackExportFinishArgs struct {
	Stack       string `json:"stack"`
	Start       bool   `json:"start,omitempty"`
	Commit      string `json:"commit,omitempty"`
	KeepRunning bool   `json:"keep_running,omitempty"`
}
