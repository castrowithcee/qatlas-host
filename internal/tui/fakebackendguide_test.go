package tui

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

const guideSnapshot = "89abcdef"

// guideEntries are invented entries of the steps.
var guideEntries = map[guided.ID][]hostrestore.Entry{
	guided.StepPackages: {
		{ID: "source:demo.list", Kind: hostrestore.KindSource, Name: "demo.list", Detail: "repo.example.org", State: hostrestore.New, Selected: true},
		{ID: "package:htop", Kind: hostrestore.KindPackage, Name: "htop", State: hostrestore.New, Selected: true},
		{ID: "package:restic", Kind: hostrestore.KindPackage, Name: "restic", State: hostrestore.Present, Reason: "this server has it already"},
		{ID: "package:linux-image-demo", Kind: hostrestore.KindPackage, Name: "linux-image-demo", State: hostrestore.Unusable,
			Reason: "kernel, drivers, boot loader and packages of the provider belong to this server"},
	},
	guided.StepServices: {
		{ID: "/etc/cron.d/demo", Kind: hostchange.ServiceGroupCron, Name: "/etc/cron.d/demo", State: hostrestore.New, Selected: true},
		{ID: "/etc/hostname", Kind: hostchange.ServiceGroupHostname, Name: "/etc/hostname", State: hostrestore.New,
			Reason: "left out by default: add it with --add /etc/hostname; applies from the next start of the server and the next login"},
	},
	guided.StepQhost: {
		{ID: hostchange.RestoreQhostState, Kind: hostchange.RestoreKindState, Name: hostchange.RestoreQhostState, State: hostrestore.New, Selected: true},
		{ID: hostchange.RestoreQhostVault, Kind: hostchange.RestoreKindVault, Name: hostchange.RestoreQhostVault, State: hostrestore.New, Selected: true,
			Reason: "needs its passphrase or its recovery key, asked for without echo"},
	},
	guided.StepStacks: {
		{ID: hostchange.RestoreStackID("system", "shop"), Kind: hostrestore.KindStack, Name: "shop", State: hostrestore.New, Selected: true,
			Reason: "is stopped here; its data comes from the snapshot, then it starts"},
		{ID: hostchange.RestoreStackID("system", "blog"), Kind: hostrestore.KindStack, Name: "blog", State: hostrestore.New,
			Reason: "left out by default: add it with --add stack:system/blog; runs here already: restoring it REPLACES its data"},
	},
	guided.StepFirewall: {
		{ID: "443/tcp", Kind: hostchange.RestoreGroupOpening, Name: "web of the demo shop", State: hostrestore.New, Selected: true, Reason: "open on the old server"},
		{ID: "80/tcp", Kind: hostchange.RestoreGroupOpening, Name: "80/tcp", State: hostrestore.Present},
	},
	guided.StepSSH: {{ID: hostchange.RestoreSSHKeys, Kind: "SSH keys of the server", Name: "SSH keys of the server", State: hostrestore.New, Selected: true,
		Reason: "take them over only when the old server is off for good and no attacker ever had access to it"}},
}

func guideEntryReport(entries []hostrestore.Entry) string {
	b, _ := json.Marshal(hostrestore.EntryRows(entries))
	return string(b)
}

// memoryJournal is the journal of the changes of a guideHost.
type memoryJournal map[string]hostchange.Entry

func (j memoryJournal) Get(id string) (hostchange.Entry, error) {
	if e, ok := j[id]; ok {
		return e, nil
	}
	return hostchange.Entry{}, hostchange.ErrNoEntry
}

func (j memoryJournal) List() ([]hostchange.Entry, error) {
	var out []hostchange.Entry
	for _, e := range j {
		out = append(out, e)
	}
	return out, nil
}

// guideHost is the root behind the page: it keeps the progress as the commands do, in a folder of the test, and
// answers their entries and results. Nothing on the machine changes.
type guideHost struct {
	fakeRoot
	t       *testing.T
	g       guided.Guide
	journal memoryJournal
	targets []string
	now     time.Time
	// fails is the failure of a run by its step; it is noted like that of a real one. dies says that the run is cut off.
	fails map[guided.ID]string
	dies  bool
	runs  int
	// secrets are what the runs got on standard input.
	secrets []string
}

func newGuideHost(t *testing.T) *guideHost {
	t.Helper()
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	h := &guideHost{t: t, journal: memoryJournal{}, targets: []string{"disk"}, now: regularNow, fails: map[guided.ID]string{}}
	h.g = guided.Guide{Dir: filepath.Join(root, "restore-host"), MachineID: "demo", BootID: "one", Now: func() time.Time { return h.now },
		Journal: func() (guided.Journal, error) { return h.journal, nil }, Targets: func() ([]string, error) { return h.targets, nil },
		BackupOn: func() (bool, error) { return false, nil }}
	h.reports = h.answer
	return h
}

// fail ends the command as qhost does: a line on standard error and an exit code.
func (h *guideHost) fail(code, message string) string {
	h.stderr, h.runErr = "qhost: "+code+": "+message+"\n", errors.New("exit status 1")
	return ""
}

// answer runs a command of the interface.
func (h *guideHost) answer(argv []string) string {
	h.stderr, h.runErr = "", nil
	args := argv[slices.Index(argv, "qhost-fake")+1:]
	switch {
	case args[0] == "host" && args[1] == "confirm":
		e := h.journal[args[2]]
		e.RevertAt = time.Time{}
		h.journal[args[2]] = e
		return "{}"
	case args[0] == "host" && args[1] == "apply":
		return appliedReport(hostchange.ActionBackupAttachTarget)
	case args[0] != "backup":
		return "{}"
	case args[1] == "restore-host":
		return h.progress(args[2:])
	case args[1] == "compare":
		return compareReport
	case args[1] == "target" && args[2] == "snapshots":
		return sharedSnapshotsReport
	}
	i := slices.IndexFunc(guided.Steps, func(s guided.Step) bool { return s.Command != "" && s.Command == args[1] })
	if i < 0 {
		return "{}"
	}
	return h.step(guided.Steps[i], args)
}

func (h *guideHost) progress(args []string) string {
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--output" || a == "json" || a == "--confirm" })
	var err error
	if len(args) > 0 {
		var plan hostrestore.Selection
		var ids []guided.ID
		for _, a := range args[1:] {
			if skip, ok := strings.CutPrefix(a, "--skip="); ok {
				plan.Skip = append(plan.Skip, skip)
			} else if add, ok := strings.CutPrefix(a, "--add="); ok {
				plan.Add = append(plan.Add, add)
			} else {
				ids = append(ids, guided.ID(a))
			}
		}
		switch args[0] {
		case "start":
			err = h.g.Start(args[1], args[2])
		case "skip":
			err = h.g.Skip(ids...)
		case "done":
			if err = h.g.Finish(ids...); ids[0] == guided.StepCompare {
				err = h.g.Compared(plan)
			}
		case "discard":
			if err = h.g.Discard(); err == nil {
				return `{"discarded":true}`
			}
		}
	}
	if err != nil {
		return h.fail("runtime", err.Error())
	}
	v, err := h.g.Read()
	if errors.Is(err, guided.ErrUnusable) {
		return h.fail("config-invalid", err.Error())
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// step lists the entries of a step or runs it.
func (h *guideHost) step(s guided.Step, args []string) string {
	if slices.Contains(args, "--list") {
		return guideEntryReport(guideEntries[s.ID])
	}
	var choice hostrestore.Selection
	for _, a := range args {
		if skip, ok := strings.CutPrefix(a, "--skip="); ok {
			choice.Skip = append(choice.Skip, skip)
		} else if add, ok := strings.CutPrefix(a, "--add="); ok {
			choice.Add = append(choice.Add, add)
		}
	}
	entries, err := choice.Apply(guideEntries[s.ID])
	if err != nil {
		h.t.Errorf("the choice of %s: %v", s.ID, err)
	}
	run, err := h.g.Begin(s.Action, args[2], args[3], choice)
	if err != nil {
		h.t.Fatal(err)
	}
	if h.dies {
		// The kernel frees the lock of a process that died.
		if err := os.Remove(filepath.Join(h.g.Dir, "run.lock")); err != nil {
			h.t.Fatal(err)
		}
		h.runErr = errors.New("signal: killed")
		return ""
	}
	if why := h.fails[s.ID]; why != "" {
		_ = run.Fail(why)
		return h.fail("runtime", why)
	}
	var out []hostchange.RestoreOutcome
	for _, id := range hostrestore.Chosen(entries) {
		out = append(out, hostchange.RestoreOutcome{ID: id, Status: hostchange.RestoreApplied})
	}
	e := hostchange.Entry{}
	h.runs++
	if len(out) > 0 {
		e = hostchange.Entry{ID: h.now.Format("20060102T150405.000000Z") + "-00000" + strconv.Itoa(h.runs), Time: h.now, Action: s.Action,
			Args: append([]string{args[2], args[3]}, hostrestore.Chosen(entries)...), Result: hostchange.ResultApplied}
		if s.Deadline {
			e.RevertAt = h.now.Add(10 * time.Minute)
		}
		h.journal[e.ID] = e
	}
	results := hostrestore.Results(entries, out)
	if err := run.Finish(e, entries, results); err != nil {
		h.t.Fatal(err)
	}
	b, _ := json.Marshal(hostrestore.ResultRows(results))
	return string(b)
}

// hook is the root hook of the model; it keeps the secrets the commands get.
func (h *guideHost) hook() hostRoot {
	hook := h.fakeRoot.hook()
	bg := hook.bg
	hook.bg = func(cmd *exec.Cmd) error {
		err := bg(cmd)
		if n := len(h.stdins); n > 0 && len(h.stdins[n-1]) > 0 {
			h.secrets = append(h.secrets, string(h.stdins[n-1]))
		}
		return err
	}
	return hook
}

// login starts the interface anew, as a person without root in a new login, on the page of the restore.
func (h *guideHost) login(lang i18n.Lang, width, rows int) *Model {
	h.t.Helper()
	m, _ := backupModel(h.t, lang, width, rows, testBackupTargets(h.t), placeholderBackupKey)
	fixTimers(h.t, m)
	m.root = h.hook()
	m.loc, m.now = time.UTC, func() time.Time { return h.now }
	send(m, "tab:backups/whole", "down", "enter")
	if !m.bk.guide.read && !m.bk.guide.unusable {
		h.t.Fatalf("the progress was not read:\n%s", m.render())
	}
	return m
}

// guideReport is the answer of the progress with the states given; every other step is open.
func guideReport(steps ...guided.StepView) string {
	v := guided.View{Target: "disk", Snapshot: guideSnapshot, Next: guided.StepCompare}
	for _, s := range guided.Steps {
		x := guided.StepView{ID: s.ID, Title: s.Title, State: guided.Open}
		if s.ID == guided.StepTarget || s.ID == guided.StepSnapshot {
			x.State = guided.Done
		}
		for _, given := range steps {
			if given.ID == s.ID {
				x = given
				x.Title = s.Title
			}
		}
		for _, id := range s.After {
			if before, _ := v.Step(id); before.State != guided.Done {
				x.Before = append(x.Before, id)
			}
		}
		v.Steps = append(v.Steps, x)
		if x.State == guided.Waiting {
			v.Next = s.ID
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// guideUnstarted is the answer before a snapshot is chosen, with a target connected.
func guideUnstarted() string {
	v := guided.View{Next: guided.StepSnapshot}
	for _, s := range guided.Steps {
		state := guided.Open
		if s.ID == guided.StepTarget {
			state = guided.Done
		}
		v.Steps = append(v.Steps, guided.StepView{ID: s.ID, Title: s.Title, State: state})
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// staticGuide answers every command of the restore from what it is given and keeps nothing.
func staticGuide(report string) func(argv []string) string {
	return func(argv []string) string {
		for _, s := range guided.Steps {
			if s.Command != "" && slices.Contains(argv, s.Command) && slices.Contains(argv, "--list") {
				return guideEntryReport(guideEntries[s.ID])
			}
		}
		switch {
		case slices.Contains(argv, "snapshots"):
			return sharedSnapshotsReport
		case slices.Contains(argv, "compare") && !slices.Contains(argv, "restore-host"):
			return compareReport
		}
		return report
	}
}
