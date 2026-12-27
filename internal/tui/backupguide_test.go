package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	kitdoctor "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// startedGuide is a server whose restore has a snapshot; done are the manual steps the person said are done.
func startedGuide(t *testing.T, done ...guided.ID) *guideHost {
	t.Helper()
	h := newGuideHost(t)
	if err := h.g.Start("disk", guideSnapshot); err != nil {
		t.Fatal(err)
	}
	if err := h.g.Finish(done...); err != nil {
		t.Fatal(err)
	}
	return h
}

// upTo leaves out every open step before id, so that id is the next one.
func (h *guideHost) upTo(id guided.ID) {
	h.t.Helper()
	for _, s := range guided.Steps {
		if s.ID == id {
			return
		}
		if v, err := h.g.Read(); err != nil {
			h.t.Fatal(err)
		} else if x, _ := v.Step(s.ID); x.State == guided.Open {
			if err := h.g.Skip(s.ID); err != nil {
				h.t.Fatal(err)
			}
		}
	}
}

func (h *guideHost) state(id guided.ID) guided.StepView {
	h.t.Helper()
	v, err := h.g.Read()
	if err != nil {
		h.t.Fatal(err)
	}
	s, _ := v.Step(id)
	return s
}

// ranStep are the arguments of the runs of a step that were confirmed.
func (h *guideHost) ranStep(id guided.ID) [][]string {
	step, _ := guided.Lookup(id)
	var out [][]string
	for _, r := range h.reqs {
		if len(r.Args) > 1 && r.Args[1] == step.Command && slices.Contains(r.Args, "--confirm") {
			out = append(out, r.Args)
		}
	}
	return out
}

func openStep(m *Model, id guided.ID) { drain(m, m.openGuideStep(id)); m.render() }

func has(t *testing.T, m *Model, words ...string) {
	t.Helper()
	lacks(t, "page", flat(m.render()), words...)
}

func hasNot(t *testing.T, m *Model, words ...string) {
	t.Helper()
	fsHasNot(t, "page", flat(m.render()), words...)
}

func TestTheGuideWaitsForThePersonBeforeSudoAndReadsByItselfAsRoot(t *testing.T) {
	h := newGuideHost(t)
	m, _ := backupModel(t, i18n.English, wideWidth, 40, testBackupTargets(t), placeholderBackupKey)
	m.root = h.hook()
	send(m, "tab:backups/whole", "down")
	if len(h.reqs) != 0 {
		t.Fatalf("a command ran without the person: %v", h.reqs)
	}
	has(t, m, "step by step from its backup", "read the state")
	send(m, "enter")
	has(t, m, "2 Choose the snapshot", "✓ done")
	m.euid, m.bk.guide = func() int { return 0 }, guideState{}
	send(m, "tab:backups/targets", "tab:backups/whole")
	if !m.bk.guide.read {
		t.Error("the page as root waits")
	}
}

// The whole way with nothing but the keys the pages offer first.
func TestTheGuideLeadsThroughEveryStep(t *testing.T) {
	h := newGuideHost(t)
	m := h.login(i18n.English, wideWidth, 40)
	m.dv.check = (&fakeChecks{}).run
	send(m, "enter")
	has(t, m, "Step 2 of 18", "/mnt/backup/restic")
	send(m, "enter", "enter")
	has(t, m, "Restore this server from the snapshot 89abcdef of db (2026-03-03 01:00)?")
	send(m, "y", "enter")
	has(t, m, "take this plan", "Possible conflict: Peak memory")
	send(m, "y")
	has(t, m, "Step 4 of 18", "disturb each other")
	send(m, "enter")
	has(t, m, "Is the old server switched off for good?", "Qatlas Host cannot check it")
	send(m, "y")
	for _, id := range []guided.ID{guided.StepPackages, guided.StepRecipes, guided.StepAccounts, guided.StepData, guided.StepServices} {
		if m.bk.guide.open != id {
			t.Fatalf("the page shows %q, want %q:\n%s", m.bk.guide.open, id, m.render())
		}
		if len(guideEntries[id]) == 0 {
			has(t, m, "Nothing is left to restore here.")
			send(m, "enter") // notes it and goes on
			continue
		}
		send(m, "enter", "y")
		has(t, m, "This step is done.", "✓ restored")
		send(m, "enter")
	}
	send(m, "s", "s")
	has(t, m, "Step 12 of 18", "Possible conflict: Peak memory was 9.2 GiB", "Better do these steps first: Deploy services and sources")
	if s := h.state(guided.StepQhost); s.State != guided.Skipped {
		t.Errorf("qhost is %s", s.State)
	}
	hasNot(t, m, "is off (step 4)")
	send(m, "enter", "y", "enter", "enter")
	has(t, m, "Open ports of the firewall: restore the ticked entries (1)?", "taken back after 10 minutes", "Have a second terminal ready")
	send(m, "y")
	has(t, m, "taken back at 2026-03-04 12:10 unless a new login confirms it (10 min left)", "Log in again over SSH from a second terminal", "443/tcp web of the demo shop", "next step")
	send(m, "enter", "y")
	has(t, m, "This step is done.", "The change stays.")
	send(m, "enter", "enter", "y", "enter", "y", "enter")
	has(t, m, "Step 15 of 18")
	send(m, "enter")
	has(t, m, "Step 16 of 18", "stays off until you switch it on")
	send(m, "enter")
	if m.set.form == nil || m.set.form.kind != formBackupEnable {
		t.Fatalf("no form of the regular backup:\n%s", m.render())
	}
	send(m, "esc", "s")
	has(t, m, "Step 17 of 18")
	if v, _ := h.g.Read(); v.Next != guided.StepDoctor {
		t.Errorf("next is %s", v.Next)
	}
}

func TestANewLoginGoesOnWhereTheRestoreStands(t *testing.T) {
	run := func(h *guideHost, id guided.ID) {
		h.answer(append([]string{"qhost-fake"}, must(guided.Lookup(id)).Args("disk", guideSnapshot, hostrestore.Selection{}, true)...))
		h.stderr, h.runErr = "", nil
	}
	for name, tc := range map[string]struct {
		step    guided.ID
		prepare func(h *guideHost)
		list    []string
		page    []string
		buttons []string
	}{
		"open": {guided.StepPackages, func(*guideHost) {}, nil, []string{"[x] demo.list", "[x] htop"}, []string{"restore ticked", "leave out"}},
		"interrupted": {guided.StepPackages, func(h *guideHost) { h.dies = true; run(h, guided.StepPackages); h.dies = false }, []string{"cut off, run it again"},
			[]string{"The last run was cut off.", "[x] demo.list"}, []string{"restore ticked"}},
		"failed": {guided.StepPackages, func(h *guideHost) {
			h.fails[guided.StepPackages] = "the package lists did not load"
			run(h, guided.StepPackages)
			for _, s := range guided.Steps[5:] {
				_ = h.g.Skip(s.ID)
			}
		}, []string{"✗ failed the package lists did not load"}, []string{"The step failed: the package lists did not load"}, []string{"try again", "leave out"}},
		"waiting": {guided.StepFirewall, func(h *guideHost) { run(h, guided.StepFirewall); h.now = h.now.Add(4 * time.Minute) }, []string{"⚠ waits confirm it until 12:10"},
			[]string{"taken back at 2026-03-04 12:10", "(6 min left)", "✓ restored"}, []string{"confirm", "next step"}},
		"overdue": {guided.StepFirewall, func(h *guideHost) { run(h, guided.StepFirewall); h.now = h.now.Add(11 * time.Minute) }, []string{"not confirmed in time"},
			[]string{"The change is being taken back."}, []string{"read the state"}},
		"taken back": {guided.StepFirewall, func(h *guideHost) {
			run(h, guided.StepFirewall)
			for id, e := range h.journal {
				e.UndoneBy = e.ID
				h.journal[id] = e
			}
			for _, s := range guided.Steps[13:] {
				_ = h.g.Skip(s.ID)
			}
		}, []string{"✗ taken back", "nobody confirmed it"}, []string{"The change was taken back, because no new login confirmed it in time."}, []string{"try again"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := startedGuide(t)
			h.upTo(tc.step)
			tc.prepare(h)
			m := h.login(i18n.English, wideWidth, 40)
			if id, _ := m.guideList().Selected(); guided.ID(id) != tc.step {
				t.Fatalf("the mark stands on %s, want %s:\n%s", id, tc.step, m.render())
			}
			has(t, m, tc.list...)
			send(m, "enter")
			has(t, m, append(tc.page, tc.buttons...)...)
			if m.guideHelpState() != string(tc.step) {
				t.Errorf("the page is %s", m.guideHelpState())
			}
		})
	}
}

func must(s guided.Step, ok bool) guided.Step {
	if !ok {
		panic("no such step")
	}
	return s
}

func TestAStepIsLeftOutAndDoneLater(t *testing.T) {
	h := startedGuide(t, guided.StepCompare, guided.StepOldOff)
	m := h.login(i18n.English, wideWidth, 40)
	send(m, "enter", "s")
	if h.state(guided.StepPackages).State != guided.Skipped || m.bk.guide.open != guided.StepRecipes {
		t.Fatalf("packages are %s and the page shows %s", h.state(guided.StepPackages).State, m.bk.guide.open)
	}
	send(m, "esc")
	has(t, m, "Package sources and packages left out")
	openStep(m, guided.StepPackages)
	has(t, m, "You left this step out. You can do it now.", "[x] htop")
	send(m, "down", "down", "space", "enter", "y")
	if s := h.state(guided.StepPackages); s.State != guided.Done || !slices.Equal(s.Choice.Skip, []string{"package:htop"}) || s.Counts.Applied != 1 {
		t.Fatalf("%+v", s)
	}
	has(t, m, "demo.list ✓ restored", "htop left out")
	// Once more the step starts from the last choice.
	send(m, "a")
	has(t, m, "[x] demo.list", "[ ] htop", "restore ticked")
	send(m, "space")
	if m.guideMain().label != textKeyGdNext {
		t.Errorf("without a tick enter does %s on a step that is done", m.guideMain().label)
	}
}

func TestAFailureHoldsOnlyItsStepAndOffersTheNext(t *testing.T) {
	h := startedGuide(t, guided.StepCompare, guided.StepOldOff)
	h.fails[guided.StepPackages] = "the package lists did not load"
	m := h.login(i18n.English, wideWidth, 40)
	send(m, "enter", "enter", "y")
	has(t, m, "The step failed: the package lists did not load", "try again", "next step")
	send(m, "N")
	has(t, m, "Step 6 of 18", "Better do these steps first: Package sources and packages")
	// A run that sudo did not start is no failure of the step.
	openStep(m, guided.StepServices)
	send(m, "enter")
	h.reports = func(argv []string) string {
		if slices.Contains(argv, "restore-services") {
			h.stderr, h.runErr = "sudo: a password is required\n", errors.New("exit status 1")
			return ""
		}
		return h.answer(argv)
	}
	send(m, "y")
	if s := h.state(guided.StepServices); s.State != guided.Open || m.bk.guide.step.problem == "" || !strings.Contains(flat(m.render()), flat(m.bk.guide.step.problem)) {
		t.Errorf("%s, problem %q:\n%s", s.State, m.bk.guide.step.problem, m.render())
	}
}

func TestTheVaultOpensWithItsSecretOnStandardInputOnly(t *testing.T) {
	h := startedGuide(t)
	wrong, right := randomSecret(t), randomSecret(t)
	h.upTo(guided.StepQhost)
	h.fails[guided.StepQhost] = "the passphrase is wrong; nothing was changed"
	m := h.login(i18n.English, wideWidth, 40)
	enter := func(way []string, secret string) {
		t.Helper()
		send(m, "enter")
		if m.set.form == nil || m.set.form.kind != formGuideVault {
			t.Fatalf("no form of the vault:\n%s", m.render())
		}
		send(m, way...)
		send(m, "down")
		send(m, typed(secret)...)
		noLeak(t, m.render(), secret)
		send(m, "ctrl+s")
		noLeak(t, m.render(), secret)
	}
	send(m, "enter")
	enter(nil, wrong)
	send(m, "esc") // no answer gives the secret to nobody
	if len(h.ranStep(guided.StepQhost)) != 0 {
		t.Fatal("the step ran without a yes")
	}
	enter(nil, wrong)
	send(m, "y")
	has(t, m, "The step failed: the passphrase is wrong", "try again")
	delete(h.fails, guided.StepQhost)
	send(m, "enter")
	enter([]string{"pick:next"}, right)
	send(m, "y")
	has(t, m, "This step is done.")
	if !slices.Equal(h.secrets, []string{wrong, right}) {
		t.Errorf("standard input got %d secrets", len(h.secrets))
	}
	runs := h.ranStep(guided.StepQhost)
	if len(runs) != 2 || slices.Contains(runs[0], "--recovery-key") || !slices.Contains(runs[1], "--recovery-key") || !slices.Contains(runs[0], "--stdin") {
		t.Errorf("runs %v", runs)
	}
	for _, r := range h.reqs {
		noLeak(t, strings.Join(r.Args, " "), wrong)
		noLeak(t, strings.Join(r.Args, " "), right)
	}
	noLeak(t, toldFailure(m)+toldNotice(m)+toldResult(m)+m.render(), right)
}

func TestTheGuideOutlivesTheRestartOfTheHostService(t *testing.T) {
	h := startedGuide(t)
	h.upTo(guided.StepQhost)
	m := h.login(i18n.English, wideWidth, 40)
	down := 2
	m.bk.reg.src = func(context.Context) (control.HostBackupResult, error) {
		if down > 0 {
			down--
			return control.HostBackupResult{}, errors.New("connection refused")
		}
		return control.HostBackupResult{Target: "disk"}, nil
	}
	send(m, "enter", "down", "down", "down", "space", "enter", "y") // without the vault
	has(t, m, "Step 10 of 18", "This step is done.", "Qatlas Host connects again on its own")
	if m.guideMain().label != "" {
		t.Error("the page goes on before the host service answers")
	}
	timersOf[m].fire(t, m)
	timersOf[m].fire(t, m)
	hasNot(t, m, "connects again")
	has(t, m, "next step")
	if m.bk.reg.err != nil || m.bk.reg.res.Target != "disk" {
		t.Errorf("the regular backup was not read again: %v", m.bk.reg.err)
	}
	// One that never comes back is named and holds nothing.
	down = maxServiceTries + 2
	drain(m, m.awaitHostService())
	for range maxServiceTries {
		timersOf[m].fire(t, m)
	}
	has(t, m, "The host service does not answer yet.", "next step")
}

func TestTextsOfTheSnapshotReachTheScreenWithoutControlCharacters(t *testing.T) {
	const evil = "\x1b[31mred\x07\x1b]0;title\x07"
	h := startedGuide(t)
	h.upTo(guided.StepPackages)
	m := h.login(i18n.English, wideWidth, 40)
	bad := hostrestore.Entry{ID: "package:bad" + evil, Kind: "kind" + evil, Name: "bad" + evil, Detail: evil, State: hostrestore.New, Selected: true, Reason: evil}
	h.reports = func(argv []string) string {
		switch {
		case slices.Contains(argv, "--list"):
			return guideEntryReport([]hostrestore.Entry{bad})
		case slices.Contains(argv, "restore-host"):
			return guideReport(guided.StepView{ID: guided.StepPackages, State: guided.Failed, Error: evil},
				guided.StepView{ID: guided.StepRecipes, State: guided.Done, Results: []guided.Result{{Result: hostrestore.Result{ID: bad.ID, Kind: bad.Kind, Name: bad.Name, Status: hostchange.RestoreSkipped, Reason: evil}, Chosen: true}}})
		}
		return h.answer(argv)
	}
	clean := func(what string) {
		t.Helper()
		if s := m.render(); strings.Contains(s, "\x1b[31mred") || strings.ContainsAny(s, "\x07") || strings.Contains(s, "\x1b]") {
			t.Errorf("%s shows control characters: %q", what, s)
		}
	}
	send(m, "R")
	clean("the overview")
	openStep(m, guided.StepRecipes)
	clean("the result")
	openStep(m, guided.StepPackages)
	clean("the failure")
	send(m, "enter")
	if !m.bk.guide.step.read {
		t.Fatal("no entries")
	}
	clean("the entries")
	send(m, "enter")
	clean("the question")
}

func TestAnUnusableProgressIsNamedAndDiscarded(t *testing.T) {
	h := startedGuide(t)
	if err := os.WriteFile(filepath.Join(h.g.Dir, "progress.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := h.login(i18n.English, wideWidth, 40)
	has(t, m, "cannot be used", "Discard it and begin again", "discard progress")
	hasNot(t, m, "read the state")
	send(m, "d")
	has(t, m, "Forget how far the restore of this server is?", "What is restored stays")
	send(m, "y")
	has(t, m, "2 Choose the snapshot")
	if !m.bk.guide.read || m.bk.guide.view.Snapshot != "" {
		t.Errorf("%+v", m.bk.guide.view)
	}
}

func TestTheChoiceInThePlanPresetsTheStepsAlsoInANewLogin(t *testing.T) {
	h := startedGuide(t)
	m := h.login(i18n.English, wideWidth, 50)
	send(m, "enter", "enter", "c")
	// Cron jobs off, host name on: only what differs from the preset is noted.
	send(m, "space", "right", "space", "ctrl+s")
	has(t, m, "[ ] Cron jobs", "[x] Host name", "take this plan")
	send(m, "y")
	if s := h.state(guided.StepCompare); s.State != guided.Done || !slices.Equal(s.Choice.Skip, []string{"cron"}) || !slices.Equal(s.Choice.Add, []string{"hostname"}) {
		t.Fatalf("%+v", s)
	}
	m = h.login(i18n.English, wideWidth, 50)
	openStep(m, guided.StepServices)
	has(t, m, "[ ] /etc/cron.d/demo", "[x] /etc/hostname", "Compare again (step 3)")
	if err := h.g.Compared(hostrestore.Selection{Skip: []string{"cron", "deploy-dumps", "stack:system/shop"}}); err != nil {
		t.Fatal(err)
	}
	send(m, "R")
	openStep(m, guided.StepServices)
	has(t, m, "Nothing is ticked, so the step is left out.")
	if m.guideMain().label != textKeyGdSkip {
		t.Errorf("enter does %s", m.guideMain().label)
	}
	openStep(m, guided.StepStacks)
	has(t, m, "Your plan leaves these parts out", "Database dumps of the stacks", "[ ] shop")
}

func TestTheStepsNameAnOldServerThatMayStillRun(t *testing.T) {
	h := startedGuide(t, guided.StepCompare)
	m := h.login(i18n.English, wideWidth, 40)
	for _, id := range []guided.ID{guided.StepStacks, guided.StepSSH} {
		openStep(m, id)
		has(t, m, "You have not said yet that the old server is off", "restore ticked")
	}
	openStep(m, guided.StepPackages)
	hasNot(t, m, "the old server is off")
}

func TestOnlyACleanRunOfTheDoctorEndsItsStep(t *testing.T) {
	h := startedGuide(t)
	h.upTo(guided.StepDoctor)
	m := h.login(i18n.English, wideWidth, 40)
	report := kitdoctor.Report{Findings: []kitdoctor.Finding{{Check: "demo", ID: "demo", Area: "host", Severity: kitdoctor.SeverityError, Subject: "demo", Cause: "it is off"}}}
	m.dv.check = func(context.Context, ...string) (kitdoctor.Report, error) { return report, nil }
	send(m, "enter", "enter")
	if !m.doctorShown() {
		t.Fatalf("no doctor:\n%s", m.render())
	}
	send(m, "esc")
	has(t, m, "The doctor found errors.", "run doctor")
	report = kitdoctor.Report{}
	send(m, "enter", "esc")
	has(t, m, "The doctor found no error.", "mark as done")
	if s := h.state(guided.StepDoctor); s.State != guided.Open {
		t.Fatalf("the step is %s before the person goes on", s.State)
	}
	send(m, "enter")
	has(t, m, "Step 18 of 18", "log in again and open this page")
	send(m, "enter")
	has(t, m, "Afterwards log in again, start Qatlas Host and open Backups > Restore a host")
}

func TestATargetConnectedOnThePageLeadsToItsSnapshots(t *testing.T) {
	h := newGuideHost(t)
	h.targets = nil
	m := h.login(i18n.English, wideWidth, 40)
	send(m, "enter", "enter")
	if m.set.form == nil || m.set.form.kind != formBackupTarget || m.set.form.form.Values()["repository"].Choice != bkRepoExisting {
		t.Fatalf("no form set to a repository that exists:\n%s", m.render())
	}
	send(m, seq(typed("old"), keys("ctrl+s"), typed("/mnt/old"), keys("ctrl+s"), typed(placeholderBackupKey))...)
	h.targets = []string{"old"}
	send(m, "ctrl+s", "y", "esc")
	has(t, m, "Step 2 of 18", "89abcdef db", "use snapshot")
	if m.bk.page != bkWhole {
		t.Errorf("the page is %s", m.bk.page)
	}
}

func TestTheQuestionNamesWhatAStepLeavesOutByItself(t *testing.T) {
	h := startedGuide(t, guided.StepCompare, guided.StepOldOff)
	m := h.login(i18n.English, wideWidth, 40)
	openStep(m, guided.StepStacks)
	send(m, "enter")
	hasNot(t, m, "blog: runs here already")
	send(m, "esc", "down", "space", "enter")
	has(t, m, "restore the ticked entries (2)?", "blog: runs here already: restoring it REPLACES its data", "--add=stack:system/blog")
	// More arguments than a small question holds get a sheet, which names the same.
	many := slices.Clone(guideEntries[guided.StepStacks])
	for i := range 9 {
		id := hostchange.RestoreStackID("rootless:bob", "app"+string(rune('a'+i)))
		many = append(many, hostrestore.Entry{ID: id, Kind: hostrestore.KindStack, Name: "app" + string(rune('a'+i)), State: hostrestore.New, Reason: "runs here already: restoring it REPLACES its data"})
	}
	h.reports = func(argv []string) string {
		if slices.Contains(argv, "--list") {
			return guideEntryReport(many)
		}
		return h.answer(argv)
	}
	send(m, "esc")
	openStep(m, guided.StepStacks)
	has(t, m, "appa (rootless:bob)")
	send(m, "home", "space", "enter")
	if m.modal == nil || m.modal.kind != modalSheet {
		t.Fatalf("no sheet:\n%s", m.render())
	}
	has(t, m, "appa (rootless:bob): runs here already", "and 4 more that are left out by default", "--add=stack:rootless:bob/appi")
}

// A host where sudo keeps no password asks on the terminal for each command.
func TestTheGuideReadsAlsoWhereSudoKeepsNoPassword(t *testing.T) {
	h := startedGuide(t)
	h.reports = func(argv []string) string {
		if slices.Contains(argv, "-n") {
			h.stderr, h.runErr = "sudo: a password is required\n", errors.New("exit status 1")
			return ""
		}
		return h.answer(argv)
	}
	m := h.login(i18n.English, wideWidth, 40)
	has(t, m, "From the snapshot 89abcdef of the target disk.")
}

func TestTheEntriesKeepTheirTicksInAnotherLanguage(t *testing.T) {
	h := startedGuide(t)
	m := h.login(i18n.English, wideWidth, 40)
	openStep(m, guided.StepPackages)
	send(m, "space")
	drain(m, m.relocalize(i18n.German))
	has(t, m, "Paketquellen", "[ ] demo.list", "[x] htop")
}

// Every rule and part the guide names is one of the comparison.
func TestTheGuideNamesRulesOfTheComparison(t *testing.T) {
	for rule := range guideRules {
		if _, ok := compareRules[rule]; !ok && rule != "docker-rootless" {
			t.Errorf("the comparison has no rule %s", rule)
		}
	}
	parts := backupcompare.Compare(backupcompare.Input{}).Plan
	for id := range guidePartTexts {
		if part := strings.TrimPrefix(string(id), "gd.part."); !slices.ContainsFunc(parts, func(p backupcompare.Part) bool { return p.ID == part }) {
			t.Errorf("the plan has no part %s", part)
		}
	}
	for _, s := range guided.Steps {
		if guideStepTexts[guideTitle(s.ID)] == [2]string{} || guideStepTexts[guideWhy(s.ID)] == [2]string{} || guideStepTexts[guideTitle(s.ID)][0] != s.Title {
			t.Errorf("the step %s lacks its words or has another title than the command", s.ID)
		}
	}
}

func TestTheGuideDoesNotOfferToConfirmAChangeThatDoesNotStand(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	s := guided.StepView{ID: guided.StepFirewall, State: guided.Open, Cause: guided.Unfinished, Entry: "demo", RevertAt: testNow.Add(4 * time.Minute)}
	got := m.guideStatus(s)
	if len(got) == 0 || !strings.Contains(got[0].text, "The host takes it back at") || !strings.Contains(got[0].text, "Host > Changes") {
		t.Errorf("status %+v", got)
	}
	m.bk.guide.open = s.ID
	m.bk.guide.view.Steps = []guided.StepView{s}
	if note := m.guideNote(s); note != "change did not finish" || m.guideMain().label == textKeyGdConfirm {
		t.Errorf("note %q, key %q", note, m.guideMain().label)
	}
}
