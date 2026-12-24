package control

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/version"
)

// StationsRunDir holds the channels of the deploy services for the control stations, one folder per role and below it
// one per deploy service. It lies apart from the channels for administrators, whose names derive from user names.
const StationsRunDir = "/run/qhost-stations"

// The folder of a deploy service below StationAccount.DeployDir: stationSystemDir for that of the system engine, the
// prefix and the user for the instance of a rootless engine.
const (
	stationSystemDir      = "system"
	stationRootlessPrefix = "rootless-"
)

// RootlessEngine starts the id of a rootless engine; the name of its user follows.
const RootlessEngine = "rootless:"

var engineUser = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

// DeployDir is the folder with the channels of the deploy services for the account.
func (a StationAccount) DeployDir() string { return StationsRunDir + "/" + a.Role }

// DeployEndpoint returns the channel of the deploy service of engine, EngineSystem or "rootless:<user>", for the
// account; false for any other engine. The setup makes its directory, owned by the user the service runs as.
func (a StationAccount) DeployEndpoint(engine string) (localipc.ServiceEndpoint, bool) {
	ep := localipc.ServiceEndpoint{Dir: a.DeployDir() + "/" + stationSystemDir, SocketBase: "control", ServiceUser: "root",
		Group: a.User, ErrorName: "deploy service"}
	if engine == EngineSystem {
		return ep, true
	}
	user, ok := strings.CutPrefix(engine, RootlessEngine)
	if !ok || !engineUser.MatchString(user) {
		return localipc.ServiceEndpoint{}, false
	}
	ep.Dir, ep.ServiceUser = a.DeployDir()+"/"+stationRootlessPrefix+user, user
	return ep, true
}

// StationEngineOf returns the engine whose channel lies in the folder called name below StationAccount.DeployDir.
func StationEngineOf(name string) (engine string, ok bool) {
	if name == stationSystemDir {
		return EngineSystem, true
	}
	user, ok := strings.CutPrefix(name, stationRootlessPrefix)
	return RootlessEngine + user, ok && engineUser.MatchString(user)
}

// StationStacksCommand asks for the stacks of the host, in either role. It takes no arguments and answers a
// StationStacksResult. The deploy services answer it on their channels for the control stations, never the host
// service, so it is no StationQuestion.
const StationStacksCommand = "station.stacks"

// CodeStationsOff answers a control station at a deploy service that no administrator of the host opened to the
// control stations. The forced command keeps it to itself: the instance does not exist for a station.
const CodeStationsOff = "stations-off"

// ErrStationsOff is the answer of CodeStationsOff.
func ErrStationsOff() *Error {
	return NewError(CodeStationsOff, "this deploy service does not answer control stations")
}

// The states of a StationStack.
const (
	StationStackRunning = "running"
	// StationStackPending runs while a newer commit waits for its deploy.
	StationStackPending = "pending"
	// StationStackFailing: a container failed, the HTTP check fails or the last run did.
	StationStackFailing = "failing"
	// StationStackBlocked gets no run until a person acts on the host.
	StationStackBlocked = "blocked"
	StationStackStopped = "stopped"
	// StationStackPaused runs, and the maintenance window leaves it alone.
	StationStackPaused = "paused"
	// StationStackBusy: a run or other work holds it now.
	StationStackBusy = "busy"
	// StationStackRemoved: its folder is gone from the source, and nothing stopped it.
	StationStackRemoved     = "removed"
	StationStackNotDeployed = "not-deployed"
)

var stationStackStates = []string{StationStackRunning, StationStackPending, StationStackFailing, StationStackBlocked, StationStackStopped,
	StationStackPaused, StationStackBusy, StationStackRemoved, StationStackNotDeployed}

// The limits of one answer, which keep it well below MaxResponseBytes.
const (
	MaxStationStacks        = 2000
	MaxStationStackVersions = 8
)

// StationStacksResult answers StationStacksCommand, by name and engine. Unanswered says that stacks are missing because
// a deploy service did not answer or could not read all of them, More that some are left out because there are more
// than one answer takes.
type StationStacksResult struct {
	Stacks     []StationStack `json:"stacks"`
	Unanswered bool           `json:"unanswered,omitempty"`
	More       bool           `json:"more,omitempty"`
}

// StationStack is one stack as a control station sees it: no path, address, image, commit or text of a finding or an
// error. Engine is EngineSystem or "rootless:<user>", State one of the StationStack states, LastResult and LastRun the
// result and the start of the last finished run.
type StationStack struct {
	Name       string                `json:"name"`
	Engine     string                `json:"engine"`
	State      string                `json:"state"`
	Versions   []StationStackVersion `json:"versions,omitempty"`
	LastResult string                `json:"last_result,omitempty"`
	LastRun    *time.Time            `json:"last_run,omitempty"`
}

// StationStackVersion is the version an image variable has and, when the last update check found one, the version an
// update within the update rule of the stack goes to.
type StationStackVersion struct {
	Variable string `json:"variable"`
	Version  string `json:"version"`
	Update   string `json:"update,omitempty"`
}

var (
	// stationStackName is the form of a stack name a deploy service accepts.
	stationStackName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	stationVariable  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	stationResult    = regexp.MustCompile(`^[a-z][a-z-]{0,31}$`)
	stationTag       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	// shortVersion is a version that names no patch release, which version.Split does not take: 16, v3.2 or 16-alpine.
	// Four numbers would be an address.
	shortVersion = regexp.MustCompile(`^[vV]?[0-9]{1,8}(\.[0-9]{1,8}){0,2}([-_][A-Za-z0-9][A-Za-z0-9._-]*)?$`)
)

// validStationVersion reports whether v has the form of a version, not of any other tag.
func validStationVersion(v string) bool {
	_, ok := version.Split(v)
	return stationTag.MatchString(v) && (ok || shortVersion.MatchString(v))
}

// ValidStationEngine reports whether engine is EngineSystem or "rootless:<user>" with a user of the form of one.
func ValidStationEngine(engine string) bool {
	user, ok := strings.CutPrefix(engine, RootlessEngine)
	return engine == EngineSystem || (ok && engineUser.MatchString(user))
}

// Checked returns r as the answer of the deploy service of engine with nothing but values of the form they must have:
// a stack without one is left out, and so is any other value. The answer of a rootless instance comes from its user,
// who is not trusted.
func (r StationStacksResult) Checked(engine string) StationStacksResult {
	return r.checked(func(string) (string, bool) { return engine, true })
}

// CheckedHost is Checked for the answer of a host, which names the engine of each stack itself: a stack whose engine is
// none of ValidStationEngine is left out, and a name that an engine has twice is kept once.
func (r StationStacksResult) CheckedHost() StationStacksResult {
	return r.checked(func(engine string) (string, bool) { return engine, ValidStationEngine(engine) })
}

// checked is Checked with the engine of each stack from engineOf, which says whether the stack has a valid one.
func (r StationStacksResult) checked(engineOf func(string) (string, bool)) StationStacksResult {
	out := StationStacksResult{Stacks: []StationStack{}, Unanswered: r.Unanswered, More: r.More}
	seen := map[[2]string]bool{}
	for _, s := range r.Stacks {
		engine, ok := engineOf(s.Engine)
		if !ok || !stationStackName.MatchString(s.Name) || !slices.Contains(stationStackStates, s.State) || seen[[2]string{engine, s.Name}] {
			continue
		}
		seen[[2]string{engine, s.Name}] = true
		st := StationStack{Name: s.Name, Engine: engine, State: s.State, LastRun: plausibleStationTime(s.LastRun)}
		if stationResult.MatchString(s.LastResult) {
			st.LastResult = s.LastResult
		}
		for _, v := range s.Versions {
			if !stationVariable.MatchString(v.Variable) || !validStationVersion(v.Version) || len(st.Versions) == MaxStationStackVersions {
				continue
			}
			if !validStationVersion(v.Update) {
				v.Update = ""
			}
			st.Versions = append(st.Versions, v)
		}
		out.Stacks = append(out.Stacks, st)
	}
	return out.bounded()
}

// plausibleStationTime returns t in UTC, or nil when it is none or lies out of a plausible range.
func plausibleStationTime(t *time.Time) *time.Time {
	if t == nil || t.Year() < 2000 || t.After(time.Now().Add(24*time.Hour)) {
		return nil
	}
	utc := t.UTC()
	return &utc
}

// Failing is the number of stacks in the state StationStackFailing.
func (r StationStacksResult) Failing() int {
	n := 0
	for _, s := range r.Stacks {
		if s.State == StationStackFailing {
			n++
		}
	}
	return n
}

// Join adds the stacks of other to r.
func (r StationStacksResult) Join(other StationStacksResult) StationStacksResult {
	return StationStacksResult{Stacks: append(slices.Clip(r.Stacks), other.Stacks...), Unanswered: r.Unanswered || other.Unanswered,
		More: r.More || other.More}.bounded()
}

// bounded orders the stacks and leaves those out that one answer does not take.
func (r StationStacksResult) bounded() StationStacksResult {
	slices.SortStableFunc(r.Stacks, func(a, b StationStack) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Engine, b.Engine))
	})
	kept := withinAnswer(func(n int) []StationStack { return r.Stacks[:min(n, len(r.Stacks))] })
	r.Stacks, r.More = kept, r.More || len(kept) < len(r.Stacks)
	return r
}

// withinAnswer returns the entries that keep picks out of a list of stacks for as many as one answer takes: at most
// MaxStationStacks, and fewer when their text would not fit.
func withinAnswer[T any](keep func(n int) []T) []T {
	const budget = MaxResponseBytes - 64<<10
	for n := MaxStationStacks; ; {
		kept := keep(n)
		b, err := json.Marshal(kept)
		if err != nil || len(b) <= budget {
			return kept
		}
		n = min(len(kept)-1, len(kept)*budget/len(b))
	}
}

// StationAccessShowCommand and StationAccessSetCommand read and switch, on the channel for administrators, whether a
// deploy service answers control stations. Only root switches it.
const (
	StationAccessShowCommand = "station.access.show"
	StationAccessSetCommand  = "station.access.set"
)

// StationAccessArgs are the arguments of StationAccessSetCommand; On is required.
type StationAccessArgs struct {
	On *bool `json:"on"`
}

// StationAccessInfo answers both commands. Always says that the service belongs to the administrators of the host: it
// is that of the system engine or its user is one of them, and then it answers whatever was switched. On is whether it
// answers now.
type StationAccessInfo struct {
	On     bool `json:"on"`
	Always bool `json:"always"`
}

// StationRequest is everything a request of a control station account may hold; any other field refuses it.
type StationRequest struct {
	V       int             `json:"v"`
	Command string          `json:"command"`
	Args    json.RawMessage `json:"args,omitempty"`
	Station string          `json:"station"`
}
