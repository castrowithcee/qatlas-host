package control

import "time"

// ChangelogShowCommand shows the release notes between the current and the available version of every
// variable of one stack that has an update. With a version it shows them instead between the current version
// of one variable in the working copy and that version, also above the ceiling. It only reads the stored
// detection or the working copy and asks GitHub; it never asks a registry for tags and changes nothing.
const ChangelogShowCommand = "changelog.show"

// ChangelogArgs are the arguments of ChangelogShowCommand.
type ChangelogArgs struct {
	Stack string `json:"stack"`
	// Version is the target of the release notes instead of the available version; the answer then has exactly
	// one item, for Variable or for the stack's only image version variable.
	Version string `json:"version,omitempty"`
	// Variable names the image version variable Version applies to; it needs Version.
	Variable string `json:"variable,omitempty"`
	// Major limits the answer to the release notes above the ceiling, up to the newest major version; it does not
	// combine with Version.
	Major bool `json:"major,omitempty"`
}

// The kinds of a ChangelogInfo: the notes up to the version the stack settings allow, and the notes above that,
// up to the newest major version, which is never taken automatically.
const (
	ChangelogKindUpdate = "update"
	ChangelogKindMajor  = "major"
)

// ChangelogResult answers ChangelogShowCommand. Checked is zero for a stack never checked.
type ChangelogResult struct {
	Stack   string          `json:"stack"`
	Checked time.Time       `json:"checked,omitzero"`
	Items   []ChangelogInfo `json:"items"`
}

// ChangelogInfo is the release notes of one image variable with an available update. Source is the GitHub
// repository as owner/name, empty when none is known. Link is the page to read instead of or besides the
// releases. Reason is a fixed short text that says why Releases is empty.
type ChangelogInfo struct {
	Variable string `json:"variable"`
	// Kind is ChangelogKindUpdate or ChangelogKindMajor; empty for the notes up to a chosen version.
	Kind     string             `json:"kind,omitempty"`
	Current  string             `json:"current"`
	Target   string             `json:"target"`
	Source   string             `json:"source,omitempty"`
	Link     string             `json:"link,omitempty"`
	Reason   string             `json:"reason,omitempty"`
	Releases []ChangelogRelease `json:"releases"`
	// Omitted counts releases left out to keep the answer small.
	Omitted int `json:"omitted,omitempty"`
	// Fetched is when the release list was read from GitHub; Stale is set when that is older than the cache
	// stays fresh, because a fresh query was not allowed yet. Both are zero when no list was read.
	Fetched time.Time `json:"fetched,omitzero"`
	Stale   bool      `json:"stale,omitempty"`
}

// ChangelogRelease is one release; the texts are untrusted plain text from GitHub.
type ChangelogRelease struct {
	Version   string    `json:"version"`
	Name      string    `json:"name,omitempty"`
	Published time.Time `json:"published,omitzero"`
	URL       string    `json:"url,omitempty"`
	Body      string    `json:"body,omitempty"`
	// Excerpt is the part of Body about breaking changes, migration and upgrades; untrusted text that starts
	// with a notice that it is an excerpt only. It is computed when read and never stored.
	Excerpt string `json:"excerpt,omitempty"`
}

// ChangelogTimeout bounds how long the service spends on the GitHub and label lookups of one request.
const ChangelogTimeout = 2 * time.Minute
