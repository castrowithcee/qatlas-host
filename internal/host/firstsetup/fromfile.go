package firstsetup

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// EntryStatus is what the setup does with one entry of a setup file.
type EntryStatus string

const (
	// EntryRuns: the entry fits and the setup runs it, now or after the next login.
	EntryRuns EntryStatus = "runs"
	// EntryDone: the entry fits and the host already shows it.
	EntryDone EntryStatus = "done"
	// EntryNoFit: the entry does not fit the format or this host; Reason says why, without a value of the file.
	EntryNoFit EntryStatus = "does-not-fit"
	// EntryElsewhere: the entry is not part of the first setup; Way says where to do it in qhost.
	EntryElsewhere EntryStatus = "not-in-setup"
	// EntrySkipped: the entry asks for nothing the setup would do, for example automatic updates turned off.
	EntrySkipped EntryStatus = "skipped"
)

// EntryResult is the result for one top-level entry of the file.
type EntryResult struct {
	Name   string
	Status EntryStatus
	// Reason is short English text. It names no value of the file except the user name and a port.
	Reason string
	// Way is where to catch up what the entry asks for and the setup does not do.
	Way string
}

// OpenPoint is something the file does not settle: a step it does not cover or that does not fit, or an entry that
// is not part of the setup. Step is empty for an entry that is no step.
type OpenPoint struct {
	Step   Step
	Entry  string
	Reason string
	Way    string
}

// Wait says what the caller has to wait for before it plans again: the actions behind it are not listed yet.
type Wait string

const (
	WaitNone Wait = ""
	// WaitPortLogin: ssh.port runs last; continue with a new reading once a login on the new port confirmed it.
	WaitPortLogin Wait = "port-login"
	// WaitFirewall: firewall.enable runs last; continue once the firewall is confirmed or its time ran out.
	WaitFirewall Wait = "firewall-confirmation"
)

// FileInput is what comes from outside the file.
type FileInput struct {
	// SuggestPort is the random port for ssh.port "random"; 0 means there is none, and the entry does not fit.
	SuggestPort int
	// Password is used for a new administrator when the file has none: the person typed it or asked for a random one.
	Password []byte
	// Days, Start and Zone are the place of the updates in the schedule, as AutoAction takes them. No days means the
	// schedule cannot be read, and the updates stay open.
	Days  []string
	Start int
	Zone  string
	// OpenPorts are the firewall rules that already exist, as "443/tcp"; they are not opened again.
	OpenPorts []string
	// NoPortList says firewall.open refuses on this host: the folder of the deploy service, where it keeps the list of
	// open ports, is missing. The ports of the file then stay open.
	NoPortList bool
	// Refusal says why the plan of an action is refused on this host, "" when it is not; nil asks nobody. A refused recipe
	// stays open, and the rest of the file runs.
	Refusal func(id string, args []string) string
	// KnownAreas are the purpose areas of this version.
	KnownAreas []string
}

// FilePlan is the result of reading a setup file against the state of the host.
type FilePlan struct {
	// Entries has one result for each entry of the file, in the order of the check.
	Entries []EntryResult
	// Actions are the root actions in the order of the setup: the required steps, then the optional ones. The
	// restrictions FromAdmin and FromPort are those of State.Plan. After Wait, nothing more is listed.
	Actions []Action
	Wait    Wait
	// NeedPassword says a new administrator has no password yet: the file has none and FileInput.Password is
	// empty. No action is listed then; ask the person or use RandomPassword and plan again.
	NeedPassword bool
	// HasPassword says the file carries a password, so the caller can point out that it stands in the local file.
	HasPassword bool
	// Areas are the wanted switches of the purpose areas, nil when the file does not set them now. Writing them
	// is not a root action; the caller does it after the actions.
	Areas map[string]bool
	// Open lists what the file leaves open.
	Open []OpenPoint
}

// FromFile reads the text of a setup file against the state of the host and says what the setup does with each
// entry, which actions it runs and what stays open. It reads nothing, changes nothing and keeps nothing of the
// file: call it again from each new session with a freshly read State. An error means the file as a whole cannot
// be read (see profile.ErrFormat); the text has no value of the file.
func (s State) FromFile(data []byte, in FileInput) (FilePlan, error) {
	rep, vals, err := profile.Parse(data, profile.Options{Setup: true, KnownRecipes: true})
	if err != nil {
		return FilePlan{}, err
	}
	b := &fileBuilder{s: s, in: in, v: vals, covered: map[Step]bool{},
		declared: map[string][]Step{}, results: map[string]EntryResult{}, reasons: map[Step]string{}}
	b.run(rep)
	return b.plan, nil
}

// fileBuilder collects the plan while the entries are read in the order of the setup.
type fileBuilder struct {
	s       State
	in      FileInput
	v       profile.Values
	plan    FilePlan
	acts    []Action
	covered map[Step]bool // steps the file settles, so they are no open point
	// declared are the steps an entry asks for; results hold the entries decided on their own.
	declared map[string][]Step
	results  map[string]EntryResult
	adminOK  bool
	wanted   int // the port to move to; 0 leaves it
	reasons  map[Step]string
}

func (b *fileBuilder) run(rep profile.Report) {
	for _, e := range rep.Entries {
		if e.Status == profile.StatusInvalid {
			b.set(EntryResult{Name: e.Name, Status: EntryNoFit, Reason: e.Message})
		}
	}
	b.admin()
	b.ssh()
	b.port()
	b.firewall()
	b.updates()
	b.recipes()
	b.firewallPorts()
	b.areas()
	b.cut()
	b.openSteps()
	b.openEntries()
	for _, e := range rep.Entries {
		if !slices.ContainsFunc(b.plan.Entries, func(x EntryResult) bool { return x.Name == e.Name }) {
			b.plan.Entries = append(b.plan.Entries, b.result(e.Name))
		}
	}
}

// set records the result of an entry that is decided on its own; the first result of a name stands.
func (b *fileBuilder) set(r EntryResult) {
	if _, ok := b.results[r.Name]; !ok {
		b.results[r.Name] = r
	}
}

// declare says the entry asks for these steps and so settles them.
func (b *fileBuilder) declare(entry string, steps ...Step) {
	b.declared[entry] = append(b.declared[entry], steps...)
	for _, st := range steps {
		b.covered[st] = true
	}
}
