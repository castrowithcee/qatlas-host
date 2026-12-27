package control

import "time"

// The commands of the security watch of the host service.
const (
	// HostSecurityCommand reads the anomalies the watch found, newest first.
	HostSecurityCommand = "security.read"
	// HostSecurityKnownCommand marks a client address as a known origin of SSH logins.
	HostSecurityKnownCommand = "security.known"
	// HostSecurityClearCommand clears a suspicion of a break-in with the reason of an administrator.
	HostSecurityClearCommand = "security.clear"
	// HostSecurityAcceptCommand marks a finding of a program that runs by itself or with the rights of root, or of a
	// program file that differs from its package, as known.
	HostSecurityAcceptCommand = "security.accept"
)

// HostSecurityMaxReasonChars is the longest reason HostSecurityClearCommand takes.
const HostSecurityMaxReasonChars = 500

// The most anomalies HostSecurityCommand answers, and how many it answers without a limit.
const (
	HostSecurityMaxLimit     = 1000
	HostSecurityDefaultLimit = 200
)

// HostSecurityArgs are the arguments of HostSecurityCommand.
type HostSecurityArgs struct {
	Limit int `json:"limit,omitempty"`
}

// HostAnomaly is one anomaly. Kind is a notification event of the security watch, such as login-new-origin. Detail
// is the key fingerprint of ssh-key-added and the protocol and port of port-opened, Count the attempts of
// login-failures. Known says that the address of a login-new-origin is known now.
type HostAnomaly struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	User    string    `json:"user,omitempty"`
	Address string    `json:"address,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	Count   int       `json:"count,omitempty"`
	Known   bool      `json:"known,omitempty"`
}

// HostSuspicion is one open suspicion of a break-in: a successful login that followed many failed ones or a ban of
// its address. Reason says which.
type HostSuspicion struct {
	ID       int64     `json:"id"`
	Time     time.Time `json:"time"`
	User     string    `json:"user"`
	Address  string    `json:"address"`
	Failures int       `json:"failures,omitempty"`
	BannedBy string    `json:"banned_by,omitempty"`
	Reason   string    `json:"reason"`
	// Proposals are the countermeasures that qhost proposed, in the order they are best applied, Gaps those it did not.
	Proposals []HostCountermeasure    `json:"proposals,omitempty"`
	Gaps      []HostCountermeasureGap `json:"gaps,omitempty"`
}

// HostTraceFinding is one open finding: a new way a program runs again by itself or with the rights of root that
// neither a package nor qhost brought. Kind is unit, cron, root-account or preload, Path the file that holds it, User
// the account it runs for and Target where a link leads or the library of a preload entry. Gone says that it is no
// longer on the host; it stays open until an administrator accepts it.
type HostTraceFinding struct {
	ID     int64     `json:"id"`
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`
	Path   string    `json:"path"`
	User   string    `json:"user"`
	Target string    `json:"target,omitempty"`
	Gone   bool      `json:"gone,omitempty"`
}

// HostProgramFinding is one open finding of the daily comparison: a program, library or kernel module whose content is
// not the one Package brought. Package is empty when the package is gone meanwhile, Gone that the file is as its
// package brought it again or removed; it stays open until an administrator accepts it.
type HostProgramFinding struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Path    string    `json:"path"`
	Package string    `json:"package,omitempty"`
	Gone    bool      `json:"gone,omitempty"`
}

// HostProgramCheck is how the last daily comparison of the installed programs with their packages went. Outcome is
// empty when there was none yet, else started, complete, incomplete or failed; only after complete is a program that is
// no finding as its package brought it. Reason says why it is incomplete or failed. Stale says that it is older than a
// daily run should be, Unreadable that its result cannot be read.
type HostProgramCheck struct {
	Started  time.Time `json:"started,omitzero"`
	Finished time.Time `json:"finished,omitzero"`
	Outcome  string    `json:"outcome,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	// Compared counts the programs with a checksum of their package, WithoutSums the packages with programs without one.
	Compared    int   `json:"compared,omitempty"`
	WithoutSums int   `json:"without_sums,omitempty"`
	AgeSeconds  int64 `json:"age_seconds,omitempty"`
	Stale       bool  `json:"stale,omitempty"`
	Unreadable  bool  `json:"unreadable,omitempty"`
}

// HostSecurityAcceptArgs are the arguments of HostSecurityAcceptCommand: the ID of an open finding.
type HostSecurityAcceptArgs struct {
	ID int64 `json:"id"`
}

// HostSecurityAcceptResult answers HostSecurityAcceptCommand.
type HostSecurityAcceptResult struct {
	ID int64 `json:"id"`
}

// HostSecurityResult answers HostSecurityCommand. Suspicions, Findings and Programs list all open ones, newest first,
// whatever the limit.
type HostSecurityResult struct {
	Suspicions []HostSuspicion    `json:"suspicions,omitempty"`
	Findings   []HostTraceFinding `json:"findings,omitempty"`
	Anomalies  []HostAnomaly      `json:"anomalies"`

	Programs     []HostProgramFinding `json:"programs,omitempty"`
	ProgramCheck *HostProgramCheck    `json:"program_check,omitempty"`
}

// HostSecurityClearArgs are the arguments of HostSecurityClearCommand: the ID of an open suspicion and why it is
// resolved, one line of printable text that must not be empty.
type HostSecurityClearArgs struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason"`
}

// HostSecurityClearResult answers HostSecurityClearCommand.
type HostSecurityClearResult struct {
	ID int64 `json:"id"`
}

// HostSecurityKnownArgs are the arguments of HostSecurityKnownCommand: a client address as sshd names it.
type HostSecurityKnownArgs struct {
	Address string `json:"address"`
}

// HostSecurityKnownResult answers HostSecurityKnownCommand; Changed is false for an address that was known already.
type HostSecurityKnownResult struct {
	Address string `json:"address"`
	Changed bool   `json:"changed"`
}
