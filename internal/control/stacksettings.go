package control

// StackSettingsVersion is the format number of the stack settings that qhost writes.
const StackSettingsVersion = 2

// StackSettings are the settings of a stack. Version must be StackSettingsVersion; 1 is still read. A member left out takes its default: update
// mode manual, ceiling minor, major stepwise; no backup; containers checked, no HTTP probe; the compose files
// Compose finds itself.
type StackSettings struct {
	Version int                   `json:"version"`
	Compose *StackComposeSettings `json:"compose,omitempty"`
	Update  *StackUpdateSettings  `json:"update,omitempty"`
	Backup  *StackBackupSettings  `json:"backup,omitempty"`
	Check   *StackCheckSettings   `json:"check,omitempty"`
	Promote *StackPromoteSettings `json:"promote,omitempty"`
}

// StackComposeSettings lists the compose files in merge order, relative to the stack folder. They must not
// change the project name of the stack.
type StackComposeSettings struct {
	Files []string `json:"files"`
}

// StackUpdateSettings say whether and how far the stack is updated. Mode is automatic or manual, Ceiling
// patch, minor or major, Major direct or stepwise. Trigger is window (default), interval or webhook; Interval
// is the seconds between two registry queries, from 30 to 86400, 60 when left out, and only allowed with the
// trigger interval. Observe is the observation time after an update in
// minutes, from 0 (off) to 1440, 60 when left out. RunLimit is the longest a run takes, a Go duration from 5m
// to 6h, 30m when left out; the wait for readiness of the HTTP check comes on top. Tags maps an image version variable to a regular
// expression its candidate tags must match; Changelog maps it to a GitHub repository (owner/name); Line to its release line, major or minor; Groups a group name to two or more variables.
type StackUpdateSettings struct {
	Mode      string            `json:"mode,omitempty"`
	Trigger   string            `json:"trigger,omitempty"`
	Interval  *int              `json:"interval,omitempty"`
	Ceiling   string            `json:"ceiling,omitempty"`
	Major     string            `json:"major,omitempty"`
	Observe   *int              `json:"observe,omitempty"`
	RunLimit  string            `json:"run_limit,omitempty"`
	Tags      map[string]string `json:"tags,omitempty"`
	Changelog map[string]string `json:"changelog,omitempty"`
	// Line maps a variable to its release line, major (default) or minor.
	Line map[string]string `json:"line,omitempty"`
	// Groups maps a group name to the image version variables that carry one version together.
	Groups map[string][]string `json:"groups,omitempty"`
	// PromoteSource is the stack whose versions 'qhost stack promote <stack>' takes over; not the stack itself.
	PromoteSource string `json:"promote_source,omitempty"`
}

// StackBackupSettings say what is saved before an update: data directories relative to the stack folder,
// named volumes and a command as an argument vector. At least one of them is needed unless only Enabled is set.
type StackBackupSettings struct {
	// Enabled false switches the backups of the stack off; nil and true leave them on.
	Enabled   *bool                   `json:"enabled,omitempty"`
	Paths     []string                `json:"paths,omitempty"`
	Volumes   []string                `json:"volumes,omitempty"`
	Command   []string                `json:"command,omitempty"`
	Retention *StackRetentionSettings `json:"retention,omitempty"`
	// Database says what the regular backup does for a database qhost does not know: none (default), command
	// (run Command while the stack runs) or stop (stop the stack just long enough to copy its data).
	Database string `json:"database,omitempty"`
}

// The sources a stack's backup can come from, as BackupOrigin.Source and StackFunction.Source tell them.
const (
	BackupSourceConfigured = "configured" // the backup section of the stack settings
	BackupSourceDefault    = "default"    // no section: data/ if it exists and the stack's named volumes, keep 3
	BackupSourceOffStack   = "off-stack"  // backup.enabled is false in the stack settings
	BackupSourceOffHost    = "off-host"   // the host switched backups off for all stacks
	BackupSourceNone       = "none"       // no section, and neither data/ nor a named volume to save
)

// BackupOrigin says where the backup of a stack comes from. Paths, Volumes and Keep are what a backup saves
// and keeps, set when Source is configured or default; Keep is 0 when the settings leave it to the default.
type BackupOrigin struct {
	Source  string   `json:"source"`
	Paths   []string `json:"paths,omitempty"`
	Volumes []string `json:"volumes,omitempty"`
	Keep    int      `json:"keep,omitempty"`
}

// StackSettingsResult answers StackSettingsGetCommand. Settings is absent for a stack without settings, which
// is deployed but never updated. Backup is the effective backup of the stack, with the default and the
// switches applied; an older service leaves it out.
type StackSettingsResult struct {
	Stack    string         `json:"stack"`
	Settings *StackSettings `json:"settings,omitempty"`
	Backup   *BackupOrigin  `json:"backup,omitempty"`
	// Hold is set when a write of the settings would be turned away now; an older service leaves it out.
	Hold *StackSettingsHold `json:"hold,omitempty"`
}

// StackSettingsHold says why a write of the settings of a stack would be turned away now: the stacks with an
// active run, which a write waits for, and the local changes in the stack's own folder, as printable text.
type StackSettingsHold struct {
	Runs  []string `json:"runs,omitempty"`
	Local string   `json:"local,omitempty"`
}
