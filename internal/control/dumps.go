package control

import "time"

// BackupDumpsCommand dumps the databases of every stack of the deploy service that runs one it knows by the image
// of its container, without stopping the stack, and keeps the last dump of each in its state folder, which the
// regular backup saves. It takes no arguments and answers BackupDumpsResult. The backup unit runs it before every
// regular backup; a dump that fails is an entry of the answer, not an error of the command.
const BackupDumpsCommand = "backup.dumps"

// BackupDumpsTimeout is how long a client should wait for BackupDumpsCommand, which dumps one database after the
// other.
const BackupDumpsTimeout = 6 * time.Hour

// The states of one dump.
const (
	DumpSaved  = "saved"
	DumpFailed = "failed"
	// DumpSkipped is a database whose container does not run: its files rest and the backup saves them as they are.
	DumpSkipped = "skipped"
)

// The kinds of a dump besides the databases by image: what the stack setting backup.database makes the run do for a
// stack whose database qhost does not know. DumpKindCommand is the output of backup.command, run while the stack
// runs; DumpKindCopy is a copy of the data of the stack made while it stood still for DowntimeMillis.
const (
	DumpKindCommand = "command"
	DumpKindCopy    = "copy"
)

// BackupDumpsResult answers BackupDumpsCommand. The service also keeps it, with a format number, as the file
// result.json in the folder of the dumps.
type BackupDumpsResult struct {
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished"`
	// Dir is the folder of the dumps, with a folder per stack.
	Dir string `json:"dir"`
	// Dumps are the databases of the run by stack and service; a stack without a database it knows has none.
	Dumps []DumpInfo `json:"dumps"`
}

// DumpInfo is the dump of one database container of a stack.
type DumpInfo struct {
	Stack string `json:"stack"`
	// Service is the Compose service of the container.
	Service   string `json:"service"`
	Container string `json:"container"`
	// Kind is the database by the image: postgresql, mariadb, mysql, mongodb or redis; or DumpKindCommand or
	// DumpKindCopy for a stack that asks for one by backup.database, which have no Service and Container.
	Kind  string `json:"kind"`
	State string `json:"state"`
	// File and Size are the dump of a saved one; of a copy File is the folder of the stack and Size the sum.
	File string `json:"file,omitempty"`
	Size int64  `json:"size,omitempty"`
	// DowntimeMillis is how long the stack stood still for a copy; zero when it did not run.
	DowntimeMillis int64 `json:"downtime_ms,omitempty"`
	// Error is why a dump failed or was skipped.
	Error string `json:"error,omitempty"`
}
