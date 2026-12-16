package hostservice

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

func TestAGroupIsSetShownRenamedAndCleared(t *testing.T) {
	f := startHosts(t, true, nil)
	name := f.hosts(t, false).Hosts[0].Name
	e := f.env
	if err := e.do(control.ControlGroupSetCommand, control.GroupSetArgs{Hosts: []string{name}, Group: "Family"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.hosts(t, false).Hosts[0].Group; got != "Family" {
		t.Fatalf("group = %q", got)
	}
	if err := e.do(control.ControlGroupRenameCommand, control.GroupRenameArgs{From: "Family", To: "Friends"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.hosts(t, false).Hosts[0].Group; got != "Friends" {
		t.Fatalf("renamed = %q", got)
	}
	if err := e.do(control.ControlGroupSetCommand, control.GroupSetArgs{Hosts: []string{name}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.hosts(t, false).Hosts[0].Group; got != "" {
		t.Fatalf("cleared = %q", got)
	}
	changes := 0
	for _, r := range e.entries(t) {
		if r.Entry.Action == auditlog.OperationControlGroup {
			changes++
			if r.Entry.Result != auditlog.ResultSuccess || r.Entry.Station != "" || r.Entry.Host != nil {
				t.Fatalf("entry = %+v", r.Entry)
			}
		}
	}
	if changes != 3 {
		t.Fatalf("%d entries of group changes, want 3", changes)
	}
}

func TestAGroupChangeIsRefusedWithAFixedCode(t *testing.T) {
	f := startHosts(t, true, nil)
	name := f.hosts(t, false).Hosts[0].Name
	e := f.env
	for _, c := range []struct {
		args control.GroupSetArgs
		code string
	}{
		{control.GroupSetArgs{Hosts: []string{"unknown.example"}, Group: "A"}, control.CodeNotCoupled},
		{control.GroupSetArgs{Hosts: []string{name}, Group: "  "}, control.CodeGroupInvalid},
		{control.GroupSetArgs{Group: "A"}, control.CodeBadRequest},
	} {
		wantCode(t, e.do(control.ControlGroupSetCommand, c.args, nil), c.code)
	}
	wantCode(t, e.do(control.ControlGroupRenameCommand, control.GroupRenameArgs{From: "A", To: "B"}, nil), control.CodeNoSuchGroup)
	if err := e.do(control.ControlGroupSetCommand, control.GroupSetArgs{Hosts: []string{name}, Group: "A"}, nil); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do(control.ControlGroupRenameCommand, control.GroupRenameArgs{From: "A", To: ""}, nil), control.CodeGroupInvalid)
}

func TestOnlyRootChangesAGroup(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.ControlGroupSetCommand, control.GroupSetArgs{Hosts: []string{"a"}, Group: "A"}, nil), control.CodeNotRoot)
	wantCode(t, e.do(control.ControlGroupRenameCommand, control.GroupRenameArgs{From: "A", To: "B"}, nil), control.CodeNotRoot)
}

func TestAGroupIsSetWithTheAreaOff(t *testing.T) {
	f := startHosts(t, false, nil)
	name := stationName(f)
	if err := f.env.do(control.ControlGroupSetCommand, control.GroupSetArgs{Hosts: []string{name}, Group: "Family"}, nil); err != nil {
		t.Fatal(err)
	}
}

func stationName(f *hostsFixture) string { return f.host.Address + ":" + itoa(f.host.Port) }
