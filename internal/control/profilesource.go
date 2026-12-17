package control

import "time"

// The commands of the profile source: the one Git repository of the host that profiles are taken from, either an
// SSH address or a folder on this host. Nothing the service reads there has an effect by itself; root takes a file
// with the action profile.take. Reading is for every administrator, everything else root only.
const (
	// ProfileSourceCommand reads the source, its last state and how each layer compares with it.
	ProfileSourceCommand = "profile.source"
	// ProfileSourceFileCommand reads one file at the commit of the last state. An expected commit that is not that
	// one is CodeHeadMoved.
	ProfileSourceFileCommand = "profile.source.file"
	// ProfileSourceProbeCommand asks the Git server of an SSH address for its host key, see RepoProbeArgs with
	// AllowChanged set and RepoProbeResult; it stores nothing.
	ProfileSourceProbeCommand = "profile.source.probe"
	// ProfileSourceSetCommand sets or replaces the source and ProfileSourceRemoveCommand removes it with its key and its
	// copy. Profiles that layers have already stay.
	ProfileSourceSetCommand    = "profile.source.set"
	ProfileSourceRemoveCommand = "profile.source.remove"
	// ProfileSourceFetchCommand reads the source now. A source that cannot be read is no error of the command but the
	// Error of the result.
	ProfileSourceFetchCommand = "profile.source.fetch"
)

// CodeNoProfileSource means the host has no profile source.
const CodeNoProfileSource = "no-profile-source"

// ProfileSourceSetArgs are the arguments of ProfileSourceSetCommand. Source is an SSH address or the absolute path of
// a repository on this host. Fingerprint is the host key the person confirmed, for an SSH address only.
type ProfileSourceSetArgs struct {
	Source      string `json:"source"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// ProfileSourceFileArgs are the arguments of ProfileSourceFileCommand. Commit, when set, is the commit the caller was
// shown, whole or its first 7 or more digits.
type ProfileSourceFileArgs struct {
	Path   string `json:"path"`
	Commit string `json:"commit,omitempty"`
}

// ProfileSourceFileResult answers ProfileSourceFileCommand. Content is there only when the file fits as a stored
// profile, so no password and no file of another kind leaves the service; else Problem says why, without a value.
type ProfileSourceFileResult struct {
	Path    string `json:"path"`
	Commit  string `json:"commit"`
	Fits    bool   `json:"fits"`
	Problem string `json:"problem,omitempty"`
	Content string `json:"content,omitempty"`
}

// ProfileSourceFile is a YAML file of the last state. Problem says why it does not fit as a stored profile.
type ProfileSourceFile struct {
	Path    string `json:"path"`
	Fits    bool   `json:"fits"`
	Problem string `json:"problem,omitempty"`
}

// The states of a layer whose profile was taken from the source.
const (
	// ProfileLayerCurrent: the file of the last state is the profile of the layer.
	ProfileLayerCurrent = "unchanged"
	// ProfileLayerNewer: the file of the last state differs from the profile of the layer.
	ProfileLayerNewer = "new-state-available"
	// ProfileLayerGone: the last state has no such file.
	ProfileLayerGone = "removed-in-source"
	// ProfileLayerUnknown: there is nothing to compare with, or the record of the layer cannot be read; see Problem.
	ProfileLayerUnknown = "unknown"
)

// ProfileSourceLayer is a layer whose profile was taken from the source: the file and the commit it was taken at, and
// how it compares with the last state. Problem says why the file of the last state cannot be taken or why the state
// is unknown.
type ProfileSourceLayer struct {
	Layer   string `json:"layer"`
	Path    string `json:"path,omitempty"`
	Commit  string `json:"commit,omitempty"`
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
}

// ProfileSourceResult answers every command of the source but the read of a file and the probe. Set is false without
// a source. Commit, FetchedAt and Files are the last state that was read, empty before the first. CheckedAt is the last
// attempt and Error why it failed, which leaves that state as it was. Files holds at most 100 files, sorted; Skipped
// counts the YAML files that are left out for their name, for being a link or for that limit.
type ProfileSourceResult struct {
	Set    bool   `json:"set"`
	Source string `json:"source,omitempty"`
	// Local says the source is a folder on this host.
	Local bool `json:"local,omitempty"`
	// PublicKey is the key the Git platform has to let read, for an SSH address; HostKey is the fingerprint of the
	// confirmed key of the server.
	PublicKey string               `json:"public_key,omitempty"`
	HostKey   string               `json:"host_key,omitempty"`
	Commit    string               `json:"commit,omitempty"`
	FetchedAt *time.Time           `json:"fetched_at,omitempty"`
	CheckedAt *time.Time           `json:"checked_at,omitempty"`
	Error     string               `json:"error,omitempty"`
	Files     []ProfileSourceFile  `json:"files"`
	Skipped   int                  `json:"skipped,omitempty"`
	Layers    []ProfileSourceLayer `json:"layers"`
}
