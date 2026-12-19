package control

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// BackupEngineCommand reads what the regular backup records of the container engine of a deploy service, so that the
// files of its stacks can get the right owners on another host: the user namespace of its containers, the folder of its
// volumes and the folder of each stack. It takes no arguments, answers BackupEngine and changes nothing but the local
// helper image, which it may pull.
const BackupEngineCommand = "backup.engine"

// BackupEngineTimeout is how long a client should wait for BackupEngineCommand, which may pull the helper image.
const BackupEngineTimeout = 5 * time.Minute

// BackupEngine answers BackupEngineCommand. The maps give the IDs of the host as the service sees them.
type BackupEngine struct {
	UIDMap  idmap.Map     `json:"uid_map"`
	GIDMap  idmap.Map     `json:"gid_map"`
	Volumes string        `json:"volumes"`
	Stacks  []StackFolder `json:"stacks"`
}

// StackFolder is a stack of the deploy service and its absolute folder.
type StackFolder struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
}
