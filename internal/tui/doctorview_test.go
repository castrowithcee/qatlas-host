package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	kitdoctor "github.com/castrowithcee/qatlas-kit/doctor"
	kitview "github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// fakeChecks stands for the checks of the doctor over an invented host: one unit of the deploy service is wrong
// until a repair ran, one check of the host service is fine.
type fakeChecks struct {
	repaired bool
	calls    [][]string
}

func (f *fakeChecks) run(_ context.Context, ids ...string) (kitdoctor.Report, error) {
	f.calls = append(f.calls, ids)
	unit := kitdoctor.Finding{ID: "deploy-unit", Check: "deploy-unit", Area: "deploy service", Severity: kitdoctor.SeverityOK,
		Subject: "unit of the deploy service"}
	if !f.repaired {
		unit.Severity, unit.Cause = kitdoctor.SeverityError, "the unit differs from the one of this release"
		unit.NextStep = "Run sudo qhost doctor --fix deploy-unit."
		unit.Repair = &kitdoctor.Repair{Summary: "Write the unit of this release.", NeedsRoot: true,
			Display: []string{"write /etc/systemd/system/qhost-deploy.service"}}
	}
	host := kitdoctor.Finding{ID: "host-unit", Check: "host-unit", Area: "host service", Severity: kitdoctor.SeverityOK,
		Subject: "unit of the host service"}
	// Like the registry, name only the checks asked for.
	var findings []kitdoctor.Finding
	for _, f := range []kitdoctor.Finding{unit, host} {
		if len(ids) == 0 || slices.Contains(ids, f.Check) {
			findings = append(findings, f)
		}
	}
	return kitdoctor.Report{Findings: findings}, nil
}

// doctorModel is the interface on the invented host with the findings of fakeChecks, run as euid.
func doctorModel(t *testing.T, lang i18n.Lang, euid, width, rows int) (*Model, *fakeChecks, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), width, rows)
	c := &fakeChecks{}
	m.dv.check = c.run
	m.euid = func() int { return euid }
	f := &fakeRoot{root: euid == 0, report: "{}"}
	m.root = f.hook()
	return m, c, f
}

// openDoctorByCommand runs the command line the way a person does.
func openDoctorByCommand(m *Model) {
	send(m, ":")
	send(m, typed("doctor")...)
	send(m, "enter")
}

func TestDoctorCommandOpensTheFindingsInEveryArea(t *testing.T) {
	for _, area := range []string{"go:overview", "go:stacks", "go:runs", "go:settings", "go:containers", "go:proposals", "go:system"} {
		m, _, _ := doctorModel(t, i18n.English, 1000, wideWidth, 30)
		send(m, area)
		m.setZone(kittui.ZoneRows)
		openDoctorByCommand(m)
		if !m.doctorShown() {
			t.Errorf("area %s: the command did not open the findings:\n%s", area, m.render())
			continue
		}
		contains(t, m, "unit of the deploy service", "unit of the host service")
	}
}

func TestDoctorCommandHasBothNames(t *testing.T) {
	m, _, _ := doctorModel(t, i18n.German, 1000, wideWidth, 30)
	send(m, ":")
	send(m, typed("zustand")...)
	send(m, "enter")
	if !m.doctorShown() {
		t.Fatalf("the German name did not open the findings:\n%s", m.render())
	}
}

func TestDoctorViewLeavesWithBackAndWithAnotherArea(t *testing.T) {
	m, _, _ := doctorModel(t, i18n.English, 1000, wideWidth, 30)
	openDoctorByCommand(m)
	send(m, "esc")
	if m.doctorShown() {
		t.Fatal("back left the findings open")
	}
	openDoctorByCommand(m)
	send(m, "esc", "up")
	send(m, "go:runs")
	if m.doctorShown() || m.area != areaRuns {
		t.Fatal("another area did not replace the findings")
	}
}

// Keys of the area below must never act while the findings cover it.
func TestDoctorViewTakesNoKeyOfTheAreaBelow(t *testing.T) {
	m, _, f := doctorModel(t, i18n.English, 1000, wideWidth, 30)
	openDoctorByCommand(m)
	send(m, "a", "p", "s", "O")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatalf("a key of Stacks acted under the findings: modal %v, requests %v", m.modal, f.reqs)
	}
}

func TestRepairKeyOwnsItsKeyAlone(t *testing.T) {
	m, _, _ := doctorModel(t, i18n.English, 1000, wideWidth, 30)
	id, ok := m.keys.Match(keyMsg(doctorRepairKey), kittui.InputNavigation)
	if !ok || id != kitview.ActionRepair {
		t.Fatalf("the repair key %q is %q, want %q", doctorRepairKey, id, kitview.ActionRepair)
	}
	if id, _ := m.keys.Page(onStacks).Match(keyMsg("F"), kittui.InputNavigation); id != actFetch {
		t.Fatalf("F is %q, want the fetch of a folder", id)
	}
}

func TestRepairAsksFirstAndRunsNothingWithoutYes(t *testing.T) {
	for _, answer := range []string{"n", "esc", "enter"} {
		m, c, f := doctorModel(t, i18n.English, 1000, wideWidth, 30)
		openDoctorByCommand(m)
		send(m, doctorRepairKey)
		contains(t, m, "Write the unit of this release.", "write /etc/systemd/system/qhost-deploy.service")
		send(m, answer)
		if len(f.reqs) != 0 || c.repaired {
			t.Fatalf("answer %q ran the repair: %v", answer, f.reqs)
		}
	}
}

func TestRepairWithoutRootRunsDoctorFixThroughSudoAndShowsTheNewState(t *testing.T) {
	m, c, f := doctorModel(t, i18n.English, 1000, wideWidth, 30)
	openDoctorByCommand(m)
	send(m, doctorRepairKey)
	c.repaired = true
	send(m, "y")
	want := []string{"sudo-fake", "-n", "qhost-fake", "doctor", "--fix", "deploy-unit", "--confirm", "--yes", "--output", "json"}
	if len(f.bgs) != 1 || !slices.Equal(f.bgs[0].Args, want) {
		t.Fatalf("commands %v, want one run of %v", f.bgs, want)
	}
	if len(f.reqs) != 2 || !f.reqs[0].Validate || f.reqs[1].Validate {
		t.Fatalf("requests %+v: want the password check, then the command", f.reqs)
	}
	if !slices.Equal(c.calls[len(c.calls)-1], []string{"deploy-unit"}) {
		t.Fatalf("checks run again: %v, want only the check of the finding", c.calls)
	}
	contains(t, m, "The repair of")
	if strings.Contains(m.render(), "differs from the one of this release") {
		t.Fatalf("the view still shows the old finding:\n%s", m.render())
	}
}

func TestRepairAsRootRunsDoctorFixDirectly(t *testing.T) {
	m, c, f := doctorModel(t, i18n.English, 0, wideWidth, 30)
	openDoctorByCommand(m)
	send(m, doctorRepairKey)
	c.repaired = true
	send(m, "y")
	want := []string{"qhost-fake", "doctor", "--fix", "deploy-unit", "--confirm", "--yes", "--output", "json"}
	if len(f.bgs) != 1 || !slices.Equal(f.bgs[0].Args, want) {
		t.Fatalf("commands %v, want one run of %v", f.bgs, want)
	}
	for _, r := range f.reqs {
		if r.Validate {
			t.Fatal("a run as root asked for a password check")
		}
	}
}

func TestRepairThatSudoRefusesShowsWhy(t *testing.T) {
	m, _, f := doctorModel(t, i18n.English, 1000, wideWidth, 30)
	f.runErr = errors.New("exit status 1")
	openDoctorByCommand(m)
	send(m, doctorRepairKey, "y")
	contains(t, m, "failed")
}

func TestGOpensTheFindingsOfAnUnreachableDeployService(t *testing.T) {
	m, _ := downModel(t, i18n.English, newFakeDeploy(), 1000, wideWidth, 30, downCauses["notrunning"])
	c := &fakeChecks{}
	m.dv.check = c.run
	send(m, "O")
	if !m.doctorShown() || m.modal != nil {
		t.Fatalf("G did not open the findings:\n%s", m.render())
	}
	contains(t, m, "unit of the deploy service")
	if strings.Contains(m.render(), "unit of the host service") {
		t.Fatalf("the findings are not limited to the deploy service:\n%s", m.render())
	}
}

func TestGStaysTheSetupWithoutADeployService(t *testing.T) {
	m, _ := notSetUpModel(t, i18n.English, newFakeDeploy(), 0, wideWidth, 24)
	m.dv.check = (&fakeChecks{}).run
	send(m, "O")
	if m.doctorShown() || m.modal == nil {
		t.Fatalf("G did not ask to set the service up:\n%s", m.render())
	}
}

func TestGoldenDoctorView(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, wh := range setupSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _, _ := doctorModel(t, lang, 1000, wh[0], wh[1])
				openDoctorByCommand(m)
				screen := m.render()
				checkScreen(t, screen, wh[0], wh[1])
				checkGolden(t, "doctor.view."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenDoctorRepairQuestion(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, wh := range setupSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _, _ := doctorModel(t, lang, 1000, wh[0], wh[1])
				openDoctorByCommand(m)
				send(m, doctorRepairKey)
				screen := m.render()
				checkScreen(t, screen, wh[0], wh[1])
				checkGolden(t, "doctor.repair."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
