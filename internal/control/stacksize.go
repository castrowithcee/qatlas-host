package control

import "time"

// StackSizeTimeout is what a client gives StackSizeMeasureCommand; the measurement of one stack ends sooner.
const StackSizeTimeout = 3 * time.Minute

// Commands that read and take the sizes of a stack.
const (
	// StackSizeGetCommand returns the stored measurements, of one stack or, without a stack, of all of them.
	StackSizeGetCommand = "stack.size.get"
	// StackSizeMeasureCommand measures one stack now, stores the result and returns it.
	StackSizeMeasureCommand = "stack.size.measure"

	// CodeNoSizes answers a size command of a service that cannot measure.
	CodeNoSizes = "no-sizes"
)

// Where the expected size of a backup comes from: the last backup, the sum of the parts the backup settings
// name or the default backup saves, or nothing because no backup is made: none to save, or switched off.
const (
	ExpectedFromBackup   = "last_backup"
	ExpectedFromSettings = "settings"
	ExpectedFromDefault  = "default"
	ExpectedFromNone     = "none"
)

// Parts of a measurement that could not be determined at all, as in StackSize.Missing.
const (
	SizeMissingData    = "data"
	SizeMissingVolumes = "volumes"
	SizeMissingImages  = "images"
	SizeMissingFree    = "free"
)

// StackSizeArgs are the arguments of StackSizeGetCommand (Stack may be empty) and StackSizeMeasureCommand.
type StackSizeArgs struct {
	Stack string `json:"stack,omitempty"`
}

// StackSizeResult answers both size commands, by stack name. A stack that was never measured is not in it.
type StackSizeResult struct {
	Sizes []StackSize `json:"sizes"`
}

// SizePart is one measured size. AtLeast is set when the measurement ended early (time or entry limit, an
// unreadable folder, an unknown image), so Bytes is a lower bound.
type SizePart struct {
	Bytes   int64 `json:"bytes"`
	AtLeast bool  `json:"at_least,omitempty"`
}

// VolumeSize is a named volume of the stack: Key is its name in the Compose file, Volume the Docker volume.
type VolumeSize struct {
	Key    string `json:"key"`
	Volume string `json:"volume"`
	SizePart
}

// ImageSize is an image of the stack. Images share layers, so the sum of several is an upper estimate.
type ImageSize struct {
	Image string `json:"image"`
	SizePart
}

// BackupSize is the newest complete backup of the stack.
type BackupSize struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Bytes   int64     `json:"bytes"`
}

// ExpectedBackup is the size the next backup is expected to have; From is one of the ExpectedFrom values.
type ExpectedBackup struct {
	SizePart
	From string `json:"from"`
}

// StackSize is the last measurement of one stack. Data is nil when the stack has no data/ folder. Free is the
// space available at the backup location at Measured, nil when it could not be read. Low is set when Free is
// below the expected backup size. Missing names the parts that could not be determined at all.
type StackSize struct {
	Stack      string         `json:"stack"`
	Measured   time.Time      `json:"measured"`
	Data       *SizePart      `json:"data,omitempty"`
	Volumes    []VolumeSize   `json:"volumes"`
	Images     []ImageSize    `json:"images"`
	LastBackup *BackupSize    `json:"last_backup,omitempty"`
	Expected   ExpectedBackup `json:"expected_backup"`
	Free       *int64         `json:"free_bytes,omitempty"`
	Low        bool           `json:"low,omitempty"`
	Missing    []string       `json:"missing,omitempty"`
}
