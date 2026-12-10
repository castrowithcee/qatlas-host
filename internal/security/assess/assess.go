// Package assess is the security assessment of the host: findings by urgency, each with a sentence on why it
// matters and, where qhost can fix it, the action of the host changes that does, and a score from the open findings.
// It only reads, never runs a fix: the fix is a proposal that a person applies with 'sudo qhost host apply'.
// Everything it reads from the system goes through Env, so tests run from test data.
//
// A check that needs root and runs without it says so ("needs-root") instead of reporting a finding or none. A
// check whose subject is not there on this host, such as a package manager qhost does not know, says "not-set-up".
// A new check is one more function of the form of check in checks and its line in checks.
package assess

import (
	"context"
	"io/fs"
	"slices"
	"sort"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/hostsecurity"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// RootHint is what a report without root says about running it with root.
const RootHint = "run 'sudo qhost security assess' to check what only root can read"

// Urgency says how soon a finding needs attention.
type Urgency string

// The urgencies, most urgent first.
const (
	Critical  Urgency = "critical"
	Important Urgency = "important"
	Note      Urgency = "note"
)

// Weights of the score. A finding takes its weight off 100, down to 0. Critical findings weigh more than three
// important ones, so that two of them already put the host below 50 and a pile of notes cannot hide a critical
// finding; a note weighs little because it asks for a look, not for a fix.
const (
	weightCritical  = 25
	weightImportant = 8
	weightNote      = 2
)

func (u Urgency) rank() int { return slices.Index([]Urgency{Critical, Important, Note}, u) }

// Fix is the action of the host changes that fixes a finding, as 'qhost host apply' takes it. Input names one
// more argument that only a person can give, appended to Args: "reason" is the reason a port is open.
type Fix struct {
	Action string   `json:"action"`
	Args   []string `json:"args"`
	Input  string   `json:"input,omitempty"`
}

// Finding is one thing the assessment found. ID is stable: the same fact has the same ID on every run, which is
// what an accepted finding is kept by.
type Finding struct {
	ID       string    `json:"id"`
	Check    string    `json:"check"`
	Subject  string    `json:"subject"`
	Urgency  Urgency   `json:"urgency"`
	Why      string    `json:"why"`
	Fix      *Fix      `json:"fix,omitempty"`
	Accepted *Accepted `json:"accepted,omitempty"`
}

// Accepted is the acceptance of a finding: why, and when.
type Accepted struct {
	Reason string    `json:"reason"`
	Time   time.Time `json:"time"`
}

// State is what a check could say.
type State string

// The states of a check. StateFindings holds when it found something, open or accepted.
const (
	StateOK          State = "ok"
	StateFindings    State = "findings"
	StateNeedsRoot   State = "needs-root"
	StateNotSetUp    State = "not-set-up"
	StateUnavailable State = "unavailable"
)

// Check is the outcome of one check. Note says why a check is not ok or checked in the full sense.
type Check struct {
	ID    string `json:"id"`
	State State  `json:"state"`
	Note  string `json:"note,omitempty"`
}

// Counts are the open findings by urgency.
type Counts struct {
	Critical  int `json:"critical"`
	Important int `json:"important"`
	Note      int `json:"note"`
}

// Report is the assessment. Findings are the open ones, most urgent first, Accepted the accepted ones that were
// found again and Unmatched the acceptances no finding matched, for example because the cause is gone or its
// check could not run. Score is 100 for no open finding and is meaningful only together with Findings and Checks:
// a check that needs root adds nothing to it. CheckedWithRoot and CheckedAt say how and when it was made.
type Report struct {
	CheckedAt       time.Time               `json:"checked_at"`
	CheckedWithRoot bool                    `json:"checked_with_root"`
	Score           int                     `json:"score"`
	Open            Counts                  `json:"open"`
	Findings        []Finding               `json:"findings"`
	Accepted        []Finding               `json:"accepted"`
	Unmatched       []hostsecurity.Accepted `json:"unmatched"`
	Checks          []Check                 `json:"checks"`
	Notes           []string                `json:"notes"`
}

// Env is everything the assessment reads from outside.
type Env struct {
	// Host reads files, runs programs without root and says whether the process has root.
	Host hostfirewall.Env
	// Pkg reads the package manager.
	Pkg pkgmgr.Env
	// Firewall returns the report of the firewall, with the containers the caller could ask for.
	Firewall func(ctx context.Context) firewall.Report
	// Users lists the local users.
	Users func() ([]hostadmin.User, error)
	// Bans counts the addresses the ban tools block now; nil leaves the count out. Only the host service can read
	// them, so a caller that has no way to ask it leaves this nil.
	Bans func(ctx context.Context) (int, error)
	Now  func() time.Time
}

// SystemEnv reads the real host, with the firewall report read by fw.
func SystemEnv(fw func(ctx context.Context) firewall.Report) Env {
	h := hostfirewall.SystemEnv()
	return Env{Host: h, Pkg: pkgmgr.SystemEnv(), Firewall: fw, Now: time.Now,
		Users: func() ([]hostadmin.User, error) { return hostadmin.NewHost(h.Root()).Users() }}
}

func (e Env) fsys() fs.FS { return e.Host.FS }

// result is what one check returns.
type result struct {
	Check
	Findings []Finding
}

func ok(id string) result { return result{Check: Check{ID: id, State: StateOK}} }
func needsRoot(id, what string) result {
	return result{Check: Check{ID: id, State: StateNeedsRoot, Note: what}}
}
func notSetUp(id, note string) result {
	return result{Check: Check{ID: id, State: StateNotSetUp, Note: note}}
}
func unavailable(id, note string) result {
	return result{Check: Check{ID: id, State: StateUnavailable, Note: note}}
}
func found(id string, f ...Finding) result {
	if len(f) == 0 {
		return ok(id)
	}
	for i := range f {
		f[i].Check = id
	}
	return result{Check: Check{ID: id, State: StateFindings}, Findings: f}
}

// Run makes the assessment. Nothing it reads changes the host.
func Run(ctx context.Context, env Env) Report {
	now := env.Now
	if now == nil {
		now = time.Now
	}
	r := Report{CheckedAt: now().UTC().Truncate(time.Second), CheckedWithRoot: env.Host.Root(),
		Findings: []Finding{}, Accepted: []Finding{}, Unmatched: []hostsecurity.Accepted{}, Checks: []Check{}, Notes: []string{}}
	var all []Finding
	for _, res := range runChecks(ctx, env) {
		r.Checks = append(r.Checks, res.Check)
		all = append(all, res.Findings...)
	}
	accepted, _, err := hostsecurity.Read(env.fsys())
	if err != nil {
		r.Notes = append(r.Notes, "the accepted findings could not be read, so none counts as accepted: "+err.Error())
	}
	for _, f := range all {
		if i := slices.IndexFunc(accepted, func(a hostsecurity.Accepted) bool { return a.ID == f.ID }); i >= 0 {
			f.Accepted = &Accepted{Reason: accepted[i].Reason, Time: accepted[i].Time}
			r.Accepted = append(r.Accepted, f)
			accepted = slices.Delete(accepted, i, i+1)
			continue
		}
		r.Findings = append(r.Findings, f)
	}
	r.Unmatched = append(r.Unmatched, accepted...)
	sortFindings(r.Findings)
	sortFindings(r.Accepted)
	r.Open, r.Score = score(r.Findings)
	if !r.CheckedWithRoot && slices.ContainsFunc(r.Checks, func(c Check) bool { return c.State == StateNeedsRoot }) {
		r.Notes = append(r.Notes, RootHint)
	}
	return r
}

func sortFindings(f []Finding) {
	sort.SliceStable(f, func(i, j int) bool {
		if a, b := f[i].Urgency.rank(), f[j].Urgency.rank(); a != b {
			return a < b
		}
		return f[i].ID < f[j].ID
	})
}

func score(open []Finding) (Counts, int) {
	var c Counts
	s := 100
	for _, f := range open {
		switch f.Urgency {
		case Critical:
			c.Critical++
			s -= weightCritical
		case Important:
			c.Important++
			s -= weightImportant
		default:
			c.Note++
			s -= weightNote
		}
	}
	return c, max(s, 0)
}
