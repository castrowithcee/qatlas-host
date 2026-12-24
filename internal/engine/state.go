package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	stateSchema = 6
	// keepRuns bounds the run history, and with it the run logs, per stack.
	keepRuns = 50
)

// stateOlder are the older numbers of the state that are still read. Formats 2 to 6 only added optional
// fields and a result word, so an older file is valid as it is; it is rewritten with stateSchema on the next
// change.
var stateOlder = []int{1, 2, 3, 4, 5}

// Results of a run.
const (
	ResultSucceeded = "succeeded"
	// ResultFailed is a run that changed nothing it could go back from: it failed before the stack was
	// stopped, or the stack had never been deployed.
	ResultFailed = "failed"
	// ResultRolledBack is a failed run whose rollback brought the stack back to its previous state.
	ResultRolledBack = "rolled-back"
	// ResultRollbackFailed is a failed run whose rollback failed too; the stack is stopped and paused.
	ResultRollbackFailed = "rollback-failed"
	// ResultNotReady is a run whose containers run but whose HTTP check stayed red until its timeout. The
	// commit counts as rolled out; the stack is neither rolled back nor locked, and it is not proven.
	ResultNotReady = "not-ready"
)

// What started a run.
const (
	TriggerPoll   = "poll"
	TriggerManual = "manual"
	// TriggerUpdate is a step of an update, see Engine.Update.
	TriggerUpdate = "update"
	// TriggerObserve is the rollback of an update whose stack failed in its observation time, see
	// Engine.RollbackUpdate.
	TriggerObserve = "observe"
	// TriggerReturn is the return of a stack to the versions before an update, see Engine.Return.
	TriggerReturn = "return"
)

// Kinds of findings. The poll replaces the findings of a stack as a whole in every cycle.
const (
	FindingLocalChanges = "local-changes" // the stack is skipped
	FindingUnreadable   = "unreadable"    // the stack cannot be read and is skipped
	FindingFailedCommit = "failed-commit" // the last run of this commit failed; only a new commit or a manual run retries
	FindingDiff         = "diff-failed"   // the changes since the deployed commit cannot be determined
	FindingRemoved      = "removed"       // the folder is gone or unreadable; nothing is stopped
	FindingPaused       = "paused"        // a rollback failed; no run starts until the stack is resumed
	FindingStopped      = "stopped"       // the stack was stopped, through qhost or outside; no run starts until it is started
	// FindingDataDirMissing means bind-mount source directories are missing and the image runs as a non-root
	// user, so Docker would create them owned by root; no run starts until they exist.
	FindingDataDirMissing = "data-dir-missing"
	// FindingProjectRenamed is a deployed stack whose folder now has another project name, on both names: the
	// new name gets no automatic run, since the old project is not stopped; a manual run decides.
	FindingProjectRenamed = "project-renamed"
	// FindingNameCollision is a stack whose name a stack of another source already uses: the one deployed
	// first, or else the one of the source bound first, keeps the name; this one is never deployed.
	FindingNameCollision = "name-collision"
	// FindingTagRejected means the tag of the last finished run could not be set or pushed, or its old tags
	// could not be deleted. The run is not affected; the finding stays until a later run's tags are done.
	FindingTagRejected = "tag-rejected"
	// FindingContainerFailed is not stored with the findings of a poll; status derives it from StackState.Failure.
	FindingContainerFailed = "container-failed"
)

// Kinds of a container failure found between runs, see Failure.
const (
	FailureExited      = "exited"       // a container exited or died without a stop through qhost
	FailureUnhealthy   = "unhealthy"    // a container stayed unhealthy
	FailureRestartLoop = "restart-loop" // a container's restart count keeps rising
	FailureMissing     = "missing"      // a deployed stack has no container and nothing tells why
)

var (
	runIDRe    = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{8}$`)
	commitRe   = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
	maxNameLen = 255
	ownerRe    = regexp.MustCompile(`^(?:[0-9]{1,10}:[0-9]{1,10})?$`)
)

// maxDataDirs bounds the directories one run reports.
const maxDataDirs = 64

// State is everything the engine remembers. It holds commit ids, names and redacted texts, never a secret.
type State struct {
	Schema int `json:"schema"`
	// LastPoll is when a poll last finished; PollError tells why it could not complete, empty when it did.
	LastPoll  time.Time `json:"last_poll,omitzero"`
	PollError string    `json:"poll_error,omitempty"`
	// Head and RemoteHead are the working copy and the fetched branch as of the last poll.
	Head       string `json:"head,omitempty"`
	RemoteHead string `json:"remote_head,omitempty"`
	// Note says why the working copy was not brought up to date, empty otherwise.
	Note string `json:"note,omitempty"`
	// GitUnsafe is the finding git-unsafe: why git is not run in the folder. The next poll that can run git clears it.
	GitUnsafe string                `json:"git_unsafe,omitempty"`
	Stacks    map[string]StackState `json:"stacks,omitempty"`
	// Held are the new stacks held back by a limit; nil while none is. They are not in Stacks.
	Held *Held `json:"held,omitempty"`
	// Confirmed are the new stacks a person let in, name to folder, until the next poll takes them into Stacks.
	Confirmed map[string]string `json:"confirmed,omitempty"`
	// Runs is the history, oldest first.
	Runs []RunRecord `json:"runs,omitempty"`
}

// StackState is what the engine knows about one stack.
type StackState struct {
	// Folder is the stack's folder in the repository, empty when it equals the name, as in every state written
	// before a stack could have a name of its own.
	Folder string `json:"folder,omitempty"`
	// Deployed is the commit of the last successful run; empty for a stack that was never deployed.
	Deployed string `json:"deployed,omitempty"`
	// DeployedTag is the tag that marks Deployed in the repository, empty when none was set or pushed.
	DeployedTag string `json:"deployed_tag,omitempty"`
	// Pending is the commit the stack waits to be deployed at; empty when it is up to date.
	Pending string `json:"pending,omitempty"`
	// FailedCommit is the commit the last run failed at, until a run succeeds.
	FailedCommit string       `json:"failed_commit,omitempty"`
	LastRun      *RunRecord   `json:"last_run,omitempty"`
	Findings     []Finding    `json:"findings,omitempty"`
	Dropped      *DroppedTrig `json:"dropped,omitempty"`
	// Removed is set while the stack's folder is missing from the repository.
	Removed bool `json:"removed,omitempty"`
	// Paused is set when a rollback failed; it is cleared only by Resume.
	Paused *Pause `json:"paused,omitempty"`
	// OperatorPause and Pin are the operator's marks, see Hold. They are independent of Paused and survive
	// runs, polls and restarts; only SetPause and SetPin change them.
	OperatorPause *Hold `json:"operator_pause,omitempty"`
	Pin           *Hold `json:"pin,omitempty"`
	// Stopped is set by a stop through qhost and cleared only by a start: polls, the window and manual
	// restarts leave the stack as it is.
	Stopped *Hold `json:"stopped,omitempty"`
	// Outside is set while containers of the stack are stopped or removed outside qhost; a start clears it.
	Outside *OutsideStop `json:"outside,omitempty"`
	// DataDirs is set while the stack waits for missing data directories.
	DataDirs *DataDirWait `json:"data_dirs,omitempty"`
	// Updates is the result of the last update detection; nil for a stack that was never checked.
	Updates *UpdateCheck `json:"updates,omitempty"`
	// Failure is the open container failure the monitor found between runs; nil while the stack runs.
	Failure *Failure `json:"failure,omitempty"`
	// Services are the Compose services seen running healthy at the monitor's last good observation; a
	// service missing from the containers later is a failure. Empty until the first good observation after a run.
	Services []string `json:"services,omitempty"`
	// StoppedContainers are the IDs of containers stopped through qhost; the monitor does not report them
	// until they run again or are gone.
	StoppedContainers []string `json:"stopped_containers,omitempty"`
	// Repair is the monitor's repair of the stack's failures by restarts; nil while none is planned or counts.
	Repair *Repair `json:"repair,omitempty"`
	// Observe is the update under observation, set by the last run when it was a successful update step and
	// the stack's observation time is not zero. It stays after Until has passed, until the next run.
	Observe *Observation `json:"observe,omitempty"`
	// FailedVersions maps an image version variable to the version whose update failed, by its check or in its
	// observation time and was rolled back. The automatic update plans no step to such a version; an update
	// to it or to a higher one, by hand or not, removes it. Only the failed step is recorded.
	FailedVersions map[string]string `json:"failed_versions,omitempty"`
	// Images are the image fingerprints after the last run that left the stack running, empty when unread.
	Images []ImageFingerprint `json:"images,omitempty"`
	// Readiness is set for a stack with an HTTP check by its last run and the monitor's checks; nil for one
	// without, and in a state written before the field existed.
	Readiness *Readiness `json:"readiness,omitempty"`
	// Window is the result of the last maintenance window for the stack; nil until one gave it a result.
	Window *WindowResult `json:"window,omitempty"`
}

// MaxRepairAttempts is how many restarts the monitor makes before it halts the repair of a stack.
const MaxRepairAttempts = 3

// Repair is how far the container monitor got in repairing a stack's failures by restarts. Attempts counts the
// restarts since the stack last ran an hour without failure; Last is when the latest was made and Next when the
// next is due, zero when none is due. StableSince is when the readings became clean again, zero while a failure
// is detected. Halted is set when the restarts did not help: no restart is made until Resume clears it.
type Repair struct {
	Attempts    int       `json:"attempts,omitempty"`
	Last        time.Time `json:"last,omitzero"`
	Next        time.Time `json:"next,omitzero"`
	StableSince time.Time `json:"stable_since,omitzero"`
	Halted      *Hold     `json:"halted,omitempty"`
}

// MaxMonitorServices bounds Services.
const MaxMonitorServices = 256

// Failure is one failure of a stack's containers: what kind, which container (or service for a missing one)
// and since when. It lasts until the stack runs again.
type Failure struct {
	Kind      string    `json:"kind"`
	Container string    `json:"container,omitempty"`
	Since     time.Time `json:"since"`
	// Cause is the cause word of the event that reported the failure, empty when none is known; Finding is what
	// Docker said about the container then, nil when it was not read. Its text is redacted.
	Cause   string            `json:"cause,omitempty"`
	Finding *ContainerFinding `json:"finding,omitempty"`
}

// folder returns the folder of the stack stored under name.
func (s StackState) folder(name string) string {
	if s.Folder == "" {
		return name
	}
	return s.Folder
}

// folderField is what StackState.Folder holds for st.
func folderField(st stacks.Stack) string {
	if st.Folder == st.Name {
		return ""
	}
	return st.Folder
}

// Limits of a stored update check. The detector clips to them, so a valid result is never refused.
const (
	MaxUpdateItems = 256
	// MaxUpdateText bounds every text of an item in bytes.
	MaxUpdateText = 1024
)

// Statuses of an update item.
const (
	UpdateCurrent       = "current"
	UpdateAvailable     = "update"
	UpdateNotComparable = "not-comparable"
	UpdateError         = "error"
)

// UpdateCheck is the result of one update detection of a stack: when the registries were asked and what they
// said for each image variable. It holds versions and fixed texts, never registry answers or credentials.
type UpdateCheck struct {
	Checked time.Time    `json:"checked"`
	Items   []UpdateItem `json:"items,omitempty"`
	// Patches are the patches available for images with a fixed tag, found by a run that asked for them. Nil
	// means the run did not ask: RecordUpdates then keeps the earlier ones. They are only a hint and never taken.
	Patches []PatchNote `json:"patches,omitempty"`
}

// PatchNote says that the image of a service, which has the fixed tag Current in the compose file, has a
// higher patch of the same release line and variant on the registry. With Newer set, Current is a floating or
// incomplete tag instead, and Available is the digest the registry now has under it, which differs from the
// digest the service runs.
type PatchNote struct {
	Service   string `json:"service"`
	Image     string `json:"image"`
	Current   string `json:"current"`
	Available string `json:"available"`
	Newer     bool   `json:"newer,omitempty"`
}

// UpdateItem is the outcome for one image variable. Selected is the version within the stack's ceiling and
// equals Current when there is nothing newer; MajorAvailable is a newer major version that is never taken
// automatically. Next is the first step of the path to Selected, empty when that is Selected itself. Error is a short fixed text for a status of UpdateNotComparable or UpdateError.
type UpdateItem struct {
	Variable       string `json:"variable"`
	Image          string `json:"image"`
	Current        string `json:"current,omitempty"`
	Selected       string `json:"selected,omitempty"`
	Next           string `json:"next,omitempty"`
	MajorAvailable string `json:"major_available,omitempty"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
	// Origin is stacks.OriginEnvironment for a variable in the environment of a service, empty otherwise.
	Origin string `json:"origin,omitempty"`
}

// Pause records why a stack gets no runs: the run whose rollback failed and its redacted reason.
type Pause struct {
	Time   time.Time `json:"time"`
	Run    string    `json:"run"`
	Reason string    `json:"reason,omitempty"`
}

// Hold records an operator's mark on a stack and since when it is set.
type Hold struct {
	Since time.Time `json:"since"`
}

// Finding is a fact about a stack that needs a human or explains why the stack is skipped.
type Finding struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
	// Dirs is set for FindingDataDirMissing.
	Dirs []MissingDir `json:"dirs,omitempty"`
}

// MissingDir is a bind-mount source directory below the stack folder that does not exist. Path is clean,
// slash-separated and relative to the stack folder. Container is the "UID:GID" the container's user has and
// Owner the proposed host "UID:GID" that user stands for in the engine's user namespace; Owner is empty when
// it could not be determined, and Warning then says why.
type MissingDir struct {
	Path      string `json:"path"`
	Owner     string `json:"owner,omitempty"`
	Container string `json:"container,omitempty"`
	Warning   string `json:"warning,omitempty"`
}

// DataDirWait records the commit a run found missing data directories at and which ones. The stack gets no
// run for that commit until they all exist; a different commit runs and checks again.
type DataDirWait struct {
	Commit string       `json:"commit"`
	Dirs   []MissingDir `json:"dirs"`
}

// DroppedTrig records the latest trigger that found a run of the stack active and was dropped.
type DroppedTrig struct {
	Time    time.Time `json:"time"`
	Trigger string    `json:"trigger"`
}

// RunRecord is one finished run.
type RunRecord struct {
	ID       string        `json:"id"`
	Stack    string        `json:"stack"`
	Commit   string        `json:"commit"`
	Trigger  string        `json:"trigger"`
	Started  time.Time     `json:"started"`
	Duration time.Duration `json:"duration"`
	Result   string        `json:"result"`
	// Error is the redacted reason of a run that did not succeed.
	Error string `json:"error,omitempty"`
	// Backup is the id of the backup the run made, empty when it made none.
	Backup string `json:"backup,omitempty"`
	// RolledBackTo is the commit a successful rollback left the stack at.
	RolledBackTo string `json:"rolled_back_to,omitempty"`
	// Tag is the tag the run set on the commit the stack runs at after it (Commit after a success,
	// RolledBackTo after a rollback), empty when none was set or the remote refused it.
	Tag string `json:"tag,omitempty"`
	// Images are the image fingerprints after a success or a rollback, empty when unread.
	Images []ImageFingerprint `json:"images,omitempty"`
}

func validateState(s State) error {
	if err := formatnum.Check(stateFile, "schema", s.Schema, stateSchema, stateOlder...); err != nil {
		return err
	}
	for name, st := range s.Stacks {
		if name == "" || len(name) > maxNameLen {
			return errors.New("invalid stack name")
		}
		if len(st.Folder) > maxNameLen {
			return errors.New("invalid stack folder")
		}
		for _, c := range []string{st.Deployed, st.Pending, st.FailedCommit} {
			if c != "" && !commitRe.MatchString(c) {
				return errors.New("invalid commit id")
			}
		}
		if st.Paused != nil && !runIDRe.MatchString(st.Paused.Run) {
			return errors.New("invalid run id")
		}
		for _, h := range []*Hold{st.OperatorPause, st.Pin, st.Stopped} {
			if h != nil && h.Since.IsZero() {
				return errors.New("invalid hold")
			}
		}
		if w := st.DataDirs; w != nil {
			if err := validateDataDirs(*w); err != nil {
				return err
			}
		}
		if st.Updates != nil {
			if err := validateUpdates(*st.Updates); err != nil {
				return err
			}
		}
		if err := validateMonitor(st); err != nil {
			return err
		}
		if err := errors.Join(validateObservation(st.Observe), validateFailedVersions(st.FailedVersions),
			validateReadiness(st.Readiness), validateWindow(st.Window), validateFailureCause(st.Failure), validateOutside(st.Outside)); err != nil {
			return err
		}
	}
	return errors.Join(validateHistory(s), validateHeld(s.Held), validateConfirmed(s.Confirmed))
}

func validateMonitor(st StackState) error {
	if f := st.Failure; f != nil {
		switch f.Kind {
		case FailureExited, FailureUnhealthy, FailureRestartLoop, FailureMissing:
		default:
			return errors.New("invalid failure kind")
		}
		if f.Since.IsZero() || len(f.Container) > maxNameLen {
			return errors.New("invalid failure")
		}
	}
	if len(st.Services) > MaxMonitorServices {
		return errors.New("too many services")
	}
	for _, n := range st.Services {
		if n == "" || len(n) > maxNameLen {
			return errors.New("invalid service name")
		}
	}
	if len(st.StoppedContainers) > MaxMonitorServices {
		return errors.New("too many stopped containers")
	}
	for _, id := range st.StoppedContainers {
		if id == "" || len(id) > maxNameLen {
			return errors.New("invalid container id")
		}
	}
	if r := st.Repair; r != nil && (r.Attempts < 0 || r.Attempts > MaxRepairAttempts || (r.Halted != nil && r.Halted.Since.IsZero())) {
		return errors.New("invalid repair")
	}
	return nil
}

func decodeState(b []byte) (State, error) {
	var s State
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	err := dec.Decode(&s)
	return s, err
}

func encodeState(s State) ([]byte, error) { return json.MarshalIndent(s, "", "  ") }

// clone copies the maps and slices, so a returned snapshot never shares memory with engine state.
func (s State) clone() State {
	out := s
	out.Held, out.Confirmed = s.Held.clone(), maps.Clone(s.Confirmed)
	out.Stacks = make(map[string]StackState, len(s.Stacks))
	for k, v := range s.Stacks {
		v.Findings = append([]Finding(nil), v.Findings...)
		if v.LastRun != nil {
			r := *v.LastRun
			v.LastRun = &r
		}
		v.Dropped = clonePtr(v.Dropped)
		v.Paused = clonePtr(v.Paused)
		if v.DataDirs != nil {
			w := *v.DataDirs
			w.Dirs = append([]MissingDir(nil), w.Dirs...)
			v.DataDirs = &w
		}
		v.OperatorPause = clonePtr(v.OperatorPause)
		v.Pin = clonePtr(v.Pin)
		v.Stopped, v.Outside = clonePtr(v.Stopped), v.Outside.clone()
		if v.Updates != nil {
			u := *v.Updates
			u.Items = append([]UpdateItem(nil), u.Items...)
			u.Patches = slices.Clone(u.Patches)
			v.Updates = &u
		}
		if v.Failure = clonePtr(v.Failure); v.Failure != nil {
			v.Failure.Finding = v.Failure.Finding.clone()
		}
		v.Services, v.Images = append([]string(nil), v.Services...), slices.Clone(v.Images)
		v.StoppedContainers = append([]string(nil), v.StoppedContainers...)
		if v.Repair != nil {
			r := *v.Repair
			if r.Halted != nil {
				h := *r.Halted
				r.Halted = &h
			}
			v.Repair = &r
		}
		v.Observe, v.Readiness, v.Window = clonePtr(v.Observe), clonePtr(v.Readiness), clonePtr(v.Window)
		v.FailedVersions = maps.Clone(v.FailedVersions)
		out.Stacks[k] = v
	}
	out.Runs = append([]RunRecord(nil), s.Runs...)
	return out
}

// addRun appends the record and trims the history of its stack; the records dropped are returned.
func (s *State) addRun(r RunRecord) (dropped []RunRecord) {
	s.Runs = append(s.Runs, r)
	n := 0
	for _, x := range s.Runs {
		if x.Stack == r.Stack {
			n++
		}
	}
	kept := s.Runs[:0:0]
	for _, x := range s.Runs {
		if x.Stack == r.Stack && n > keepRuns {
			n--
			dropped = append(dropped, x)
			continue
		}
		kept = append(kept, x)
	}
	s.Runs = kept
	return dropped
}
