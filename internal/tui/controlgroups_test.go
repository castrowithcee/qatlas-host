package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// demoGroupHosts has the first two hosts in groups and the third without one.
func demoGroupHosts() *fakeHosts {
	h := demoHosts()
	h.res.Hosts[0].Group = "Customers"
	h.res.Hosts[1].Group = "Family"
	return h
}

func TestControlGroupsStayFlatUntilAHostHasOne(t *testing.T) {
	m := controlModel(t, i18n.English, demoHosts(), wideWidth, 30)
	if strings.Contains(m.render(), "Without a group") || strings.Contains(m.render(), "rename group") {
		t.Fatalf("a list without any group is sectioned or offers to rename one:\n%s", m.render())
	}
	m = controlModel(t, i18n.English, demoGroupHosts(), wideWidth, 30)
	contains(t, m, "Customers", "Family", "Without a group")
}

func TestControlGroupsInGerman(t *testing.T) {
	m := controlModel(t, i18n.German, demoGroupHosts(), wideWidth, 30)
	contains(t, m, "Customers", "Ohne Gruppe")
}

func TestControlSearchFindsTheGroupName(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), wideWidth, 30)
	send(m, seq(keys("/"), typed("family"))...)
	screen := m.render()
	if !strings.Contains(screen, "db.example.org") || strings.Contains(screen, "web.example.org") {
		t.Fatalf("the filter on a group name:\n%s", screen)
	}
}

func TestControlGroupRowOffersOnlyRename(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), wideWidth, 30)
	send(m, "home")
	if _, ok := m.ctl.list.SelectedGroup(); !ok {
		t.Fatalf("home does not mark a group row:\n%s", m.render())
	}
	if s := m.render(); strings.Contains(s, "[ g group ]") || !strings.Contains(s, "[ b rename group ]") {
		t.Fatalf("bar on a group row:\n%s", s)
	}
	send(m, "g")
	if m.set.form != nil {
		t.Fatal("the group form opened without a host")
	}
	send(m, "b")
	if m.set.form == nil || m.set.form.kind != formCtlGroupRename {
		t.Fatal("the rename form did not open")
	}
	// The group without a name cannot be renamed.
	send(m, "esc", "end")
	if s := m.render(); strings.Contains(s, "rename group") || !strings.Contains(s, "[ g group ]") {
		t.Fatalf("bar on a host without a group:\n%s", s)
	}
}

func TestControlGroupSetAsksWithTheExactCommand(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), 170, 40)
	send(m, "end", "g")
	if m.set.form == nil || m.set.form.kind != formCtlGroup {
		t.Fatal("the group form did not open")
	}
	send(m, "right", "f2")
	containsDialog(t, m, "Put the host new.example.org into the group Customers?", "$ sudo qhost control group set --output json --host=new.example.org -- Customers")
}

func TestControlGroupNewNameStartingWithADashIsPassedAfterTheSeparator(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), 170, 40)
	send(m, seq(keys("end", "g", "right", "right", "right", "down"), typed("-x"), keys("f2"))...)
	containsDialog(t, m, "into the group -x?", "--host=new.example.org -- -x")
}

func TestControlGroupRenameRefusesATakenName(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), 170, 40)
	send(m, "home", "b")
	send(m, seq(slices.Repeat([]string{"backspace"}, 9), typed("Family"), keys("f2"))...)
	if m.set.form == nil {
		t.Fatalf("the form closed on a taken name:\n%s", m.render())
	}
	contains(t, m, "Another group already has this name.")
}

func TestControlHostViewShowsTheGroup(t *testing.T) {
	m := controlModel(t, i18n.English, demoGroupHosts(), wideWidth, 50)
	send(m, "enter")
	contains(t, m, "web.example.org", "Group", "Customers", "[ g group ]", "[ b rename group ]")
}

func TestGoldenControlGroups(t *testing.T) {
	goldenControl(t, "control.groups", goldenRows+6, demoGroupHosts)
}

func TestGoldenControlGroupForm(t *testing.T) {
	goldenControl(t, "control.groups.form", 30, demoGroupHosts, "end", "g")
}

func TestGoldenControlGroupAsk(t *testing.T) {
	goldenControl(t, "control.groups.ask", 44, demoGroupHosts, "end", "g", "right", "f2")
}

func TestGoldenControlGroupRenameForm(t *testing.T) {
	goldenControl(t, "control.groups.rename", 30, demoGroupHosts, "home", "b")
}
