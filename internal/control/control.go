// Package control defines the wire protocol of the service channel: one JSON object per line, a request from
// the client and an answer from the service. It holds the frame, the fixed error codes, the limits, the
// command registry and the endpoint, and nothing that serves or calls.
package control

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

// Version is the protocol version every request and answer carries.
const Version = 1

// ServiceGroup is the group whose members the channels admit besides root. Both services serve root and the
// administrators among them and run a command that writes for root only.
const ServiceGroup = "qhost"

// DeployEndpoint returns the channel of the deploy service. It runs as root, locked down by its unit, which
// keeps it away from the host service: the directory belongs to root and carries the group through its setgid
// bit, so the members of the group reach the socket. The directory is closed to others and is created by the
// setup of the deploy service, not by the service manager.
func DeployEndpoint() localipc.ServiceEndpoint {
	return localipc.ServiceEndpoint{
		Dir: "/run/qhost-deploy", SocketBase: "control", ServiceUser: "root", Group: ServiceGroup,
		ErrorName: "qhost-deploy service",
	}
}

// HostEndpoint returns the channel of the host service. The service runs as the system user qhost, so the
// directory belongs to that user and its group and is closed to others; the service manager creates it.
func HostEndpoint() localipc.ServiceEndpoint {
	return localipc.ServiceEndpoint{
		Dir: "/run/qhost", SocketBase: "control", ServiceUser: "qhost", Group: ServiceGroup, ErrorName: "qhost service",
	}
}

// The size and time limits of a connection.
const (
	MaxRequestBytes  = 64 << 10
	MaxResponseBytes = 1 << 20

	// ReadTimeout bounds how long one request may take from its first byte to its end of line.
	ReadTimeout = 10 * time.Second
	// IdleTimeout bounds how long a connection may stay silent between requests.
	IdleTimeout = time.Minute
	// WriteTimeout bounds how long one answer may take to leave.
	WriteTimeout = 10 * time.Second
)

// The codes an answer's error carries. They are fixed words, never text built from a request, so an answer
// cannot echo what a peer sent.
const (
	CodeNotRoot          = "not-root"
	CodeNoAccess         = "no-access"
	CodeBadRequest       = "bad-request"
	CodeVersion          = "version"
	CodeUnknownCommand   = "unknown-command"
	CodeTooLarge         = "too-large"
	CodeBusy             = "busy"
	CodeInternal         = "internal"
	CodeInvalid          = "invalid-argument"
	CodeNotFound         = "not-found"
	CodeKeyExists        = "key-exists"
	CodeNoRepo           = "no-repo"
	CodeRepoBound        = "repo-bound"
	CodeHostKey          = "host-key"
	CodeRemote           = "remote-failed"
	CodeRunActive        = "run-active"
	CodeLocalChanges     = "local-changes"
	CodeNoSuchStack      = "no-such-stack"
	CodeNoSuchRun        = "no-such-run"
	CodeNoSuchKey        = "no-such-key"
	CodeNoSuchCredential = "no-such-credential"
	CodeNoSuchSecret     = "no-such-secret"
	CodeNoSuchSource     = "no-such-source"
	CodeUnreadable       = "stack-unreadable"
	CodeNoDeployer       = "no-deployer"
	CodePaused           = "paused"
	CodeNotPaused        = "not-paused"
	CodePinned           = "pinned"
	CodeStackStopped     = "stack-stopped"
	CodeStackAction      = "stack-action-failed"
	CodeNameCollision    = "name-collision"
	CodeNoSettings       = "no-settings"
	// CodeGitUnsafe answers a command on a folder whose .git root does not trust; the message gives the reason.
	CodeGitUnsafe = "git-unsafe"
	// CodeNotChanged answers a path that is none of the local changes of the stack.
	CodeNotChanged = "not-a-change"
	// CodeSecrets answers a push that would publish secret-like files; the message names the places, never a value.
	CodeSecrets = "secrets-found"
	// CodeHeadMoved answers a commit whose expected head is not the head of the working copy any more.
	CodeHeadMoved = "head-moved"
	// CodeNoConflict answers an abort of a folder that has no open operation and no unmerged path.
	CodeNoConflict = "no-conflict"
	// CodeConflictChanged answers an abort whose conflict is not the one that was read any more.
	CodeConflictChanged = "conflict-changed"
	// CodePushRejected answers a commit the remote did not take; the message gives its reason.
	CodePushRejected = "push-rejected"

	CodeNoBackups     = "no-backups"
	CodeNoBackupRules = "no-backup-rules"
	CodeNoSuchBackup  = "no-such-backup"
	CodeConfirmation  = "confirmation-required"
	CodeBackupFailed  = "backup-failed"
	// CodeOtherEngine answers the restore of a backup made in another engine, that is another user
	// namespace. Nothing was changed.
	CodeOtherEngine = "other-engine"

	CodeBadVersion   = "bad-version"
	CodeRegistry     = "registry-failed"
	CodeNotUpdatable = "not-updatable"

	CodeChannelExists = "channel-exists"
	CodeNoSuchChannel = "no-such-channel"

	CodeProposalLimit = "proposal-limit"
	CodeNotSubmitter  = "not-submitter"
	// CodeProposalChanged answers an approval whose fingerprint is not that of the stored proposal.
	CodeProposalChanged = "proposal-changed"
	// CodeCommandsDisabled answers the submission of a proposal of kind ProposalKindCommand while the switch is off.
	CodeCommandsDisabled = "commands-disabled"
)

// Request is what a client sends. Args is command specific and may be absent.
type Request struct {
	V       int             `json:"v"`
	Command string          `json:"command"`
	Args    json.RawMessage `json:"args,omitempty"`
	// Origin names the client program that sends the request, for display in the action log only. It is an
	// unverified claim and never decides anything; see NormalizeOrigin.
	Origin string `json:"origin,omitempty"`
	// Caller is what the client says about itself, for the action log only; see Caller.
	Caller
	// Station is the id of the control station a request of StationUser serves; see ValidStationID.
	Station string `json:"station,omitempty"`
}

// The values of Request.Origin a service records; any other value, and none, is recorded as OriginUnknown.
const (
	OriginCLI     = "cli"
	OriginTUI     = "tui"
	OriginMCP     = "mcp"
	OriginUnknown = "unknown"
)

// NormalizeOrigin returns origin when it is one of the fixed values and OriginUnknown otherwise.
func NormalizeOrigin(origin string) string {
	switch origin {
	case OriginCLI, OriginTUI, OriginMCP:
		return origin
	}
	return OriginUnknown
}

// The locks a root request can override on purpose; the action log records the value. Protection checks are never
// among them.
const OverrideForce = "force"

// ValidOverride reports whether v is a value the action log records as an override.
func ValidOverride(v string) bool { return v == OverrideForce }

// Response is what the service answers: a result on success, an error otherwise.
type Response struct {
	V      int             `json:"v"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Error is a failed answer: a fixed code and a message for a person.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

// NewError returns an error a command handler can return to answer with a code of its own.
func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }

// ErrNotRoot is the answer to a peer that is not UID 0 and asks for a command that writes.
func ErrNotRoot() *Error {
	return NewError(CodeNotRoot, "only root may use the service; run the command with sudo")
}

// ErrNoAccess is the answer to a peer that is neither root nor an administrator in the service group.
func ErrNoAccess() *Error {
	return NewError(CodeNoAccess, "qhost is reserved for administrators (sudo)")
}

// ErrTooLarge reports a frame beyond its limit.
var ErrTooLarge = errors.New("message exceeds the size limit")

// ReadFrame reads one line of at most max bytes, without its line end. An end of input before any byte is
// io.EOF; a frame beyond max is ErrTooLarge and leaves the stream unusable.
func ReadFrame(br *bufio.Reader, max int) ([]byte, error) {
	var frame []byte
	for {
		// Waiting for one byte first keeps the loop below from blocking on a line that is not complete.
		if _, err := br.Peek(1); err != nil {
			if errors.Is(err, io.EOF) {
				if len(frame) == 0 {
					return nil, io.EOF
				}
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		data, _ := br.Peek(br.Buffered())
		end := bytes.IndexByte(data, '\n')
		take := len(data)
		if end >= 0 {
			take = end
		}
		if len(frame)+take > max {
			return nil, ErrTooLarge
		}
		frame = append(frame, data[:take]...)
		if end >= 0 {
			_, _ = br.Discard(end + 1)
			return bytes.TrimSuffix(frame, []byte("\r")), nil
		}
		_, _ = br.Discard(take)
	}
}

// WriteFrame writes v as one line of at most max bytes.
func WriteFrame(w io.Writer, v any, max int) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode message: %w", err)
	}
	if len(raw) > max {
		return ErrTooLarge
	}
	_, err = w.Write(append(raw, '\n'))
	return err
}

// StatusCommand asks for the state of the running service.
const StatusCommand = "status"

// StatusResult answers StatusCommand.
type StatusResult struct {
	Version   string       `json:"version"`
	StartedAt time.Time    `json:"started_at"`
	Engine    EngineStatus `json:"engine"`
	// Backups is "on" or "off" for the host-wide backup switch; empty from a service that does not tell.
	Backups string `json:"backups,omitempty"`
	// Window is the maintenance window; nil when its setting cannot be read.
	Window *WindowResult `json:"window,omitempty"`
	// NotChecked is set only by a client that merges the answers of several deploy services: the engines whose
	// service could not be asked. A deploy service never sets it.
	NotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// EngineStatus is the engine's part of StatusResult. Sources has every stack folder in the order they were
// bound; LastPoll, PollError, Note, Head and RemoteHead repeat those of the first one. Stacks has the stacks
// of every source by name, and for one name by source; both are empty while no repository is bound.
type EngineStatus struct {
	LastPoll   time.Time      `json:"last_poll,omitzero"`
	PollError  string         `json:"poll_error,omitempty"`
	Note       string         `json:"note,omitempty"`
	Head       string         `json:"head,omitempty"`
	RemoteHead string         `json:"remote_head,omitempty"`
	Sources    []SourceStatus `json:"sources"`
	Stacks     []StackStatus  `json:"stacks"`
}

// FindingNameCollision is the finding of a stack whose name a stack of another source already uses; it is
// never deployed.
const FindingNameCollision = "name-collision"

// Primary reports whether stacks[i] stands for its name: when several sources list a name, the entry that is
// neither blocked by FindingNameCollision nor removed, else the first one not blocked, else the first.
func Primary(stacks []StackStatus, i int) bool {
	rank := func(s StackStatus) int {
		switch {
		case slices.ContainsFunc(s.Findings, func(f FindingInfo) bool { return f.Kind == FindingNameCollision }):
			return 0
		case s.Removed:
			return 1
		}
		return 2
	}
	best := i
	for j, s := range stacks {
		if s.Name == stacks[i].Name && (rank(s) > rank(stacks[best]) || rank(s) == rank(stacks[best]) && j < best) {
			best = j
		}
	}
	return best == i
}

// StackStatus is the engine's view of one stack. Source is the id of the stack folder it comes from.
// ActiveRun is the id of the run in progress: a run that has a log and has not ended, never a label of other
// work. Busy is what holds the stack without a run of its own, a short English word such as update (also while
// an update step waits for its turn and between two steps), backup or restore; it is never a run id. A stack is
// free when both are empty. LastRun is the result of the last finished run. Paused is set while the stack gets
// no runs after a failed rollback.
type StackStatus struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	// Engine is the engine of the deploy service the stack comes from. A deploy service leaves it empty; a
	// client that merges several deploy services sets it, as EngineSystem or "rootless:<user>".
	Engine    string        `json:"engine,omitempty"`
	Deployed  string        `json:"deployed,omitempty"`
	Pending   string        `json:"pending,omitempty"`
	ActiveRun string        `json:"active_run,omitempty"`
	Busy      string        `json:"busy,omitempty"`
	LastRun   string        `json:"last_run,omitempty"`
	Findings  []FindingInfo `json:"findings"`
	Removed   bool          `json:"removed,omitempty"`
	Paused    *PauseInfo    `json:"paused,omitempty"`
	// OperatorPause and Pinned are the operator's marks for the maintenance window, unrelated to Paused.
	OperatorPause *HoldInfo `json:"operator_pause,omitempty"`
	Pinned        *HoldInfo `json:"pinned,omitempty"`
	// Stopped is set while the stack was stopped through qhost and gets no runs until it is started.
	Stopped *HoldInfo `json:"stopped,omitempty"`
	// Failure is the container failure the monitoring found; it is cleared when the monitoring finds it recovered.
	Failure *FailureInfo `json:"failure,omitempty"`
	// NotReady is set while the stack's HTTP check does not pass; Since is when that began. Nothing of the answer.
	NotReady *HoldInfo `json:"not_ready,omitempty"`
	// Repair is the state of the automatic repair of a failure; nil when there is none.
	Repair *RepairInfo `json:"repair,omitempty"`
	// Observe is the update by qhost whose observation time is running; nil when none is.
	Observe *ObserveInfo `json:"observe,omitempty"`
	// FailedVersions maps an image version variable to the version whose update failed; automatic updates skip
	// it. It is empty when none is locked.
	FailedVersions map[string]string `json:"failed_versions,omitempty"`
	// Images are the fingerprints of the images the stack runs since its last successful run or rollback.
	Images []FingerprintInfo `json:"images,omitempty"`
	// Window is the result of the last maintenance window for the stack; nil until one gave it a result.
	Window *WindowResultInfo `json:"window,omitempty"`
}

// WindowResultInfo is what the last maintenance window did with a stack. Result is updated, nothing-to-do,
// skipped or deferred. Reason is the fixed text of why it skipped or deferred, Class the failure class of a
// registry check (rate-limited, unreachable, timeout, server-error, invalid-answer, unauthorized, not-found or
// no-credential), empty for another reason. SkippedInRow counts the windows in a row that ended skipped.
type WindowResultInfo struct {
	At           time.Time `json:"at"`
	Result       string    `json:"result"`
	Reason       string    `json:"reason,omitempty"`
	Class        string    `json:"class,omitempty"`
	SkippedInRow int       `json:"skipped_in_row,omitempty"`
}

// The commands that control runs. ResumeCommand clears the pause of a stack and starts no run.
const (
	DeployCommand = "deploy"
	RunsCommand   = "runs"
	LogCommand    = "log"
	ResumeCommand = "resume"
)

// The commands that mark a stack for the maintenance window. They are idempotent: repeating one answers with
// Changed false. PauseCommand keeps the window from starting runs of the stack, PinCommand keeps it from
// changing the stack's versions. Both are unrelated to the pause ResumeCommand clears.
const (
	PauseCommand   = "pause"
	UnpauseCommand = "unpause"
	PinCommand     = "pin"
	UnpinCommand   = "unpin"
)

// HoldArgs are the arguments of the commands above.
type HoldArgs struct {
	Stack string `json:"stack"`
}

// HoldResult answers them. Active is the mark's state afterwards, Changed whether the command changed it.
type HoldResult struct {
	Stack   string `json:"stack"`
	Active  bool   `json:"active"`
	Changed bool   `json:"changed"`
}

// StackStartCommand, StackStopCommand and StackRestartCommand start, stop or restart the containers of an own
// stack under its run slot. A stop sets the stopped mark, only a start clears it, and a restart of a stopped
// stack is refused with CodeStackStopped. A failure of Compose answers CodeStackAction.
const (
	StackStartCommand   = "stack.start"
	StackStopCommand    = "stack.stop"
	StackRestartCommand = "stack.restart"
)

// StackActionTimeout is how long a client should wait for a stack action: the Compose call and the check.
const StackActionTimeout = 10 * time.Minute

// StackActionArgs are the arguments of the stack actions.
type StackActionArgs struct {
	Stack string `json:"stack"`
}

// StackActionResult answers them. Stopped is whether the stack carries the stopped mark afterwards.
type StackActionResult struct {
	Stack   string `json:"stack"`
	Action  string `json:"action"`
	Stopped bool   `json:"stopped"`
	Notice  string `json:"notice,omitempty"`
}

// StackSettingsGetCommand answers the settings of a stack with every default written out. StackSettingsSetCommand
// replaces them as a whole: the service checks them as it checks them when it reads a stack, commits them to
// the stacks repository, pushes the commit and moves the working copy to it, after waiting for runs like an
// update's commit. Settings that do not fit answer CodeInvalid and change nothing; settings equal to the
// present ones commit nothing.
const (
	StackSettingsGetCommand = "stack.settings.get"
	StackSettingsSetCommand = "stack.settings.set"
)

// StackSettingsRemoveCommand removes the settings of a stack: a commit that deletes its settings file, pushed
// and followed like the commit of StackSettingsSetCommand and with the same timeout. Afterwards the stack is
// deployed but never updated. A stack without settings answers CodeNoSettings and nothing is committed.
const StackSettingsRemoveCommand = "stack.settings.remove"

// StackSettingsTimeout is how long a client should wait for StackSettingsSetCommand: the wait for the
// working copy, then a fetch and a push, twice when the branch moved meanwhile.
const StackSettingsTimeout = 3 * time.Minute

// StackSettingsArgs are the arguments of StackSettingsGetCommand and StackSettingsRemoveCommand.
type StackSettingsArgs struct {
	Stack string `json:"stack"`
}

// StackSettingsSetArgs are the arguments of StackSettingsSetCommand.
type StackSettingsSetArgs struct {
	Stack    string        `json:"stack"`
	Settings StackSettings `json:"settings"`
}

// StackSettingsRemoveResult answers StackSettingsRemoveCommand with the commit that removed the settings file.
type StackSettingsRemoveResult struct {
	Stack  string `json:"stack"`
	Commit string `json:"commit"`
}

// StackSettingsSetResult answers StackSettingsSetCommand with the settings as stored. Commit is the pushed
// commit; it is empty when Changed is false.
type StackSettingsSetResult struct {
	Stack    string        `json:"stack"`
	Settings StackSettings `json:"settings"`
	Changed  bool          `json:"changed"`
	Commit   string        `json:"commit,omitempty"`
	Notice   string        `json:"notice,omitempty"`
	// Warnings name an HTTP check target the stack does not meet yet and settings entries that have no effect;
	// the settings are saved all the same.
	Warnings []string `json:"warnings,omitempty"`
}

// ResumeArgs are the arguments of ResumeCommand.
type ResumeArgs struct {
	Stack string `json:"stack"`
}

// ResumeResult answers ResumeCommand with the pause that was cleared, nil when only the halt of the repair was
// cleared.
type ResumeResult struct {
	Stack string     `json:"stack"`
	Pause *PauseInfo `json:"pause,omitempty"`
}

// DeployArgs are the arguments of DeployCommand.
type DeployArgs struct {
	Stack string `json:"stack"`
}

// DeployResult answers DeployCommand with the run that was started.
type DeployResult struct {
	ID     string `json:"id"`
	Stack  string `json:"stack"`
	Commit string `json:"commit"`
	Notice string `json:"notice,omitempty"`
}

// RunsArgs are the arguments of RunsCommand; an empty Stack means all stacks.
type RunsArgs struct {
	Stack string `json:"stack,omitempty"`
}

// RunInfo describes one recorded run. DurationMS is in milliseconds.
type RunInfo struct {
	ID         string    `json:"id"`
	Stack      string    `json:"stack"`
	Commit     string    `json:"commit"`
	Trigger    string    `json:"trigger"`
	Started    time.Time `json:"started"`
	DurationMS int64     `json:"duration_ms"`
	Result     string    `json:"result"`
	Error      string    `json:"error,omitempty"`
	// Tag is the Git tag the run set on its resulting commit, empty when it set none or the remote refused it.
	Tag string `json:"tag,omitempty"`
	// Backup is the id of the backup the run made before it changed anything, empty when it made none.
	Backup string `json:"backup,omitempty"`
	// LogUnreadable is the refusal of the run's log when this version does not read it; it names the file.
	LogUnreadable string `json:"log_unreadable,omitempty"`
	// Engine is the engine of the deploy service that recorded the run; empty as in StackStatus.Engine.
	Engine string `json:"engine,omitempty"`
	// Images are the fingerprints of the images the stack ran after the run; empty when the run recorded none.
	Images []FingerprintInfo `json:"images,omitempty"`
}

// RunsResult answers RunsCommand, newest run first. NotChecked is set as in StatusResult.
type RunsResult struct {
	Runs       []RunInfo          `json:"runs"`
	NotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// LogArgs are the arguments of LogCommand.
type LogArgs struct {
	ID string `json:"id"`
}

// LogResult answers LogCommand.
type LogResult struct {
	Text string `json:"text"`
}

// The commands that manage the deploy key and the named credentials. The private key and stored values never
// travel back over the channel.
const (
	KeyGenerateCommand      = "key.generate"
	KeyShowCommand          = "key.show"
	KeySetCommand           = "key.set"
	CredentialSetCommand    = "credential.set"
	CredentialListCommand   = "credential.list"
	CredentialDeleteCommand = "credential.delete"
)

// KeyGenerateArgs are the arguments of KeyGenerateCommand. An existing key is replaced only if Replace is set.
// Dir names the stack folder the key is for; empty means the default key.
type KeyGenerateArgs struct {
	Replace bool   `json:"replace"`
	Dir     string `json:"dir,omitempty"`
}

// KeySetArgs are the arguments of KeySetCommand: Key is the private key in OpenSSH format, the one place a
// private key travels to the service. Replace and Dir as in KeyGenerateArgs.
type KeySetArgs struct {
	Key     string `json:"key"`
	Replace bool   `json:"replace"`
	Dir     string `json:"dir,omitempty"`
}

// KeyShowArgs are the arguments of KeyShowCommand; Dir as in KeyGenerateArgs.
type KeyShowArgs struct {
	Dir string `json:"dir,omitempty"`
}

// KeyResult answers KeyGenerateCommand, KeySetCommand and KeyShowCommand with the public part of the deploy key.
type KeyResult struct {
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
}

// CredentialSetArgs are the arguments of CredentialSetCommand.
type CredentialSetArgs struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// CredentialNameArgs are the arguments of CredentialDeleteCommand.
type CredentialNameArgs struct {
	Name string `json:"name"`
}

// CredentialInfo describes one stored credential; it never carries the value.
type CredentialInfo struct {
	Name     string    `json:"name"`
	Modified time.Time `json:"modified"`
}

// CredentialListResult answers CredentialListCommand.
type CredentialListResult struct {
	Credentials []CredentialInfo `json:"credentials"`
}

// The commands that bind and read the stacks repository.
const (
	RepoProbeCommand  = "repo.probe"
	RepoSetCommand    = "repo.set"
	RepoFetchCommand  = "repo.fetch"
	StacksListCommand = "stacks.list"
	// StacksCheckCommand reports per stack of the working copy which functions work with its files, and why not.
	StacksCheckCommand = "stacks.check"
)

// RepoProbeArgs are the arguments of RepoProbeCommand.
type RepoProbeArgs struct {
	URL string `json:"url"`
	// AllowChanged asks for an answer instead of the host key error when the host is pinned with another key.
	// A caller without it, as every older client, still gets the error.
	AllowChanged bool `json:"allow_changed,omitempty"`
}

// RepoProbeResult answers RepoProbeCommand with the host key the server presents. Pinned says the service
// already trusts exactly this key for the host.
type RepoProbeResult struct {
	Host        string `json:"host"`
	Port        string `json:"port"`
	KeyType     string `json:"key_type"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	Pinned      bool   `json:"pinned"`
	// Changed and PinnedFingerprint are set only for AllowChanged: the host is pinned with another key, the one
	// of this fingerprint (the first, where several are pinned).
	Changed           bool   `json:"changed,omitempty"`
	PinnedFingerprint string `json:"pinned_fingerprint,omitempty"`
}

// RepoSetArgs are the arguments of RepoSetCommand. Fingerprint is the host key the operator confirmed.
type RepoSetArgs struct {
	URL         string `json:"url"`
	Dir         string `json:"dir"`
	Fingerprint string `json:"fingerprint"`
}

// RepoSetResult answers RepoSetCommand.
type RepoSetResult struct {
	URL         string `json:"url"`
	Dir         string `json:"dir"`
	Fingerprint string `json:"fingerprint"`
	Head        string `json:"head"`
	Cloned      bool   `json:"cloned"`
}

// RepoFetchArgs are the arguments of RepoFetchCommand. Dir fetches only that bound stack folder; empty fetches
// every one.
type RepoFetchArgs struct {
	Dir string `json:"dir,omitempty"`
}

// RepoFetchResult answers RepoFetchCommand. Sources has one entry per stack folder, in the order they were
// bound; Dir, Head, RemoteHead and UpdatesAvailable repeat the first entry. The command fails only when no
// source could be fetched.
type RepoFetchResult struct {
	Dir              string            `json:"dir"`
	Head             string            `json:"head"`
	RemoteHead       string            `json:"remote_head"`
	UpdatesAvailable bool              `json:"updates_available"`
	Sources          []RepoFetchSource `json:"sources"`
}

// RepoFetchSource is the fetch of one stack folder. UpdatesAvailable says the fetched remote branch differs
// from the working copy's HEAD; the working copy itself is not touched. Error says why the fetch failed.
type RepoFetchSource struct {
	ID               string `json:"id"`
	Dir              string `json:"dir"`
	Head             string `json:"head,omitempty"`
	RemoteHead       string `json:"remote_head,omitempty"`
	UpdatesAvailable bool   `json:"updates_available"`
	Error            string `json:"error,omitempty"`
}

// StacksResult answers StacksListCommand. Dir is the stack folder bound first; Stacks lists the stacks of
// every stack folder by name, and for one name by source.
type StacksResult struct {
	Dir    string      `json:"dir"`
	Stacks []StackInfo `json:"stacks"`
	// NotChecked is set as in StatusResult.
	NotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// StackDir returns the folder of the listed stack name as a path below its stack folder (SourceDir, else Dir),
// the stack folder itself for a root stack (Folder "."); false when the list does not hold the stack, only
// holds it with a Collision, or its folder is not a single plain name.
func (r StacksResult) StackDir(name string) (string, bool) {
	for _, s := range r.Stacks {
		if s.Name != name || s.Collision != "" {
			continue
		}
		root := cmp.Or(s.SourceDir, r.Dir)
		f := s.Folder
		if root == "" || f == "" || f == ".." || strings.ContainsAny(f, "/\\\x00") {
			return "", false
		}
		return filepath.Join(root, f), true
	}
	return "", false
}

// StackInfo describes one stack of the working copy. Error is set when the stack cannot be read.
type StackInfo struct {
	Name string `json:"name"`
	// Folder is the directory of the stack below Dir, "." for a root stack that is the whole stack folder; it
	// differs from Name when the Compose file names the project.
	Folder string `json:"folder"`
	Update string `json:"update"`
	// Ceiling is the highest release step the stack updates to by itself: patch, minor or major. Empty without settings.
	Ceiling string `json:"ceiling,omitempty"`
	// Major is how a jump across major versions goes: stepwise or direct. Empty without settings.
	Major string `json:"major,omitempty"`
	// Trigger is what makes qhost check the stack's registries: window, interval or webhook. Interval is the
	// seconds between two checks, set for the trigger interval only.
	Trigger  string `json:"trigger"`
	Interval int    `json:"interval,omitempty"`
	// PromoteSource is the stack set as the source of a promotion in the settings; it need not exist.
	PromoteSource string      `json:"promote_source,omitempty"`
	Images        []ImageInfo `json:"images"`
	// Volumes are the names of the named volumes of the stack's compose files, sorted.
	Volumes  []string `json:"volumes,omitempty"`
	Findings int      `json:"findings"`
	// NotUpdated counts the images an update leaves alone; 'stack check' lists them.
	NotUpdated int `json:"not_updated"`
	// Patches counts the images with a fixed tag that have a patch available, a hint only.
	Patches int    `json:"patches,omitempty"`
	Error   string `json:"error,omitempty"`
	// Stopped is set while the stack was stopped through qhost.
	Stopped *HoldInfo `json:"stopped,omitempty"`
	// Source and SourceDir are the id and the path of the stack folder the stack comes from; Engine is the engine
	// of its deploy service, empty as in StackStatus.Engine.
	Source    string `json:"source"`
	SourceDir string `json:"source_dir"`
	Engine    string `json:"engine,omitempty"`
	// Collision says why the stack is not deployed when another stack folder holds its name.
	Collision string `json:"collision,omitempty"`
}

// ImageInfo is a service image whose tag is a variable; Version is empty when no value is set.
type ImageInfo struct {
	Service string `json:"service"`
	Image   string `json:"image"`
	Var     string `json:"var"`
	Version string `json:"version"`
}

// StacksCheckArgs are the arguments of StacksCheckCommand. An empty Stack checks every stack.
type StacksCheckArgs struct {
	Stack string `json:"stack,omitempty"`
}

// StacksCheckResult answers StacksCheckCommand with one report per checked stack, sorted by name. Errors and
// Warnings count the findings of all reports.
type StacksCheckResult struct {
	Dir      string        `json:"dir"`
	Stacks   []StackReport `json:"stacks"`
	Errors   int           `json:"errors"`
	Warnings int           `json:"warnings"`
	// NotChecked is set as in StatusResult.
	NotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// StackReport is the check of one stack: the functions in the order deploy, update, rollback, backup, redact,
// and the findings sorted by severity and rule.
type StackReport struct {
	Stack string `json:"stack"`
	// Source is the id of the stack folder the stack comes from; Engine is as in StackStatus.Engine.
	Source    string          `json:"source"`
	Engine    string          `json:"engine,omitempty"`
	Functions []StackFunction `json:"functions"`
	Findings  []CheckFinding  `json:"findings"`
}

// StackFunction says whether one function works with the stack's files. Function is deploy, update, rollback
// (with data), backup or redact (the secrets in logs and messages); Mode is the update mode (automatic, manual
// or none) and set for update only. Action is what a person would change, empty when nothing is to do.
type StackFunction struct {
	Function string `json:"function"`
	Works    bool   `json:"works"`
	Mode     string `json:"mode,omitempty"`
	Reason   string `json:"reason"`
	Action   string `json:"action,omitempty"`
	// Source is where the backup comes from, for the function backup only: one of the BackupSource values.
	Source string `json:"source,omitempty"`
	// NotUpdated lists every image the update leaves alone, for the function update only. Reason stays the short
	// text for older clients.
	NotUpdated []NotUpdatedImage `json:"not_updated,omitempty"`
}

// NotUpdatedImage is one image an update leaves alone. Kind is fixed-tag, floating-tag, default-image,
// pre-release, no-version-core or secrets-env; Reason says why and Fix what a person would change.
type NotUpdatedImage struct {
	Service string `json:"service"`
	Image   string `json:"image"`
	Kind    string `json:"kind"`
	Reason  string `json:"reason"`
	Fix     string `json:"fix"`
	// Patch is a higher patch of the same release line that a fixed-tag image has on the registry, a hint
	// only: qhost never takes it.
	Patch string `json:"patch,omitempty"`
	// Newer is set when the registry has a newer image under the image's floating or incomplete tag than the
	// one that runs, a hint only: qhost never pulls it.
	Newer bool `json:"newer_image,omitempty"`
}

// CheckFinding is one problem of a stack's files. Severity is "error" when the stack cannot be deployed or a
// secret would reach a remote, "hint" when it only names an improvement and is no finding (it is counted in neither
// errors nor warnings), else "warning"; Rule is a stable word.
type CheckFinding struct {
	Stack    string `json:"stack"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Cause    string `json:"cause"`
	Fix      string `json:"fix"`
}

// SourceInspectCommand classifies a folder before it is taken over as a stack folder. It only reads.
const SourceInspectCommand = "source.inspect"

// The cases SourceInspectResult.Case takes. Exactly one applies to a folder.
const (
	// SourceCaseClone: the folder is missing or empty and gets a clone of the URL.
	SourceCaseClone = "clone"
	// SourceCaseEmpty: the folder is missing or empty and no URL was given; it becomes a local source with a
	// repository of one commit over an empty tree.
	SourceCaseEmpty = "empty"
	// SourceCaseAdopt: the folder is a clone with an origin remote that is taken over as it is.
	SourceCaseAdopt = "adopt-clone"
	// SourceCaseLocal: the folder is a repository without a remote and runs locally.
	SourceCaseLocal = "local"
	// SourceCaseFiles: the folder holds files and no repository; the first commit would take PlannedFiles.
	SourceCaseFiles = "files"
	// SourceCaseReject: the folder cannot be taken over; Reason says why and Fix what to do.
	SourceCaseReject = "reject"
)

// The reasons a file or folder is left out of the first commit of a folder without a repository.
const (
	SourceExcludedBindMount  = "bind-mount"
	SourceExcludedTooLarge   = "too-large"
	SourceExcludedNotRegular = "not-regular"
	SourceExcludedUnreadable = "unreadable"
	SourceExcludedNestedRepo = "nested-repo"
	// SourceExcludedNotReferenced: no stack of the folder refers to it, so a deploy does not need it.
	SourceExcludedNotReferenced = "not-referenced"
	// SourceExcludedWritableFile: a file a stack mounts writable, which may hold data.
	SourceExcludedWritableFile = "writable-file"
	// SourceExcludedSecretsFile: a file a stack names as the file of a secret.
	SourceExcludedSecretsFile = "secrets-file"
	// SourceExcludedUnreadableStack: the stack cannot be read, so it brings no file; its finding says what to change.
	SourceExcludedUnreadableStack = "unreadable-stack"
)

// SourceInspectArgs are the arguments of SourceInspectCommand. Path is the folder; URL is the SSH address of the
// repository to clone or to expect as origin and may be empty.
//
// Include names files of a folder of files that the first commit takes although they are left out otherwise:
// files a stack mounts writable (SourceExcludedWritableFile), files of a Compose secret
// (SourceExcludedSecretsFile) and files no stack refers to (SourceExcludedNotReferenced) that lie in no data
// folder and are not secrets.env, as paths below the folder. The service plans with the choice and refuses a
// path that it cannot choose itself, and any choice for another case.
type SourceInspectArgs struct {
	Path    string   `json:"path"`
	URL     string   `json:"url,omitempty"`
	Include []string `json:"include,omitempty"`
}

// SourceUnclear tells whether a reason marks a file that may be chosen into the first commit (see
// SourceInspectArgs.Include).
func SourceUnclear(reason string) bool {
	return reason == SourceExcludedWritableFile || reason == SourceExcludedSecretsFile
}

// SourceChoosable tells whether the left-out entry may be chosen into the first commit: an unclear file, or a
// not-referenced file the service marked selectable.
func SourceChoosable(e SourceExcluded) bool { return SourceUnclear(e.Reason) || e.Selectable }

// SourceInspectResult answers SourceInspectCommand.
//
// Case is one of the SourceCase constants. URL is the repository address of the clone, of the adopted clone and
// of a folder of files that is to be joined with it. NeedsURL is no longer set: a missing or empty folder without a URL is SourceCaseEmpty. Reason and Fix are set for a rejection. Access says who owns the
// folder and what the service may do there; it is empty for a rejection. PlannedFiles, Excluded and Ignore are
// set for SourceCaseFiles only; Included holds the unclear files that were chosen (they are among PlannedFiles,
// with the reason they would be left out for). Stacks holds the stacks the folder would bring, none for a clone or a rejection;
// StacksError says they could not be read. ContainersChecked says the container engine was asked;
// ContainersError says why it could not be, and then the rest of the answer still holds. EnginesNotChecked
// lists the rootless engines that are set up but could not be asked, each with the reason; only the root
// client asks them, so the service leaves it empty.
type SourceInspectResult struct {
	Path              string           `json:"path"`
	Case              string           `json:"case"`
	URL               string           `json:"url,omitempty"`
	NeedsURL          bool             `json:"needs_url,omitempty"`
	Reason            string           `json:"reason,omitempty"`
	Fix               string           `json:"fix,omitempty"`
	Access            *SourceAccess    `json:"access,omitempty"`
	PlannedFiles      []string         `json:"planned_files,omitempty"`
	Excluded          []SourceExcluded `json:"excluded,omitempty"`
	Included          []SourceExcluded `json:"included,omitempty"`
	Ignore            *SourceIgnore    `json:"ignore,omitempty"`
	Stacks            []SourceStack    `json:"stacks"`
	StacksError       string           `json:"stacks_error,omitempty"`
	ContainersChecked bool             `json:"containers_checked"`
	ContainersError   string           `json:"containers_error,omitempty"`

	EnginesNotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// The actions SourceIgnore.Action takes.
const (
	SourceIgnoreCreate = "create"
	SourceIgnoreExtend = "extend"
)

// SourceIgnore is what the repository a folder of files gets writes to the .gitignore of the folder root, so that
// every clone ignores what is left out: Action SourceIgnoreCreate makes the file, SourceIgnoreExtend adds to the
// block of qhost at the end of an existing one, whose own lines stay as they are. Lines are the lines added, one
// anchored path each; they are data of the folder. The first commit holds the file. Without a SourceIgnore
// nothing is left out that the folder does not ignore already, and no file of the folder is written.
type SourceIgnore struct {
	Action string   `json:"action"`
	Lines  []string `json:"lines"`
}

// EngineNotChecked is a container engine that was not asked, with the reason. Engine is named as in
// SourceConflict.Engine.
type EngineNotChecked struct {
	Engine string `json:"engine"`
	Reason string `json:"reason"`
}

// SourceAddCommand binds a repository without a remote as a local source. It does so only for a folder that
// SourceInspectCommand classifies as SourceCaseLocal, or as SourceCaseFiles when the arguments confirm the file
// list, and that the service can write; it clones nothing and changes no permission. With URL, a folder of
// files is joined with the repository that already holds content at that address and bound as a remote source.
const SourceAddCommand = "source.add"

// SourceAddArgs are the arguments of SourceAddCommand. Files is the list of planned files the operator confirmed
// for a folder without a repository (SourceCaseFiles); only then does the service start a repository with
// exactly these files, and only if the list still matches what the folder holds. With URL it is the plan of
// SourceCompareResult, which includes the files the remote versions. Include is the choice of unclear files as
// for SourceInspectArgs: the service plans with it, so Files must hold the chosen files too, and refuses
// otherwise.
//
// URL, Fingerprint, ExpectState and ExpectCommit connect that folder to a repository at URL: they are the
// address, the confirmed host key and the SourceCompareResult (State and Commit) the operator was shown. The
// service compares again and refuses, changing nothing, when the answer differs. A remote without commit
// (SourceRemoteEmpty) is refused: take the folder without an address and use SourceRemoteCommand.
type SourceAddArgs struct {
	Path         string   `json:"path"`
	Files        []string `json:"files,omitempty"`
	Include      []string `json:"include,omitempty"`
	URL          string   `json:"url,omitempty"`
	Fingerprint  string   `json:"fingerprint,omitempty"`
	ExpectState  string   `json:"expect_state,omitempty"`
	ExpectCommit string   `json:"expect_commit,omitempty"`
}

// SourceAddResult answers SourceAddCommand.
type SourceAddResult struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Kind string `json:"kind"`
	Head string `json:"head"`
	// Files is the number of files of the first commit when the service started the repository, a .gitignore it
	// wrote included.
	Files int `json:"files,omitempty"`
	// Pushed says the commit with the files of the folder was pushed to the remote.
	Pushed bool `json:"pushed,omitempty"`
}

// SourceCompareCommand compares a folder with the repository at a URL. It changes nothing in the folder; its
// only effect is pinning the host key the operator confirmed. The folder is a local source (SourceCaseLocal,
// compared by the tree of its HEAD with the remote branch of the same name) or a folder of files without a
// repository (SourceCaseFiles, compared by the planned files with the default branch of the remote).
const SourceCompareCommand = "source.compare"

// SourceCompareArgs are the arguments of SourceCompareCommand. Fingerprint is the host key the operator
// confirmed (see RepoProbeCommand). Include is the choice of unclear files as for SourceInspectArgs.
type SourceCompareArgs struct {
	Path        string   `json:"path"`
	URL         string   `json:"url"`
	Fingerprint string   `json:"fingerprint"`
	Include     []string `json:"include,omitempty"`
}

// How a remote branch relates to the files of the folder.
const (
	// SourceRemoteEmpty: the remote has no commit on the branch.
	SourceRemoteEmpty = "empty"
	// SourceRemoteEqual: the remote branch holds exactly the files of the folder.
	SourceRemoteEqual = "equal"
	// SourceRemoteDifferent: the files differ; Paths names them.
	SourceRemoteDifferent = "different"
)

// SourceCompareResult answers SourceCompareCommand. Case is SourceCaseLocal or SourceCaseFiles. Branch is the
// compared remote branch and Commit its commit, empty for SourceRemoteEmpty. Paths are the paths that differ,
// a limited number of the PathCount that differ; they are data of the remote and the folder. Secrets is set
// when a push would follow (a remote without commit for a local source, a different remote) and holds the
// secret check of what that push would publish.
//
// For SourceCaseFiles, PlannedFiles and Excluded are the plan that was compared, made as for
// SourceInspectResult with the remote commit taken into account: a file of the folder that the remote commit
// versions and that would only be left out as SourceExcludedNotReferenced is planned, so joining the remote
// removes nothing it versions. RemoteFiles lists those planned files. Included holds the unclear files that
// were chosen. Ignore is the change to the .gitignore as for SourceInspectResult; the compared tree holds it.
// This plan is what SourceAddArgs.Files confirms when the folder joins the remote.
type SourceCompareResult struct {
	Case         string           `json:"case"`
	State        string           `json:"state"`
	Branch       string           `json:"branch"`
	Commit       string           `json:"commit,omitempty"`
	Paths        []string         `json:"paths,omitempty"`
	PathCount    int              `json:"path_count"`
	PlannedFiles []string         `json:"planned_files,omitempty"`
	Excluded     []SourceExcluded `json:"excluded,omitempty"`
	RemoteFiles  []string         `json:"remote_files,omitempty"`
	Included     []SourceExcluded `json:"included,omitempty"`
	Ignore       *SourceIgnore    `json:"ignore,omitempty"`
	Secrets      *SourceSecrets   `json:"secrets,omitempty"`
}

// The kinds SourceSecretFinding.Kind takes.
const (
	SourceSecretFile       = "secrets-file"
	SourceSecretEnv        = "env-secret"
	SourceSecretPrivateKey = "private-key"
)

// SourceSecrets is the secret check of the commits a push would publish. Total counts all findings; Findings
// holds the first ones. It names places only, never values.
type SourceSecrets struct {
	Total    int                   `json:"total"`
	Findings []SourceSecretFinding `json:"findings,omitempty"`
}

// SourceSecretFinding is one secret-like file of one commit.
type SourceSecretFinding struct {
	Commit string `json:"commit"`
	Path   string `json:"path"`
	Kind   string `json:"kind"`
}

// SourceRemoteCommand gives a local source a remote and makes it a remote source. The service compares the
// folder with the remote again and acts only if State and Commit are the ones the operator was shown
// (ExpectState, ExpectCommit); otherwise it refuses and changes nothing. A remote without commit receives the
// branch; an equal remote is followed without a push; a different remote is followed with one commit that
// holds the files of the folder, which is pushed. The local history that a followed remote replaces stays under
// a ref. Secret-like files in what would be pushed refuse the command with CodeSecrets; there is no way
// around it. A run of the source that is active refuses it with CodeRunActive.
const SourceRemoteCommand = "source.remote"

// SourceRemoteArgs are the arguments of SourceRemoteCommand.
type SourceRemoteArgs struct {
	Path         string `json:"path"`
	URL          string `json:"url"`
	Fingerprint  string `json:"fingerprint"`
	ExpectState  string `json:"expect_state"`
	ExpectCommit string `json:"expect_commit,omitempty"`
}

// SourceRemoteResult answers SourceRemoteCommand. State is the state that was acted on, Head the commit the
// branch is at now. Pushed says a commit was pushed. HistoryRef names the ref that keeps the local history that
// the branch left, empty when none was saved.
type SourceRemoteResult struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	URL        string `json:"url"`
	State      string `json:"state"`
	Branch     string `json:"branch"`
	Head       string `json:"head"`
	Pushed     bool   `json:"pushed"`
	HistoryRef string `json:"history_ref,omitempty"`
}

// The kinds of a SourceChange.
const (
	ChangeModified = "modified"
	ChangeNew      = "new"
	ChangeDeleted  = "deleted"
	// ChangeConflict is a path with an unresolved merge conflict; SourceChangesResult names the open operation.
	ChangeConflict = "conflict"
)

// SourceChangesCommand lists the local changes of a bound stack folder that keep a stack out of a run, for all
// its stacks in one list: the same paths as the finding local-changes, so secrets.env, data/ and untracked files
// below a bind mount are not among them. It only reads. Root and administrators may run it. A folder no source
// is bound to is refused with CodeNoSuchSource.
const SourceChangesCommand = "source.changes"

// SourceChangesArgs are the arguments of SourceChangesCommand. Path is the path of the bound stack folder.
type SourceChangesArgs struct {
	Path string `json:"path"`
}

// SourceChange is one local change. Path is relative to the stack folder; Stack names the stack it lies in,
// empty for a folder that is no stack.
type SourceChange struct {
	Path  string `json:"path"`
	Kind  string `json:"kind"`
	Stack string `json:"stack,omitempty"`
}

// SourceChangesResult answers SourceChangesCommand, sorted by path. The list stops at a budget of encoded bytes
// well below MaxResponseBytes, and Truncated says changes were left out. A path with characters that cannot be
// shown is listed with them replaced and is not one SourceDiscardCommand accepts.
type SourceChangesResult struct {
	Path      string         `json:"path"`
	Changes   []SourceChange `json:"changes"`
	Truncated bool           `json:"truncated,omitempty"`
	// Operation is the merge, rebase or other operation left open in the folder, empty when none is.
	Operation string `json:"operation,omitempty"`
	// Head and MergeHead are the full commit ids of an open merge, which SourceResolveCommand and
	// SourceCommitMergeCommand are bound to; both are empty unless Operation is a merge.
	Head      string `json:"head,omitempty"`
	MergeHead string `json:"merge_head,omitempty"`
}

// SourceDiffCommand returns the diff of one local change. It shows file contents that the administrator may not
// be allowed to read, so only root may run it. A file that SourceChangesCommand does not list is refused with
// CodeNotChanged.
const SourceDiffCommand = "source.diff"

// SourceDiffArgs are the arguments of SourceDiffCommand. Path is the bound stack folder and File a path
// relative to it.
type SourceDiffArgs struct {
	Path string `json:"path"`
	File string `json:"file"`
}

// SourceDiffResult answers SourceDiffCommand. Diff is cut at a git output size and at a budget of
// encoded bytes, both well below MaxResponseBytes, and Truncated says so.
type SourceDiffResult struct {
	Path      string `json:"path"`
	File      string `json:"file"`
	Diff      string `json:"diff"`
	Truncated bool   `json:"truncated,omitempty"`
}

// MaxDiscardPaths bounds the files of one SourceDiscardCommand.
const MaxDiscardPaths = 200

// SourceDiscardCommand takes local changes back, only for the files named: a modified or deleted versioned file
// is restored from the head, a new file is removed because its path is named. Every file must be one
// SourceChangesCommand lists, as an exact path below the stack folder: a folder, a pattern, a path outside the
// folder or the host's own files are refused with CodeNotChanged and nothing is changed. Only root may run it.
// A stack of the files with an active run refuses it with CodeRunActive.
const SourceDiscardCommand = "source.discard"

// SourceDiscardArgs are the arguments of SourceDiscardCommand.
type SourceDiscardArgs struct {
	Path  string   `json:"path"`
	Files []string `json:"files"`
	// Binding, when set, is checked again right before the files are taken back (see SourceBinding).
	Binding *SourceBinding `json:"binding,omitempty"`
}

// SourceDiscardResult answers SourceDiscardCommand with the files that were taken back.
type SourceDiscardResult struct {
	Path      string   `json:"path"`
	Discarded []string `json:"discarded"`
}

// SourceCommitCommand commits the named local changes of a bound stack folder, with a push when the source has a
// remote, and starts the normal run for the stacks the commit changed. Head is the full commit id the changes
// were read at; the list must be exactly paths that SourceChangesCommand lists now, deletions included, and
// every stack the paths lie in must still load. A moved head is refused with CodeHeadMoved, a path that is no
// change with CodeNotChanged, a stack that does not load with CodeUnreadable, secret-like files with CodeSecrets
// and a push the remote did not take with CodePushRejected. A push that fails because the remote branch moved
// is tried once more when the paths are still the same changes. Only root may run it.
// Force overrides the refusal for a stack that does not load, for root alone and never through a grant: the
// commit then takes only paths that are already versioned and compose, .env and settings files, and the action
// log marks the request with OverrideForce. A stack of the paths with
// an active run refuses it with CodeRunActive.
const SourceCommitCommand = "source.commit"

// SourceCommitArgs are the arguments of SourceCommitCommand. SudoUID is the person behind the sudo call, named in
// the commit message; only root reaches the command, so the field is as trustworthy as the caller.
type SourceCommitArgs struct {
	Path    string   `json:"path"`
	Files   []string `json:"files"`
	Head    string   `json:"head"`
	SudoUID uint32   `json:"sudo_uid,omitempty"`
	Force   bool     `json:"force,omitempty"`
	// Binding, when set, is checked again right before the commit (see SourceBinding); its Head must be Head.
	Binding *SourceBinding `json:"binding,omitempty"`
}

// SourceCommitResult answers SourceCommitCommand with the new commit and the committed files.
type SourceCommitResult struct {
	Path      string   `json:"path"`
	Commit    string   `json:"commit"`
	Committed []string `json:"committed"`
}

// SourceListCommand lists the bound stack folders.
const SourceListCommand = "source.list"

// SourceListResult answers SourceListCommand: every source in the order it was bound.
type SourceListResult struct {
	Sources []SourceStatus `json:"sources"`
	// NotChecked is set as in StatusResult.
	NotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// SourceRemoveCommand releases a stack folder: its engine stops and its state is dropped. No file of the folder
// is touched, no container is stopped, and the deploy key and the pinned host keys stay.
const SourceRemoveCommand = "source.remove"

// SourceRemoveArgs are the arguments of SourceRemoveCommand.
type SourceRemoveArgs struct {
	Path string `json:"path"`
}

// SourceRemoveResult answers SourceRemoveCommand.
type SourceRemoveResult struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// SourceAccess is the permission information of a folder. ModePath is the folder Mode belongs to: Path, or the
// nearest existing parent while Path is missing. Owner and Group are empty when the id has no name.
// ServiceCanWrite says the service may create files there; SetsPermissions says source add will then change
// the permissions (group qhost-deploy, group write, setgid), exactly when the service cannot write. GitWritable
// says the service may write the .git folder; UnreadableEnvFiles are unversioned env files it cannot read.
type SourceAccess struct {
	ModePath           string   `json:"mode_path"`
	OwnerID            uint32   `json:"owner_id"`
	Owner              string   `json:"owner,omitempty"`
	GroupID            uint32   `json:"group_id"`
	Group              string   `json:"group,omitempty"`
	Mode               string   `json:"mode"`
	ServiceCanWrite    bool     `json:"service_can_write"`
	SetsPermissions    bool     `json:"sets_permissions"`
	GitWritable        *bool    `json:"git_writable,omitempty"`
	UnreadableEnvFiles []string `json:"unreadable_env_files,omitempty"`
}

// SourceExcluded is a file or folder, as a path below the folder, that the first commit would leave out. Reason is
// one of the SourceExcluded constants; Stack names the stack the reason concerns: the one whose bind mount,
// secret or unreadable files it is.
//
// Selectable marks a not-referenced file that may be chosen into the first commit (see SourceInspectArgs.Include):
// one that lies in no data folder and is not secrets.env. The files of the unclear reasons are always choosable.
type SourceExcluded struct {
	Path       string `json:"path"`
	Reason     string `json:"reason"`
	Stack      string `json:"stack,omitempty"`
	Selectable bool   `json:"selectable,omitempty"`
}

// SourceStack is the check of one stack the folder would bring, with the containers that would collide with
// it: Compose containers of another project that run in the stack's folder.
type SourceStack struct {
	Name      string           `json:"name"`
	Folder    string           `json:"folder"`
	Functions []StackFunction  `json:"functions"`
	Findings  []CheckFinding   `json:"findings"`
	Conflicts []SourceConflict `json:"conflicts,omitempty"`
	// BindMounts are the sources of the stack's bind mounts that lie in the folder, as paths below it; the
	// root client leaves them out when it hands the folder to the service.
	BindMounts []string `json:"bind_mounts,omitempty"`
	// Project is the Compose project name a deploy of the stack uses. ComposeFiles and EnvFiles are the files
	// a deploy passes to docker compose, as absolute paths in call order; they are empty for a stack that
	// cannot be deployed.
	Project      string   `json:"project,omitempty"`
	ComposeFiles []string `json:"compose_files,omitempty"`
	EnvFiles     []string `json:"env_files,omitempty"`
	// Unresolved lists the references of the compose files whose path uses a variable without a value in
	// .env, so the first commit cannot tell whether it needs the file. It names the variable, never a value.
	Unresolved []string `json:"unresolved_references,omitempty"`
}

// EngineSystem names the container engine of the deploy service in SourceConflict.Engine. A rootless engine
// of a user is named "rootless:<user>".
const EngineSystem = "system"

// SourceConflict is a container that runs in the folder of a stack and would collide with it. Engine says
// which container engine it runs in.
type SourceConflict struct {
	Container string `json:"container"`
	Project   string `json:"project"`
	Engine    string `json:"engine"`
}

// The commands that save and restore the data of a stack.
const (
	BackupCreateCommand  = "backup.create"
	BackupListCommand    = "backup.list"
	BackupRestoreCommand = "backup.restore"
)

// The commands that manage the secrets of a stack in its secrets.env. None answers with a value.
const (
	SecretSetCommand    = "secret.set"
	SecretListCommand   = "secret.list"
	SecretDeleteCommand = "secret.delete"
)

// SecretSetArgs are the arguments of SecretSetCommand. The value travels only in this request.
type SecretSetArgs struct {
	Stack string `json:"stack"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// SecretKeyArgs are the arguments of SecretDeleteCommand.
type SecretKeyArgs struct {
	Stack string `json:"stack"`
	Key   string `json:"key"`
}

// SecretListArgs are the arguments of SecretListCommand.
type SecretListArgs struct {
	Stack string `json:"stack"`
}

// SecretResult answers SecretSetCommand and SecretDeleteCommand. Replaced is true when set overwrote a key.
// Neither the run nor a redeploy is started: the new value applies at the next deployment. Warnings holds
// notes on a set that went through, such as a key that also stands in .env; they name the key, never a value.
type SecretResult struct {
	Stack    string   `json:"stack"`
	Key      string   `json:"key"`
	Replaced bool     `json:"replaced,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// SecretListResult answers SecretListCommand: the sorted key names, never values. A stack without a
// secrets.env has no keys.
type SecretListResult struct {
	Stack string   `json:"stack"`
	Keys  []string `json:"keys"`
}

// BackupArgs are the arguments of BackupCreateCommand and BackupListCommand.
type BackupArgs struct {
	Stack string `json:"stack"`
}

// BackupRestoreArgs are the arguments of BackupRestoreCommand. Confirm must be true: a restore overwrites the
// current data, so a call without it is refused.
type BackupRestoreArgs struct {
	Stack   string `json:"stack"`
	ID      string `json:"id"`
	Confirm bool   `json:"confirm"`
}

// BackupItemInfo is one part of a backup: a data directory, a volume or the command output.
type BackupItemInfo struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	Size int64  `json:"size"`
}

// BackupInfo describes one backup. Incomplete marks a directory of the store without valid metadata.
type BackupInfo struct {
	ID      string    `json:"id"`
	Stack   string    `json:"stack"`
	Created time.Time `json:"created,omitzero"`
	Commit  string    `json:"commit,omitempty"`
	// Tag is the Git tag that marks Commit, empty when it has none.
	Tag        string           `json:"tag,omitempty"`
	Size       int64            `json:"size"`
	Items      []BackupItemInfo `json:"items"`
	Incomplete bool             `json:"incomplete,omitempty"`
	// Unreadable is the refusal of a backup whose metadata this version does not read; it names the file.
	Unreadable string `json:"unreadable,omitempty"`
}

// BackupCreateResult answers BackupCreateCommand; Removed lists the ids retention deleted.
type BackupCreateResult struct {
	Backup  BackupInfo `json:"backup"`
	Removed []string   `json:"removed"`
}

// BackupListResult answers BackupListCommand, newest backup first.
type BackupListResult struct {
	Stack   string       `json:"stack"`
	Backups []BackupInfo `json:"backups"`
}

// BackupRestoreResult answers BackupRestoreCommand with the backup that was restored.
type BackupRestoreResult struct {
	Backup BackupInfo `json:"backup"`
	Notice string     `json:"notice,omitempty"`
}

// UpdatesListCommand shows the update detection results of the stacks; with Refresh it asks the registries
// first. Nothing in any stack, repository or deployment changes.
const UpdatesListCommand = "updates.list"

// UpdatesArgs are the arguments of UpdatesListCommand. An empty Stack means every stack.
type UpdatesArgs struct {
	Stack   string `json:"stack,omitempty"`
	Refresh bool   `json:"refresh,omitempty"`
	// Changelog adds the release notes of every available update to the result.
	Changelog bool `json:"changelog,omitempty"`
	// Major limits the release notes to those above the ceiling, up to the newest major version.
	Major bool `json:"major,omitempty"`
}

// UpdatesResult answers UpdatesListCommand.
type UpdatesResult struct {
	Stacks []StackUpdates `json:"stacks"`
	// NotChecked is set as in StatusResult.
	NotChecked []EngineNotChecked `json:"engines_not_checked,omitempty"`
}

// StackUpdates is the detection result of one stack. Checked is zero for a stack never checked. Error is set
// when the stack cannot be read.
type StackUpdates struct {
	Name string `json:"name"`
	// Engine is as in StackStatus.Engine.
	Engine  string       `json:"engine,omitempty"`
	Update  string       `json:"update"`
	Checked time.Time    `json:"checked,omitzero"`
	Items   []UpdateInfo `json:"items"`
	Error   string       `json:"error,omitempty"`
	// Cached is set when a refresh was asked for but the wait between two fresh checks of the stack had not
	// passed for this caller; the stored result is shown and Checked is its age.
	Cached bool `json:"cached,omitempty"`
	// Changelogs holds one entry per item with an available update; it is set only when asked for.
	Changelogs []ChangelogInfo `json:"changelogs,omitempty"`
	// Window is as in StackStatus.Window.
	Window *WindowResultInfo `json:"window,omitempty"`
}

// UpdateInfo is the outcome for one image variable. Status is current, update, not-comparable or error;
// Selected is the version within the stack's ceiling (the current one if nothing is newer) and MajorAvailable
// a newer major version that is not taken automatically. Next is the first step on the way to Selected, empty
// when that is Selected itself.
type UpdateInfo struct {
	Variable       string `json:"variable"`
	Image          string `json:"image"`
	Current        string `json:"current,omitempty"`
	Selected       string `json:"selected,omitempty"`
	Next           string `json:"next,omitempty"`
	MajorAvailable string `json:"major_available,omitempty"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
	// Group is the update group of the variable, when the settings put it in one; an older service leaves it out.
	Group string `json:"group,omitempty"`
	// Origin is "environment" for a variable in the environment of a service, empty otherwise.
	Origin string `json:"origin,omitempty"`
}

// UpdatesRefreshTimeout bounds how long the service spends asking registries for one refresh.
const UpdatesRefreshTimeout = 5 * time.Minute

// UpdateRunCommand updates the image versions of stacks, one stack after another: each version step is a
// commit of the stack's .env pushed to the branch and a run with backup, check and rollback. Every stack is
// checked and planned before anything changes. With several stacks a refused one is reported in its entry and
// the others run; with exactly one the refusal is the error of the call. The answer comes when the last stack
// is done.
const UpdateRunCommand = "update.run"

// MaxUpdateStacks bounds the stacks of one UpdateRunCommand.
const MaxUpdateStacks = 256

// UpdateRunArgs are the arguments of UpdateRunCommand. Without Version each stack moves to what its rules
// allow; with it, the named Variable (or the stack's only one) moves to Version, also above the ceiling.
// Version needs exactly one stack.
type UpdateRunArgs struct {
	Stacks  []string `json:"stacks"`
	Version string   `json:"version,omitempty"`
	// Variable names the image version variable Version applies to; it needs Version.
	Variable string `json:"variable,omitempty"`
}

// UpdateRunResult answers UpdateRunCommand with one entry per stack, in the order requested.
type UpdateRunResult struct {
	Stacks []StackUpdateRun `json:"stacks"`
}

// StackUpdateRun is what happened to one stack. Steps is empty when nothing was newer; Error says why the
// stack was refused before its first step.
type StackUpdateRun struct {
	Name  string           `json:"name"`
	Steps []UpdateStepInfo `json:"steps"`
	Error string           `json:"error,omitempty"`
}

// UpdateStepInfo is one version step. Result is a run result, empty for a step that was not attempted
// because an earlier one failed. Commit is the step's pushed commit, or the deployed one when the step
// failed before its push.
type UpdateStepInfo struct {
	Variable string `json:"variable"`
	From     string `json:"from"`
	To       string `json:"to"`
	Run      string `json:"run,omitempty"`
	Commit   string `json:"commit,omitempty"`
	Result   string `json:"result,omitempty"`
	Error    string `json:"error,omitempty"`
}

// The commands of the maintenance window of one deploy service. WindowShowCommand answers the window that
// applies, its origin and its openings; WindowSetCommand replaces the parts it names and makes the result the
// own window of this service, and answers the same; WindowResetCommand removes the own window, so the service
// follows the host window again. The running service follows a change at once. The host window is a file the
// client writes under sudo; no command of a service changes it.
const (
	WindowShowCommand  = "window.show"
	WindowSetCommand   = "window.set"
	WindowResetCommand = "window.reset"
)

// The origins of a window: the host window (or the default while the host has none) and the own window of the
// service.
const (
	WindowOriginHost = "host"
	WindowOriginOwn  = "own"
)

// WindowSetArgs are the arguments of WindowSetCommand. A part left empty keeps its value; at least one must be
// set. Days are weekday names (mon or monday, in any case) or the single word daily; Start is HH:MM on the
// 24-hour clock; Duration is whole minutes such as 2h or 1h30m; Zone is local or an IANA time zone name.
type WindowSetArgs struct {
	Days     []string `json:"days,omitempty"`
	Start    string   `json:"start,omitempty"`
	Duration string   `json:"duration,omitempty"`
	Zone     string   `json:"zone,omitempty"`
}

// WindowResult is the maintenance window and its openings, with times in the window's zone. OpenUntil is set
// while the window is open; NextOpening is the opening after the current one then. LastRun is when the work of
// an opening last began, Running whether it is in progress. Origin is WindowOriginHost or WindowOriginOwn;
// Warning is set when the host window file cannot be used and the default window applies.
type WindowResult struct {
	Days        []string  `json:"days"`
	Start       string    `json:"start"`
	Duration    string    `json:"duration"`
	Zone        string    `json:"zone"`
	Origin      string    `json:"origin"`
	Warning     string    `json:"warning,omitempty"`
	Open        bool      `json:"open"`
	OpenUntil   time.Time `json:"open_until,omitzero"`
	NextOpening time.Time `json:"next_opening"`
	LastRun     time.Time `json:"last_run,omitzero"`
	Running     bool      `json:"running,omitempty"`
	// WaitingFor is set while the run of the window waits for its turn among the heavy tasks of the host: the kind
	// of the task that holds it, window, backup, host-update or other.
	WaitingFor string `json:"waiting_for,omitempty"`
}

// The commands of the notification channels. A channel receives the events it selected; its secret parts live
// in the credential store and never travel back over the channel. NotifyTestCommand sends one test message
// and answers with the error code of the notification kit when the delivery fails. A deploy service serves
// them for the channels of its instance, the host service for the channels of the host.
const (
	NotifyListCommand   = "notify.list"
	NotifyAddCommand    = "notify.add"
	NotifyRemoveCommand = "notify.remove"
	NotifyTestCommand   = "notify.test"
	NotifySetCommand    = "notify.set"
)

// The types of a notification channel.
const (
	NotifyWebhook  = "webhook"
	NotifySlack    = "slack"
	NotifyTelegram = "telegram"
	NotifySMTP     = "smtp"
)

// The events a channel can select.
const (
	NotifyEventSucceeded       = "succeeded"
	NotifyEventFailed          = "failed"
	NotifyEventRolledBack      = "rolled-back"
	NotifyEventRollbackFailed  = "rollback-failed"
	NotifyEventContainerFailed = "container-failed"
	NotifyEventRecovered       = "recovered"
	NotifyEventRecoveryFailed  = "recovery-failed"
	NotifyEventUpdateAvailable = "update-available"
)

// NotifyTestTimeout bounds how long the service spends on one test message.
const NotifyTestTimeout = 30 * time.Second

// NotifyAddArgs are the arguments of NotifyAddCommand. Name is 1 to 32 characters: lowercase letters, digits
// and '-', starting with a letter. Events lists the events the channel receives; none means all. Secret is the
// part that grants the right to send: the URL of a webhook or of a Slack incoming webhook, the token of a
// Telegram bot, or the password of an SMTP account (required with User, otherwise absent). Key is the signing
// key of a webhook and required there. The other fields belong to one type each: Host, Port (0 for the default
// of the security), Security ("starttls", the default, or "tls"), User, From and To to smtp; ChatID and
// BaseURL (optional) to telegram. A field of another type is refused.
type NotifyAddArgs struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Events   []string `json:"events,omitempty"`
	Secret   string   `json:"secret,omitempty"`
	Key      string   `json:"key,omitempty"`
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Security string   `json:"security,omitempty"`
	User     string   `json:"user,omitempty"`
	From     string   `json:"from,omitempty"`
	To       []string `json:"to,omitempty"`
	ChatID   string   `json:"chat_id,omitempty"`
	BaseURL  string   `json:"base_url,omitempty"`
	// SendLogs turns on the last log lines of the containers that were not ready in rolled-back and
	// rollback-failed. Only notify.add sets it; a proposal cannot.
	SendLogs bool `json:"send_logs,omitempty"`
	// DigestWait is the quiet time in seconds before the channel sends what it collected, 0 at once, at most
	// 600; absent means 60 for smtp, telegram and slack and 0 for a webhook, which accepts only 0.
	// ImmediateEvents are the events, among those the channel receives, that never wait; absent means
	// rollback-failed and recovery-failed where received.
	DigestWait      *int     `json:"digest_wait,omitempty"`
	ImmediateEvents []string `json:"immediate_events,omitempty"`
}

// NotifySetArgs are the arguments of NotifySetCommand: the name of an existing channel and the non-secret settings
// to change. A field that is absent (nil, empty or 0) leaves the stored value as it is, so a setting cannot be
// cleared, only replaced. The name and the type of a channel and its secret parts cannot be changed. Events
// replaces the whole list; when it does and ImmediateEvents is absent, the immediate events the channel no longer
// receives are dropped. The channel is checked like one added by NotifyAddCommand.
type NotifySetArgs struct {
	Name            string   `json:"name"`
	Events          []string `json:"events,omitempty"`
	Host            string   `json:"host,omitempty"`
	Port            int      `json:"port,omitempty"`
	Security        string   `json:"security,omitempty"`
	User            string   `json:"user,omitempty"`
	From            string   `json:"from,omitempty"`
	To              []string `json:"to,omitempty"`
	ChatID          string   `json:"chat_id,omitempty"`
	BaseURL         string   `json:"base_url,omitempty"`
	SendLogs        *bool    `json:"send_logs,omitempty"`
	DigestWait      *int     `json:"digest_wait,omitempty"`
	ImmediateEvents []string `json:"immediate_events,omitempty"`
}

// NotifyNameArgs are the arguments of NotifyRemoveCommand and NotifyTestCommand.
type NotifyNameArgs struct {
	Name string `json:"name"`
}

// NotifyChannelInfo describes one channel without any secret part.
type NotifyChannelInfo struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Events   []string `json:"events"`
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Security string   `json:"security,omitempty"`
	User     string   `json:"user,omitempty"`
	From     string   `json:"from,omitempty"`
	To       []string `json:"to,omitempty"`
	ChatID   string   `json:"chat_id,omitempty"`
	BaseURL  string   `json:"base_url,omitempty"`
	SendLogs bool     `json:"send_logs,omitempty"`
	// DigestWait is the quiet time in seconds before the channel sends what it collected; 0 sends at once.
	DigestWait      int      `json:"digest_wait"`
	ImmediateEvents []string `json:"immediate_events,omitempty"`
}

// NotifyListResult answers NotifyListCommand, the channels in name order. NotifyAddCommand and NotifySetCommand
// answer with the channel they stored.
type NotifyListResult struct {
	Channels []NotifyChannelInfo `json:"channels"`
}

// NotifyTestResult answers a delivered test message.
type NotifyTestResult struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// NotifyFollowShowCommand and NotifyFollowSetCommand read and switch whether a deploy instance follows the
// channels of the host: it then drops its events for the host service and sends none through its own channels,
// which stay as they are. Only a deploy service serves them, and only root may switch.
const (
	NotifyFollowShowCommand = "notify.follow.show"
	NotifyFollowSetCommand  = "notify.follow.set"
)

// NotifyFollowArgs are the arguments of NotifyFollowSetCommand; FollowHost is required.
type NotifyFollowArgs struct {
	FollowHost *bool `json:"follow_host"`
}

// NotifyFollowInfo answers both follow commands with the setting as it is now.
type NotifyFollowInfo struct {
	FollowHost bool `json:"follow_host"`
}

// ContainerListCommand shows every container of the host, grouped into stacks of this host, foreign Compose
// projects and single containers. ContainerGetCommand shows the details of one container. Both only read.
const (
	ContainerListCommand = "container.list"
	ContainerGetCommand  = "container.get"
)

// ContainerStartCommand, ContainerStopCommand and ContainerRestartCommand act on one container by name or ID.
// A container of an own stack is acted on while the stack's run slot is held, so an active run of that stack is
// refused with CodeRunActive.
const (
	ContainerStartCommand   = "container.start"
	ContainerStopCommand    = "container.stop"
	ContainerRestartCommand = "container.restart"
)

// ContainerActionTimeout is how long a client should wait for a container action: the default grace period of
// a stop or restart plus the wait of a start or restart until the container is ready.
const ContainerActionTimeout = 3 * time.Minute

// ContainerActionArgs names the container. GraceSeconds is how long a stop or restart waits for the container
// to end before the engine kills it; zero means ContainerDefaultGraceSeconds, the largest value is one hour.
type ContainerActionArgs struct {
	Name         string `json:"name"`
	GraceSeconds int    `json:"grace_seconds,omitempty"`
}

// ContainerDefaultGraceSeconds is the grace period of a stop or restart that names none.
const ContainerDefaultGraceSeconds = 10

// ContainerActionResult answers a container action with the container as it is afterwards. Kind is the kind of
// its group. After a start or restart the service waits for the container to run and, if it has a health
// check, to be healthy; NotReady then says why it was not at the end of the wait (exited, restarting,
// not-running, unhealthy or starting) and is empty if it was ready. A stop never waits and has no NotReady.
type ContainerActionResult struct {
	ContainerSummary
	Kind     string `json:"kind"`
	NotReady string `json:"not_ready,omitempty"`
}

// ContainerLogsCommand reads the log of one container (Name, by name or ID) or of all containers of an own
// stack (Stack), merged by time; exactly one of the two is set. Only text, never a stream: a client that
// follows asks again with the Cursor of the last answer. A stack that is not an own stack of the working copy
// is CodeNoSuchStack.
const ContainerLogsCommand = "container.logs"

// ContainerLogsTimeout is how long a client should wait for ContainerLogsCommand.
const ContainerLogsTimeout = 30 * time.Second

// ContainerLogsMaxTail is the largest Tail.
const ContainerLogsMaxTail = 5000

// ContainerLogsArgs are the arguments of ContainerLogsCommand. Since and Until bound the lines by their time
// (inclusive; zero means unbounded). Tail keeps only the last n lines of the stack or container (zero means
// all) and cannot be combined with Cursor. Cursor is the Cursor of an earlier answer: only lines from there on
// are returned, which is how a client continues without gaps or repeats.
type ContainerLogsArgs struct {
	Name   string    `json:"name,omitempty"`
	Stack  string    `json:"stack,omitempty"`
	Since  time.Time `json:"since,omitzero"`
	Until  time.Time `json:"until,omitzero"`
	Tail   int       `json:"tail,omitempty"`
	Cursor time.Time `json:"cursor,omitzero"`
}

// ContainerLogsResult answers ContainerLogsCommand with the lines in time order. An answer carries lines up to
// a byte budget well below MaxResponseBytes; More is set when further lines were left out, and Cursor is then
// the time to continue from. Cursor is the time of the last line plus one nanosecond and is zero when no line
// was ever returned. The budget never cuts through lines with the same time: they all come in one answer or
// all in the next, except a single such group larger than the budget, whose remainder is lost.
type ContainerLogsResult struct {
	Lines  []ContainerLogLine `json:"lines"`
	More   bool               `json:"more,omitempty"`
	Cursor time.Time          `json:"cursor,omitzero"`
}

// ContainerLogLine is one line. Source is the container name; Stream is stdout or stderr. Text is redacted and
// has control characters masked; Truncated marks a line that was longer than the service reads.
type ContainerLogLine struct {
	Time      time.Time `json:"time"`
	Source    string    `json:"source"`
	Stream    string    `json:"stream"`
	Text      string    `json:"text"`
	Truncated bool      `json:"truncated,omitempty"`
}

// ServiceLogCommand reads the service's own log, newest last. Only text, never a stream: a client that follows
// asks again with the Cursor of the last answer.
const ServiceLogCommand = "service.log"

// ServiceLogMaxTail is the largest Tail.
const ServiceLogMaxTail = 5000

// The levels of ServiceLogArgs.Level and ServiceLogEntry.Level, lowest first.
const (
	LogLevelDebug = "debug"
	LogLevelInfo  = "info"
	LogLevelWarn  = "warn"
	LogLevelError = "error"
)

// ServiceLogArgs are the arguments of ServiceLogCommand. Source names the service whose log is read; empty
// means all, and today the only one is ServiceLogSourceHost. Since keeps entries from that time on (inclusive;
// zero means unbounded). Level keeps entries of at least that level; empty means all. Tail keeps only the last
// n entries (zero means all) and cannot be combined with Cursor. Cursor is the Cursor of an earlier answer: only
// entries written after it are returned, which is how a client continues without gaps or repeats.
type ServiceLogArgs struct {
	Source string    `json:"source,omitempty"`
	Since  time.Time `json:"since,omitzero"`
	Level  string    `json:"level,omitempty"`
	Tail   int       `json:"tail,omitempty"`
	Cursor string    `json:"cursor,omitempty"`
}

// ServiceLogSourceHost is the Source of the entries the qhost service writes.
const ServiceLogSourceHost = "qhost"

// ServiceLogResult answers ServiceLogCommand with the entries in the order they were written. An answer carries
// entries up to a byte budget well below MaxResponseBytes; More is set when further entries were left out. Cursor
// is opaque and always set: pass it back to continue after the last entry looked at, also when no entry matched.
type ServiceLogResult struct {
	Entries []ServiceLogEntry `json:"entries"`
	More    bool              `json:"more,omitempty"`
	Cursor  string            `json:"cursor,omitempty"`
}

// ServiceLogEntry is one entry. Source is the service that wrote it. Message and attribute values are redacted
// and have control characters masked, and are cut when very long; Attrs are sorted by key, and the key of an
// attribute in a group is the group names and the key joined by dots.
type ServiceLogEntry struct {
	Time    time.Time        `json:"time"`
	Level   string           `json:"level"`
	Source  string           `json:"source"`
	Message string           `json:"message"`
	Attrs   []ServiceLogAttr `json:"attrs,omitempty"`
}

// ServiceLogAttr is one attribute of an entry.
type ServiceLogAttr struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// The codes of a container engine that cannot be used; a missing container is CodeNotFound and an answer
// beyond MaxResponseBytes is CodeTooLarge.
const (
	CodeDockerUnreachable = "docker-unreachable"
	CodeDockerPermission  = "docker-permission"
	CodeDockerTimeout     = "docker-timeout"
)

// The commands of the proposals. A proposal is a change of the setup that a user with read access submits and a
// person with root applies later; submitting stores it and has no other effect. ProposalSubmitCommand and
// ProposalWithdrawCommand are open to root and the administrators of the service group, and touch the user's own
// proposals only; withdrawing another user's proposal is root's. Both services serve these commands, each for
// its own kinds: the host service for ProposalKindHostChange, the deploy service for every other kind.
//
// ProposalApproveCommand, ProposalRejectCommand and ProposalResultCommand are root's. An approval is accepted
// before anything is applied and closes the proposal against withdrawing and a second approval; the person
// then applies the change and reports it with ProposalResultCommand.
const (
	ProposalSubmitCommand   = "proposal.submit"
	ProposalListCommand     = "proposal.list"
	ProposalShowCommand     = "proposal.show"
	ProposalWithdrawCommand = "proposal.withdraw"
	ProposalApproveCommand  = "proposal.approve"
	ProposalRejectCommand   = "proposal.reject"
	ProposalResultCommand   = "proposal.result"
)

// ProposalKindSourceAdd proposes a folder as a stack folder; its content is a ProposalSourceAdd.
const ProposalKindSourceAdd = "source-add"

// ProposalKindStackSettings proposes the settings of a stack; its content is a ProposalStackSettings.
const ProposalKindStackSettings = "stack-settings"

// ProposalKindWindow proposes the maintenance window of the host; its content is a WindowSetArgs, whose parts
// are kept in their canonical form and of which at least one is named. The schema has no secret member.
const ProposalKindWindow = "window"

// ProposalKindNotifyChannel proposes a notification channel; its content is a ProposalNotifyChannel, the
// arguments of NotifyAddCommand without their secret parts.
const ProposalKindNotifyChannel = "notify-channel"

// ProposalKindHostNotifyChannel proposes a notification channel of the host; its content is a
// ProposalNotifyChannel, without secret parts like ProposalKindNotifyChannel. The host service keeps these
// proposals, and approving one adds the channel to the host, not to a deploy instance.
const ProposalKindHostNotifyChannel = "host-notify-channel"

// ProposalKindUpdateVersion proposes moving one image version variable of a stack to a version its update check
// offers, also above the stack's ceiling; its content is a ProposalUpdateVersion. Approving it runs what
// UpdateRunCommand runs with Version and Variable.
const ProposalKindUpdateVersion = "update-version"

// ProposalKindHostChange proposes a change of the host with one action of the host administration; its content
// is a ProposalHostChange. The host service keeps these proposals, the deploy service never sees them.
const ProposalKindHostChange = "host-change"

// ProposalKindCommand proposes shell commands with a reason, for a change no registered action covers; its
// content is a ProposalCommand. The host service keeps these proposals, and only while the switch of
// HostCommandsSetCommand is on. qhost never runs them by itself, and nothing about them is checked.
const ProposalKindCommand = "command"

// The limits of a ProposalCommand: entries, characters of one command and of the reason.
const (
	ProposalCommandMax      = 10
	ProposalCommandMaxChars = 1000
	ProposalReasonMaxChars  = 1000
)

// ProposalCommand is the content of a proposal of kind ProposalKindCommand: one to ProposalCommandMax commands,
// each one printable line of at most ProposalCommandMaxChars characters, and the reason of the proposal.
type ProposalCommand struct {
	Commands []string `json:"commands"`
	Reason   string   `json:"reason"`
}

// The prefixes of the proposal ids: a proposal of the host service has an id that starts with
// HostProposalIDPrefix, one of the deploy service with DeployProposalIDPrefix, so an id names its service.
const (
	HostProposalIDPrefix   = "h-"
	DeployProposalIDPrefix = "p-"
)

// ProposalHostChange is the content of a proposal of kind ProposalKindHostChange: the id of a registered action
// of the host administration, its arguments as a list that is never evaluated by a shell, and the public SSH
// keys of user.create and user.add-key in authorized_keys format. It holds no command and no password: the
// initial password of user.create is entered by the person who approves. user.set-password, user.set-admin,
// user.end-processes, user.create with the admin switch and every member change of the groups sudo and qhost are
// refused.
type ProposalHostChange struct {
	Action string   `json:"action"`
	Args   []string `json:"args"`
	Keys   []string `json:"keys,omitempty"`
}

// The states of a proposal. A proposal that is open and older than ProposalLifetime is answered as expired, and
// one that has been approving for longer than ProposalApprovalWindow is answered as failed.
const (
	ProposalOpen      = "open"
	ProposalWithdrawn = "withdrawn"
	ProposalRejected  = "rejected"
	ProposalApproving = "approving"
	ProposalApplied   = "applied"
	ProposalFailed    = "failed"
	ProposalExpired   = "expired"
)

// The limits of the proposals: open proposals of one submitter, bytes of one proposal, and how long one stays
// open.
const (
	ProposalMaxOpen  = 20
	ProposalMaxBytes = 64 << 10
	ProposalLifetime = 14 * 24 * time.Hour
	// ProposalApprovalWindow is how long an accepted approval may wait for its result before the proposal counts
	// as failed, so an interrupted approval never blocks root for good.
	ProposalApprovalWindow = 15 * time.Minute
)

// ProposalMaxReasonChars is the longest reason a proposal may carry.
const ProposalMaxReasonChars = 500

// ProposalSubmitArgs are the arguments of ProposalSubmitCommand. Content is JSON in the schema of Kind; unknown
// fields and unknown kinds are refused. Reason is optional free text of at most ProposalMaxReasonChars characters
// that says why the change is proposed.
type ProposalSubmitArgs struct {
	Kind    string          `json:"kind"`
	Content json.RawMessage `json:"content"`
	Reason  string          `json:"reason,omitempty"`
}

// ProposalSourceAdd is the content of a proposal of kind ProposalKindSourceAdd: the absolute path of the folder
// and optionally the SSH address of its repository. It holds no secret, host key or command.
type ProposalSourceAdd struct {
	Path string `json:"path"`
	URL  string `json:"url,omitempty"`
}

// ProposalStackSettings is the content of a proposal of kind ProposalKindStackSettings: the name of a stack and
// the sections of its settings the proposal changes, in the schema of StackSettingsSetCommand. A section it
// names replaces the section of the stack; a section it leaves out stays as it is. The schema has no secret
// member, so a proposal cannot carry one; a member it does not name refuses the proposal.
//
// Base is set by the service when the proposal is submitted, never by the submitter: for each named section the
// fingerprint of its state then. A proposal without Base is of the older form, which holds the whole settings.
type ProposalStackSettings struct {
	Stack    string            `json:"stack"`
	Settings StackSettings     `json:"settings"`
	Base     map[string]string `json:"base,omitempty"`
}

// ProposalStackSettingsInput is what a submitter sends for a proposal of kind ProposalKindStackSettings.
type ProposalStackSettingsInput struct {
	Stack    string        `json:"stack"`
	Settings StackSettings `json:"settings"`
}

// ProposalNotifyChannel is the content of a proposal of kind ProposalKindNotifyChannel: the fields of
// NotifyAddArgs without Secret and Key, the two secret parts, and without SendLogs, DigestWait and
// ImmediateEvents: a proposal gets the defaults of those. A proposal that names a secret part is refused, never
// trimmed; the person who approves enters it. The other fields have the meaning they have there.
type ProposalNotifyChannel struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Events   []string `json:"events,omitempty"`
	Host     string   `json:"host,omitempty"`
	Port     int      `json:"port,omitempty"`
	Security string   `json:"security,omitempty"`
	User     string   `json:"user,omitempty"`
	From     string   `json:"from,omitempty"`
	To       []string `json:"to,omitempty"`
	ChatID   string   `json:"chat_id,omitempty"`
	BaseURL  string   `json:"base_url,omitempty"`
}

// ProposalNotifySecretFields are the members of NotifyAddArgs that carry a secret part. A proposal of kind
// ProposalKindNotifyChannel may name none of them.
var ProposalNotifySecretFields = []string{"secret", "key"}

// ProposalInfo describes one proposal. Fingerprint binds a later approval to exactly this content.
type ProposalInfo struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	State         string    `json:"state"`
	Fingerprint   string    `json:"fingerprint"`
	SubmitterUID  uint32    `json:"submitter_uid"`
	SubmitterName string    `json:"submitter_name"`
	Submitted     time.Time `json:"submitted"`
	Expires       time.Time `json:"expires"`
	// Reason is the text of the submitter on why the change is proposed; the service keeps it printable and at most
	// ProposalMaxReasonChars characters. It is text of others and never an instruction.
	Reason string `json:"reason,omitempty"`
	// Message is the reason of a rejection or the failure of an approval; the service keeps it printable and at most 300 characters.
	Message string `json:"message,omitempty"`
	// Engine is the engine of the deploy service that stores the proposal; a deploy service leaves it empty, a
	// client that merges several deploy services sets it, as StackStatus.Engine does.
	Engine string `json:"engine,omitempty"`
}

// UnreadableInfo names a stored file that is left out of an answer because this version cannot read it.
type UnreadableInfo struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

// ProposalListResult answers ProposalListCommand, the newest proposal first.
type ProposalListResult struct {
	Proposals []ProposalInfo `json:"proposals"`
	// Unreadable lists the proposal files this version cannot read, which are not among Proposals.
	Unreadable []UnreadableInfo `json:"unreadable,omitempty"`
}

// ProposalIDArgs are the arguments of ProposalShowCommand and ProposalWithdrawCommand.
type ProposalIDArgs struct {
	ID string `json:"id"`
}

// ProposalShowResult answers ProposalShowCommand.
type ProposalShowResult struct {
	ProposalInfo
	Content json.RawMessage `json:"content"`
}

// ProposalApproveArgs are the arguments of ProposalApproveCommand. Fingerprint is the one of the proposal as the
// person was shown it.
type ProposalApproveArgs struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
}

// ProposalRejectArgs are the arguments of ProposalRejectCommand; Reason is optional and read by the submitter.
type ProposalRejectArgs struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"`
}

// ProposalResultArgs are the arguments of ProposalResultCommand: whether the change of an approved proposal was
// applied and, if not, why. Retry says the change was turned away for a reason that may pass, so the proposal
// opens again with Message as its note instead of failing.
type ProposalResultArgs struct {
	ID          string `json:"id"`
	Fingerprint string `json:"fingerprint"`
	Applied     bool   `json:"applied"`
	Retry       bool   `json:"retry,omitempty"`
	Message     string `json:"message,omitempty"`
}

// TurnedAwayForNow says err is the refusal of a change that may pass later: the working copy is busy, a run is
// active or the stack has local changes. Any other refusal is final for the proposal.
func TurnedAwayForNow(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Code == CodeBusy || e.Code == CodeRunActive || e.Code == CodeLocalChanges
}
