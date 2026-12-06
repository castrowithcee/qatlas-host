package control

import "time"

// The commands for the data a service keeps. Reading is for every administrator; cleaning needs root. Both
// the host service and a deploy instance answer them with their own stores.
const (
	StorageCommand        = "storage"
	StorageCleanupCommand = "storage.cleanup"
)

// CodeNoSpace is the reason a store was not compacted: the folder of its file has less free space than the
// compaction needs. The expired data is deleted all the same.
const CodeNoSpace = "no-space"

// StorageRetention is how long a store keeps its data. A store with neither Seconds nor Count keeps
// everything; Detail names a rule that one number cannot, such as a different time for each resolution.
type StorageRetention struct {
	Seconds int64  `json:"seconds,omitempty"`
	Count   int    `json:"count,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// None reports that nothing is ever removed by a retention.
func (r StorageRetention) None() bool { return r == StorageRetention{} }

// StorageInfo is one store. Key is stable and names the file or folder as the inventory of stored formats
// does, below the state directory of the service or of each of its sources; Name is for people. Oldest is absent when the store is empty or has no entry time.
type StorageInfo struct {
	Key       string           `json:"key"`
	Name      string           `json:"name"`
	SizeBytes int64            `json:"size_bytes"`
	Oldest    *time.Time       `json:"oldest,omitempty"`
	Retention StorageRetention `json:"retention"`
}

// StorageResult answers StorageCommand.
type StorageResult struct {
	Stores []StorageInfo `json:"stores"`
}

// StorageCleanupInfo is what the cleanup did to one store. Code and Message are set when it could not do
// everything, for instance with CodeNoSpace.
type StorageCleanupInfo struct {
	Key        string `json:"key"`
	FreedBytes int64  `json:"freed_bytes"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message,omitempty"`
}

// StorageCleanupResult answers StorageCleanupCommand with the stores that have a retention.
type StorageCleanupResult struct {
	Stores []StorageCleanupInfo `json:"stores"`
}
