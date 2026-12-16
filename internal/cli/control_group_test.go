package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestGroupSetSendsTheHostsAndTheGroup(t *testing.T) {
	asRoot(t)
	svc := startFakeHostService(t, fakeHandlers{control.ControlGroupSetCommand: func(json.RawMessage) any { return struct{}{} }})
	code, _, errOut := run(t, "control", "group", "set", "Family", "--host", "198.51.100.7", "--host", "198.51.100.8:2222")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if got := string(lastRequest(t, svc, control.ControlGroupSetCommand).Args); got != `{"hosts":["198.51.100.7","198.51.100.8:2222"],"group":"Family"}` {
		t.Fatalf("args = %s", got)
	}
	if code, _, errOut = run(t, "control", "group", "clear", "--host", "198.51.100.7"); code != 0 {
		t.Fatalf("clear: code %d, stderr %q", code, errOut)
	}
	if got := string(lastRequest(t, svc, control.ControlGroupSetCommand).Args); got != `{"hosts":["198.51.100.7"],"group":""}` {
		t.Fatalf("clear args = %s", got)
	}
}

func TestGroupRenameSendsBothNames(t *testing.T) {
	asRoot(t)
	svc := startFakeHostService(t, fakeHandlers{control.ControlGroupRenameCommand: func(json.RawMessage) any { return struct{}{} }})
	if code, _, errOut := run(t, "control", "group", "rename", "Family", "Friends"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if got := string(lastRequest(t, svc, control.ControlGroupRenameCommand).Args); got != `{"from":"Family","to":"Friends"}` {
		t.Fatalf("args = %s", got)
	}
}

func TestGroupCommandsNeedRootAndAHost(t *testing.T) {
	fake := startFakeHostService(t, fakeHandlers{})
	for _, args := range [][]string{{"set", "A", "--host", "x"}, {"clear", "--host", "x"}, {"rename", "A", "B"}} {
		if code, _, errOut := run(t, append([]string{"control", "group"}, args...)...); code == 0 || !strings.Contains(errOut, "sudo") {
			t.Fatalf("%v as no root: code %d, stderr %q", args, code, errOut)
		}
	}
	asRoot(t)
	if code, _, _ := run(t, "control", "group", "set", "A"); code == 0 {
		t.Fatal("set without a host")
	}
	if fake.count(control.ControlGroupSetCommand)+fake.count(control.ControlGroupRenameCommand) != 0 {
		t.Fatal("the service was asked")
	}
}

func TestGroupRefusalsNameTheNextStep(t *testing.T) {
	asRoot(t)
	for code, want := range map[string]string{
		control.CodeNotCoupled:   "qhost control hosts",
		control.CodeGroupInvalid: "1 to 40 characters",
		control.CodeNoSuchGroup:  "qhost control hosts",
		control.CodeGroupTaken:   "no other group has",
	} {
		startFakeHostService(t, fakeHandlers{control.ControlGroupRenameCommand: func(json.RawMessage) any { return control.NewError(code, "refused") }})
		if exit, _, errOut := run(t, "control", "group", "rename", "A", "B"); exit == 0 || !strings.Contains(errOut, want) {
			t.Errorf("%s: code %d, stderr %q", code, exit, errOut)
		}
	}
}

func groupedHosts() control.HostsResult {
	return control.HostsResult{AreaOn: true, Hosts: []control.HostEntry{
		{Name: "198.51.100.1"}, {Name: "198.51.100.2", Group: "Work"}, {Name: "198.51.100.3", Group: "Family"}, {Name: "198.51.100.4", Group: "Work"},
	}}
}

func TestControlHostsAreOrderedByGroupAndFiltered(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeHostService(t, fakeHandlers{control.HostsCommand: func(json.RawMessage) any { return groupedHosts() }})
	names := func(args ...string) string {
		t.Helper()
		code, out, errOut := run(t, append([]string{"control", "hosts", "--output", "json"}, args...)...)
		if code != 0 {
			t.Fatalf("%v: code %d, stderr %q", args, code, errOut)
		}
		var rows []map[string]any
		if err := json.Unmarshal([]byte(out), &rows); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range rows {
			got = append(got, r["name"].(string)[len("198.51.100."):]+"="+r["group"].(string))
		}
		return strings.Join(got, " ")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "3=Family 2=Work 4=Work 1="},
		{[]string{"--group", "Work"}, "2=Work 4=Work"},
		{[]string{"--group", ""}, "1="},
	} {
		if got := names(c.args...); got != c.want {
			t.Errorf("%v: %s, want %s", c.args, got, c.want)
		}
	}
	code, _, errOut := run(t, "control", "hosts", "--group", "Nope")
	if code == 0 || !strings.Contains(errOut, "Family, Work") {
		t.Fatalf("unknown group: code %d, stderr %q", code, errOut)
	}
}
