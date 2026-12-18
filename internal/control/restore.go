package control

import "time"

// BackupRestorePartsCommand reads what the restore of a stack from the regular backup puts back: its data folders that
// exist, its own named volumes with their folders on the host and, when the stack has its databases dumped by image,
// the database containers by Compose service. It takes RestorePartsArgs, answers RestoreParts and changes nothing.
const BackupRestorePartsCommand = "backup.restore.parts"

// BackupRestoreCreateCommand creates what a stopped stack lacks before its data comes back: its containers with their
// networks and volumes, as its compose files describe them, without starting anything. It takes RestorePartsArgs and
// answers RestoreCreated. Only root runs it, during a restore.
const BackupRestoreCreateCommand = "backup.restore.create"

// RestoreCreateTimeout is how long a client should wait for BackupRestoreCreateCommand, which may pull the images.
const RestoreCreateTimeout = time.Hour

// BackupDumpLoadCommand loads the dump a restore left for a database container of a stack into it, from the folder
// dbdump.StageDirName of the state folder: it starts the container when it does not run and runs the load tool of
// the image inside it. It takes DumpLoadArgs and answers DumpLoadArgs. Only root runs it, during a restore.
const BackupDumpLoadCommand = "backup.dump.load"

// DumpLoadTimeout is how long a client should wait for BackupDumpLoadCommand.
const DumpLoadTimeout = 2*time.Hour + time.Minute

// RestorePartsArgs are the arguments of BackupRestorePartsCommand.
type RestorePartsArgs struct {
	Stack string `json:"stack"`
}

// RestoreParts answers BackupRestorePartsCommand. Way is one of the DumpWay values; Dumps is empty unless it is
// DumpWayDump, since a stack with a command or a stop of its own saves its database in its folders.
type RestoreParts struct {
	Stack   string          `json:"stack"`
	Way     string          `json:"way"`
	Folders []string        `json:"folders"`
	Volumes []RestoreVolume `json:"volumes"`
	Dumps   []RestoreDump   `json:"dumps"`
	// AnonymousVolumes says a container of the stack uses an anonymous volume, which a restore leaves as it is:
	// its name changes with the container.
	AnonymousVolumes bool `json:"anonymous_volumes,omitempty"`
	// Create says the stack has no container here or lacks one of Volumes, so BackupRestoreCreateCommand comes before
	// the data; First that it was never deployed, so a first run starts it instead of a start.
	Create bool `json:"create,omitempty"`
	First  bool `json:"first,omitempty"`
}

// RestoreCreated answers BackupRestoreCreateCommand with the volumes of the stack a restore fills.
type RestoreCreated struct {
	Volumes []RestoreVolume `json:"volumes"`
}

// RestoreVolume is a named volume of the stack: the Docker volume and its folder on the host, which is empty for one that
// is Missing.
type RestoreVolume struct {
	Name       string `json:"name"`
	Mountpoint string `json:"mountpoint"`
	Missing    bool   `json:"missing,omitempty"`
}

// RestoreDump is a database container of the stack by its Compose service, the database by its image and the name of
// the file of its dump in the folder of the stack among the dumps.
type RestoreDump struct {
	Service string `json:"service"`
	Kind    string `json:"kind"`
	File    string `json:"file"`
}

// DumpLoadArgs are the arguments and the answer of BackupDumpLoadCommand; the answer adds the kind.
type DumpLoadArgs struct {
	Stack   string `json:"stack"`
	Service string `json:"service"`
	Kind    string `json:"kind,omitempty"`
}
