package guided

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

const (
	target   = "disk"
	snapshot = "0123abcd"
)

// world is a server with a journal of its own and one connected target.
type world struct {
	t       *testing.T
	g       Guide
	journal *hostchange.Journal
	now     time.Time
	backup  bool
	targets []string
	entries int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := filepath.Join(t.TempDir(), "qhost-host")
	j, err := hostchange.OpenJournal(filepath.Join(root, "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, journal: j, now: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), targets: []string{target}}
	w.g = Guide{Dir: filepath.Join(root, "restore-host"), Marker: filepath.Join(filepath.Dir(root), "restore-pending"), MachineID: "machine-a", BootID: "boot-1",
		Now:      func() time.Time { w.now = w.now.Add(time.Second); return w.now },
		Journal:  func() (Journal, error) { return j, nil },
		Targets:  func() ([]string, error) { return w.targets, nil },
		BackupOn: func() (bool, error) { return w.backup, nil }}
	return w
}

func started(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.must(w.g.Start(target, snapshot))
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) view() View {
	w.t.Helper()
	v, err := w.g.Read()
	w.must(err)
	return v
}

// want checks the state and the cause of a step and answers it.
func (w *world) want(id ID, state State, cause Cause) StepView {
	w.t.Helper()
	s, _ := w.view().Step(id)
	if s.State != state || s.Cause != cause {
		w.t.Fatalf("%s is %s (%s), want %s (%s): %+v", id, s.State, s.Cause, state, cause, s)
	}
	return s
}

func (w *world) begin(id ID, choice hostrestore.Selection) *Run {
	w.t.Helper()
	s, _ := Lookup(id)
	r, err := w.g.Begin(s.Action, target, snapshot, choice)
	w.must(err)
	if r == nil {
		w.t.Fatalf("%s is not recorded", id)
	}
	return r
}

// die ends a run as the death of its process does: the kernel frees the lock and nobody writes a word.
func (r *Run) die() { r.free() }

// stands writes a change of a step into the journal; after is its deadline, 0 for none.
func (w *world) stands(id ID, after time.Duration) hostchange.Entry {
	w.t.Helper()
	s, _ := Lookup(id)
	w.entries++
	at := w.g.Now()
	e := hostchange.Entry{ID: at.Format("20060102T150405.000000Z") + "-00000" + string(rune('0'+w.entries)), Time: at, Action: s.Action,
		Args: []string{target, snapshot, "one"}, Result: hostchange.ResultApplied}
	if after > 0 {
		e.RevertAt = at.Add(after)
	}
	w.must(w.journal.Write(e))
	return e
}

func (w *world) finish(r *Run, e hostchange.Entry) {
	w.t.Helper()
	entries := []hostrestore.Entry{{ID: "one", State: hostrestore.New, Selected: true}}
	w.must(r.Finish(e, entries, []hostrestore.Result{{ID: "one", Status: hostchange.RestoreApplied}}))
}

func (w *world) do(id ID) {
	w.t.Helper()
	w.finish(w.begin(id, hostrestore.Selection{}), w.stands(id, 0))
}

func TestTheStepsLeadInTheirOrderAndAreNeverLocked(t *testing.T) {
	w := newWorld(t)
	w.targets = nil
	next := func(want ID) {
		t.Helper()
		if v := w.view(); v.Next != want {
			t.Errorf("next is %s, want %s", v.Next, want)
		}
	}
	next(StepTarget)
	if err := w.g.Skip(StepPackages); !errors.Is(err, ErrNotStarted) {
		t.Errorf("skip before the start: %v", err)
	}
	var arg *hostchange.ArgumentError
	if err := w.g.Start("other", snapshot); !errors.As(err, &arg) {
		t.Errorf("an unknown target: %v", err)
	}
	w.targets = []string{target}
	next(StepSnapshot)
	w.must(w.g.Start(target, snapshot))
	w.must(w.g.Start(target, snapshot+"ef01"))
	if err := w.g.Start(target, "ffff0000"); !errors.Is(err, ErrOtherSnapshot) {
		t.Errorf("another snapshot: %v", err)
	}
	next(StepCompare)
	w.must(w.g.Finish(StepCompare, StepOldOff))
	// A later step runs although the ones before it are open, and those are named.
	w.do(StepData)
	if s := w.want(StepData, Done, ""); !slices.Equal(s.Before, []ID{StepAccounts}) || s.Counts.Applied != 1 {
		t.Errorf("%+v", s)
	}
	next(StepPackages)
	if s := w.want(StepPackages, Open, ""); s.Commands[0] != "sudo qhost backup restore-packages disk 0123abcd" {
		t.Errorf("%q", s.Commands)
	}
	if err := w.g.Finish(StepPackages); !errors.As(err, &arg) {
		t.Errorf("a step with a command is marked by hand: %v", err)
	}
	if err := w.g.Skip(StepTarget); !errors.As(err, &arg) {
		t.Errorf("the target is skipped: %v", err)
	}
}

func TestAStepBuildsOnEarlierOnesOnly(t *testing.T) {
	earlier := map[ID]bool{}
	for _, s := range Steps {
		for _, id := range s.After {
			if !earlier[id] {
				t.Errorf("%s builds on %s, which does not come before it", s.ID, id)
			}
		}
		earlier[s.ID] = true
	}
}

func TestEveryPartOfThePlanThatComesBackHasAStep(t *testing.T) {
	old := hostdescription.Description{}
	old.Software.Engines = make([]hostdescription.Engine, 1)
	old.Needs.Stacks = []hostdescription.StackLoad{{Engine: "system", Stack: "demo"}}
	for _, in := range []backupcompare.Input{{}, {Old: &old}} {
		for _, p := range backupcompare.Compare(in).Plan {
			comes := p.Action == backupcompare.ActionTake || p.Action == backupcompare.ActionMerge || p.ID == "hostname"
			if _, ok := StepOf(p.ID); comes && !ok {
				t.Errorf("no step brings back %s", p.ID)
			}
		}
	}
}

func TestAStepIsSkippedAndDoneLater(t *testing.T) {
	w := started(t)
	w.must(w.g.Skip(StepCompare, StepOldOff, StepPackages))
	if v := w.view(); v.Next != StepRecipes {
		t.Errorf("next is %s", v.Next)
	}
	w.want(StepPackages, Skipped, "")
	w.do(StepPackages)
	w.want(StepPackages, Done, "")
	w.must(w.g.Skip(StepPackages))
	w.want(StepPackages, Done, "")
	w.must(w.g.Finish(StepCompare))
	w.want(StepCompare, Done, "")
}

func TestAFailureHoldsOnlyItsStep(t *testing.T) {
	w := started(t)
	w.must(w.g.Skip(StepCompare, StepOldOff))
	w.do(StepPackages)
	w.must(w.begin(StepRecipes, hostrestore.Selection{Skip: []string{"recipe:demo"}}).Fail("the package\nmanager stopped"))
	if v := w.view(); v.Next != StepAccounts {
		t.Errorf("next is %s", v.Next)
	}
	if s := w.want(StepRecipes, Failed, ""); s.Error != "the package manager stopped" ||
		s.Commands[0] != "sudo qhost backup restore-recipes disk 0123abcd --skip=recipe:demo" {
		t.Errorf("%+v", s)
	}
	// Once nothing is open, the failed step is what is left.
	for _, s := range Steps[6:] {
		w.must(w.g.Skip(s.ID))
	}
	if v := w.view(); v.Next != StepRecipes {
		t.Errorf("next is %s", v.Next)
	}
	w.do(StepRecipes)
	if v := w.view(); v.Next != "" {
		t.Errorf("next is %s", v.Next)
	}
}

func TestTheRestoreGoesOnAfterAnAbortInEveryState(t *testing.T) {
	w := started(t)
	w.must(w.g.Skip(StepCompare, StepOldOff))
	w.do(StepPackages)
	w.must(w.begin(StepRecipes, hostrestore.Selection{}).Fail("no"))
	run := w.begin(StepAccounts, hostrestore.Selection{Add: []string{"keys:demo"}})
	if v := w.view(); v.Next != "" {
		t.Errorf("a step runs and next is %s", v.Next)
	}
	w.want(StepAccounts, Running, "")
	var arg *hostchange.ArgumentError
	if err := w.g.Discard(); !errors.As(err, &arg) {
		t.Errorf("discard while a step runs: %v", err)
	}
	if err := w.g.Skip(StepAccounts); !errors.As(err, &arg) {
		t.Errorf("skip of the running step: %v", err)
	}
	run.die()

	// A new process on the restarted server reads the same.
	w.g.BootID = "boot-2"
	s := w.want(StepAccounts, Open, Interrupted)
	if v := w.view(); v.Next != StepAccounts || !slices.Equal(s.Choice.Add, []string{"keys:demo"}) || s.Counts.Applied != 0 {
		t.Errorf("next is %s, step %+v", v.Next, s)
	}
	w.want(StepPackages, Done, "")
	w.want(StepRecipes, Failed, "")
	w.want(StepCompare, Skipped, "")
	w.want(StepData, Open, "")
	// It stays cut off when the file is written again, and a second run ends it.
	w.must(w.g.Skip(StepData))
	w.want(StepAccounts, Open, Interrupted)
	w.do(StepAccounts)
	w.want(StepAccounts, Done, "")
}

func TestAChangeWithADeadlineFollowsTheJournal(t *testing.T) {
	for name, c := range map[string]struct {
		change func(e *hostchange.Entry)
		state  State
		cause  Cause
	}{
		"open":      {func(*hostchange.Entry) {}, Waiting, ""},
		"confirmed": {func(e *hostchange.Entry) { e.ConfirmedAt = e.Time }, Done, ""},
		"ended":     {func(e *hostchange.Entry) { e.RevertEndedAt = e.Time }, Done, ""},
		"taken back": {func(e *hostchange.Entry) {
			e.Result, e.UndoneBy = hostchange.ResultUndone, "20300102T030405.000000Z-ffffff"
		}, Failed, TakenBack},
		"overdue": {func(e *hostchange.Entry) { e.RevertAt = e.Time.Add(time.Second) }, Waiting, Overdue},
	} {
		// The process ends normally, or dies after the change stood and before it was noted.
		for _, dies := range []bool{false, true} {
			w := started(t)
			run := w.begin(StepFirewall, hostrestore.Selection{})
			e := w.stands(StepFirewall, 10*time.Minute)
			if dies {
				run.die()
			} else {
				w.finish(run, e)
			}
			if s := w.want(StepFirewall, Waiting, ""); s.Entry != e.ID || !s.RevertAt.Equal(e.RevertAt) ||
				s.Commands[0] != "sudo qhost host confirm "+e.ID || w.view().Next != StepFirewall {
				t.Errorf("%s: %+v", name, s)
			}
			c.change(&e)
			w.must(w.journal.Write(e))
			w.now = w.now.Add(5 * time.Second)
			w.want(StepFirewall, c.state, c.cause)
			w.must(w.g.Skip(StepPackages))
			w.want(StepFirewall, c.state, c.cause)
		}
	}
}

// A change that did not finish waits for no confirmation; once taken back it shows as that.
func TestAChangeThatDidNotFinishIsInterrupted(t *testing.T) {
	w := started(t)
	run := w.begin(StepFirewall, hostrestore.Selection{})
	e := w.stands(StepFirewall, 10*time.Minute)
	e.Result = hostchange.ResultPending
	w.must(w.journal.Write(e))
	run.die()
	w.want(StepFirewall, Open, Unfinished)
	e.Result, e.UndoneBy = hostchange.ResultUndone, "20300102T030405.000000Z-ffffff"
	w.must(w.journal.Write(e))
	w.want(StepFirewall, Failed, TakenBack)
}

func TestAChangeThatWaitsIsNotForgottenByASecondRun(t *testing.T) {
	w := started(t)
	run := w.begin(StepSSH, hostrestore.Selection{})
	first := w.stands(StepSSH, 10*time.Minute)
	w.finish(run, first)

	// Nothing was left to do, a run that fails, a run that is cut off: the change waits on.
	w.finish(w.begin(StepSSH, hostrestore.Selection{}), hostchange.Entry{})
	w.want(StepSSH, Waiting, "")
	w.must(w.begin(StepSSH, hostrestore.Selection{}).Fail("no"))
	w.want(StepSSH, Waiting, "")
	w.begin(StepSSH, hostrestore.Selection{}).die()
	w.want(StepSSH, Waiting, "")
	first.ConfirmedAt = first.Time
	w.must(w.journal.Write(first))
	w.want(StepSSH, Open, Interrupted)

	w.finish(w.begin(StepSSH, hostrestore.Selection{}), w.stands(StepSSH, 10*time.Minute))
	w.want(StepSSH, Waiting, "")
	// The journal lost the change, so nobody knows how it ended.
	names, err := filepath.Glob(filepath.Join(filepath.Dir(w.g.Dir), "journal", "*.json"))
	w.must(err)
	for _, n := range names {
		w.must(os.Remove(n))
	}
	w.want(StepSSH, Open, Unknown)
}

func TestRestoreQhostAndABackupLeaveTheProgressAlone(t *testing.T) {
	for _, p := range backuprun.DefaultInclude {
		if ok, _ := filepath.Match(p, DefaultDir); ok || strings.HasPrefix(DefaultDir+"/", p+"/") {
			t.Errorf("a regular backup saves the progress with %s", p)
		}
	}
	for _, p := range []string{hostchange.RestoreQhostState, hostchange.RestoreQhostJournal, hostchange.RestoreStage, "/etc"} {
		if strings.HasPrefix(DefaultDir+"/", p+"/") {
			t.Errorf("a restore writes the progress with %s", p)
		}
	}
	w := started(t)
	w.targets = nil
	w.want(StepTarget, Open, TargetGone)
}

func TestTheHostItselfTellsAboutBackupAndRestart(t *testing.T) {
	w := started(t)
	w.want(StepBackup, Open, "")
	w.do(StepPackages)
	w.g.BootID = "boot-2"
	w.want(StepReboot, Open, "")
	w.backup = true
	w.want(StepBackup, Done, "")
	for _, s := range Steps[2:17] {
		w.must(w.g.Skip(s.ID))
	}
	w.want(StepReboot, Done, "")
	w.do(StepData)
	if v := w.view(); v.Next != StepReboot {
		t.Errorf("after another change next is %s", v.Next)
	}
}

func TestAProgressThatCannotBeUsedIsNamedKeptAndDiscarded(t *testing.T) {
	valid := `"host":"%HOST%","target":"disk","snapshot":"0123abcd","started":"2030-01-02T03:04:05Z","steps":{}`
	docs := map[string]string{
		"garbage": "{", "trailing": `{"format":1,` + valid + `} {}`, "field": `{"format":1,"more":1,` + valid + `}`,
		"other host":  `{"format":1,` + strings.Replace(valid, "%HOST%", "0011223344556677", 1) + `}`,
		"target":      `{"format":1,` + strings.Replace(valid, `"disk"`, `"../disk"`, 1) + `}`,
		"snapshot":    `{"format":1,` + strings.Replace(valid, "0123abcd", "-x", 1) + `}`,
		"step":        `{"format":1,` + strings.Replace(valid, `{}`, `{"later":{"state":"done"}}`, 1) + `}`,
		"state":       `{"format":1,` + strings.Replace(valid, `{}`, `{"data":{"state":"great"}}`, 1) + `}`,
		"waiting":     `{"format":1,` + strings.Replace(valid, `{}`, `{"ssh":{"state":"waiting"}}`, 1) + `}`,
		"entry":       `{"format":1,` + strings.Replace(valid, `{}`, `{"ssh":{"state":"waiting","entries":["../x"]}}`, 1) + `}`,
		"control":     `{"format":1,` + strings.Replace(valid, `{}`, `{"data":{"state":"failed","error":"\u001b[2J"}}`, 1) + `}`,
		"null record": `{"format":1,` + strings.Replace(valid, `{}`, `{"data":null}`, 1) + `}`,
	}
	for name, doc := range formatnumtest.Cases("format", progressFormat, valid) {
		docs[name] = doc
	}
	for name, doc := range docs {
		w := newWorld(t)
		doc = strings.Replace(doc, "%HOST%", w.g.store().host, 1)
		path := w.g.store().path()
		formatnumtest.Seed(t, path, doc)
		_, err := w.g.Read()
		if !errors.Is(err, ErrUnusable) || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := w.g.Begin(hostchange.ActionBackupRestoreData, target, snapshot, hostrestore.Selection{}); !errors.Is(err, ErrUnusable) {
			t.Errorf("%s: a step begins: %v", name, err)
		}
		if err := w.g.Start(target, snapshot); !errors.Is(err, ErrUnusable) {
			t.Errorf("%s: a start replaces it: %v", name, err)
		}
		formatnumtest.Unchanged(t, path, doc)
		w.must(w.g.Discard())
		w.must(w.g.Start(target, snapshot))
	}
	// The same document of this server is fine, and discarding nothing is no error.
	w := newWorld(t)
	w.must(w.g.Discard())
	formatnumtest.Seed(t, w.g.store().path(), `{"format":1,`+strings.Replace(valid, "%HOST%", w.g.store().host, 1)+`}`)
	w.view()
}

func TestOnlyRootCanChangeTheProgress(t *testing.T) {
	w := started(t)
	path := w.g.store().path()
	for p, want := range map[string]os.FileMode{path: 0o600, w.g.Dir: os.ModeDir | 0o700} {
		if fi, err := os.Lstat(p); err != nil || fi.Mode() != want {
			t.Errorf("%s: %v %v", p, fi.Mode(), err)
		}
	}
	for p, mode := range map[string]os.FileMode{path: 0o620, w.g.Dir: 0o770, filepath.Dir(w.g.Dir): 0o777} {
		fi, err := os.Lstat(p)
		w.must(err)
		w.must(os.Chmod(p, mode))
		if _, err := w.g.Read(); !errors.Is(err, ErrUnusable) {
			t.Errorf("%s with %o: %v", p, mode, err)
		}
		w.must(os.Chmod(p, fi.Mode().Perm()))
	}
	w.must(os.Rename(path, path+".moved"))
	w.must(os.Symlink(path+".moved", path))
	if _, err := w.g.Read(); !errors.Is(err, ErrUnusable) {
		t.Errorf("a link: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(w.g.Dir, ".progress-*")); len(left) != 0 {
		t.Errorf("left behind: %q", left)
	}
}

func TestTheProgressHoldsNoSecret(t *testing.T) {
	w := started(t)
	secret := "invented-" + strings.Repeat("s", 12)
	w.g.Scrub = func(s string) string { return strings.ReplaceAll(s, secret, "[redacted]") }
	login := "https://demo:" + secret[:9] + "x@" + "example.invalid/apt"
	w.must(w.begin(StepQhost, hostrestore.Selection{}).Fail("cannot open with " + secret + " at " + login))
	entries := []hostrestore.Entry{{ID: "a", State: hostrestore.New, Selected: true}, {ID: "b", State: hostrestore.New}}
	w.must(w.begin(StepPackages, hostrestore.Selection{}).Finish(w.stands(StepPackages, 0), entries, []hostrestore.Result{
		{ID: "a", Status: hostchange.RestoreSkipped, Reason: "no answer of " + login + "\x1b[2J" + secret}, {ID: "b", Status: hostchange.RestoreSkipped}}))
	data, err := os.ReadFile(w.g.store().path())
	w.must(err)
	for _, bad := range []string{secret, "demo:", "machine-a", "\x1b"} {
		if strings.Contains(string(data), bad) {
			t.Errorf("the file holds %q:\n%s", bad, data)
		}
	}
	if s := w.want(StepPackages, Done, ""); s.Counts != (Counts{Skipped: 2, Missed: 1}) || !s.Results[0].Chosen || s.Results[1].Chosen {
		t.Errorf("%+v", s)
	}
}

func TestALongResultKeepsWhatWasMissed(t *testing.T) {
	w := started(t)
	var entries []hostrestore.Entry
	var results []hostrestore.Result
	for i := range maxResults + 100 {
		id := "package:demo" + strings.Repeat("x", i)
		entries = append(entries, hostrestore.Entry{ID: id, State: hostrestore.New, Selected: true})
		results = append(results, hostrestore.Result{ID: id, Status: hostchange.RestoreApplied})
	}
	last := len(results) - 1
	results[last].Status = hostchange.RestoreSkipped
	w.must(w.begin(StepPackages, hostrestore.Selection{}).Finish(w.stands(StepPackages, 0), entries, results))
	s := w.want(StepPackages, Done, "")
	if len(s.Results) != maxResults || s.Results[0].ID != results[last].ID || s.Counts.Applied != last || s.Counts.Missed != 1 {
		t.Errorf("%d results, first %q, %+v", len(s.Results), s.Results[0].ID, s.Counts)
	}
}

func TestOnlyTheLedSnapshotIsRecorded(t *testing.T) {
	w := newWorld(t)
	begin := func(action, target, snapshot string) *Run {
		r, err := w.g.Begin(action, target, snapshot, hostrestore.Selection{})
		w.must(err)
		return r
	}
	if r := begin(hostchange.ActionBackupRestoreData, target, snapshot); r != nil {
		t.Error("recorded before the start")
	}
	if _, err := os.Lstat(w.g.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a step without a guided restore leaves a folder: %v", err)
	}
	w.must(w.g.Start(target, snapshot))
	if begin(hostchange.ActionBackupRestoreData, target, "ffff0000") != nil || begin(hostchange.ActionBackupRestoreData, "usb", snapshot) != nil ||
		begin(hostchange.ActionBackupRestoreFiles, target, snapshot) != nil {
		t.Error("another restore is recorded")
	}
	var none *Run
	w.must(none.Finish(hostchange.Entry{}, nil, nil))
	w.must(none.Fail("no"))
}

func TestTheMarkerStaysUntilNothingIsLeft(t *testing.T) {
	w := newWorld(t)
	marked := func(want bool) {
		t.Helper()
		fi, err := os.Lstat(w.g.Marker)
		if got := err == nil; got != want || got && (fi.Size() != 0 || fi.Mode() != 0o644) {
			t.Errorf("marker %v %v, want %v", fi, err, want)
		}
	}
	marked(false)
	w.must(w.g.Start(target, snapshot))
	marked(true)
	for _, s := range Steps[2:] {
		w.must(w.g.Skip(s.ID))
	}
	w.view()
	marked(false)
	w.do(StepData)
	marked(true)
	w.must(w.g.Discard())
	marked(false)
	for _, p := range backuprun.DefaultInclude {
		if ok, _ := filepath.Match(p, DefaultMarker); ok || strings.HasPrefix(DefaultMarker, p+"/") {
			t.Errorf("a regular backup saves the marker with %s", p)
		}
	}
	for _, p := range []string{hostchange.RestoreQhostState, hostchange.RestoreQhostJournal, hostchange.RestoreStage, "/etc"} {
		if strings.HasPrefix(DefaultMarker, p+"/") {
			t.Errorf("a restore writes the marker with %s", p)
		}
	}
}

// A change that does not stand is not waiting for a confirmation: the step says when it is taken back, also when its
// run failed or ended without a word, and however long the record lasts.
func TestAChangeThatDoesNotStandIsNotConfirmed(t *testing.T) {
	for name, c := range map[string]struct {
		change func(e *hostchange.Entry)
		end    func(r *Run)
		state  State
	}{
		"cut off": {func(e *hostchange.Entry) { e.Result = hostchange.ResultPending }, func(r *Run) { r.die() }, Open},
		"not restored": {func(e *hostchange.Entry) { e.Result, e.NotRestored = hostchange.ResultFailed, true },
			func(r *Run) { _ = r.Fail("no") }, Failed},
	} {
		w := started(t)
		run := w.begin(StepFirewall, hostrestore.Selection{})
		e := w.stands(StepFirewall, 10*time.Minute)
		c.change(&e)
		w.must(w.journal.Write(e))
		c.end(run)
		s := w.want(StepFirewall, c.state, Unfinished)
		if s.Entry != e.ID || !s.RevertAt.Equal(e.RevertAt) || s.Commands[0] != "sudo qhost host undo "+e.ID {
			t.Errorf("%s: %+v", name, s)
		}
		e.Result, e.NotRestored, e.UndoneBy = hostchange.ResultUndone, false, "20300102T030405.000000Z-ffffff"
		w.must(w.journal.Write(e))
		if s, _ := w.view().Step(StepFirewall); s.Cause == Unfinished {
			t.Errorf("%s: still unfinished once taken back: %+v", name, s)
		}
	}
}

// The host tried to take back a change that nobody confirmed and failed: the step is neither done nor waiting.
func TestAChangeWhoseTakingBackFailedIsNotDone(t *testing.T) {
	w := started(t)
	e := w.stands(StepFirewall, 10*time.Minute)
	w.finish(w.begin(StepFirewall, hostrestore.Selection{}), e)
	w.want(StepFirewall, Waiting, "")
	e.NotRestored = true
	w.must(w.journal.Write(e))
	w.want(StepFirewall, Open, Unfinished)
	w.must(w.g.Skip(StepPackages))
	w.want(StepFirewall, Open, Unfinished)
	if err := w.g.Skip(StepFirewall); err == nil || strings.Contains(err.Error(), "confirmation") {
		t.Errorf("skip: %v", err)
	}
	e.Result, e.NotRestored, e.UndoneBy = hostchange.ResultUndone, false, "20300102T030405.000000Z-ffffff"
	w.must(w.journal.Write(e))
	w.want(StepFirewall, Failed, TakenBack)
}
