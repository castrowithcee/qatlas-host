package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/controlserve"
)

func TestStacksAccessShowsAsksAndSwitches(t *testing.T) {
	on := false
	calls := startFakeService(t, fakeHandlers{
		control.StationAccessShowCommand: func(json.RawMessage) any { return control.StationAccessInfo{On: on} },
		control.StationAccessSetCommand: func(raw json.RawMessage) any {
			var a control.StationAccessArgs
			_ = json.Unmarshal(raw, &a)
			on = *a.On
			return control.StationAccessInfo{On: on}
		},
	})
	useHostFixture(t, 0)
	if code, out, stderr := run(t, "control", "stacks-access", "--output", "json"); code != 0 || decode(t, out)["answers_control_stations"] != false {
		t.Fatalf("show: %d %q %q", code, out, stderr)
	}
	code, _, stderr := run(t, "control", "stacks-access", "on")
	if code != 2 || !strings.Contains(stderr, "answer every control station") || calls.count(control.StationAccessSetCommand) != 0 {
		t.Fatalf("without --confirm: %d %q", code, stderr)
	}
	if code, out, stderr := run(t, "control", "stacks-access", "on", "--confirm", "--output", "json"); code != 0 || decode(t, out)["answers_control_stations"] != true {
		t.Fatalf("on: %d %q %q", code, out, stderr)
	}
	if code, _, stderr := run(t, "control", "stacks-access", "maybe"); code != 2 || !strings.Contains(stderr, "on, off or nothing") {
		t.Fatalf("another word: %d %q", code, stderr)
	}
	useHostFixture(t, 1000)
	if code, _, stderr := run(t, "control", "stacks-access", "off", "--confirm"); code != 1 || !strings.Contains(stderr, "root") || !on {
		t.Fatalf("without root: %d %q", code, stderr)
	}
}

func TestTheForcedCommandAsksTheDeployServicesWithAChannelOfItsRole(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"system", "rootless-alice", "rootless-carol", "rootless-dave", "something", "rootless-Bad"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	group, passwd := filepath.Join(dir, "group"), filepath.Join(dir, "passwd")
	writeTestFile(t, group, "sudo:x:27:alice\n")
	writeTestFile(t, passwd, "alice:x:1001:1001::/home/alice:/bin/sh\ncarol:x:1002:1002::/home/carol:/bin/sh\n")
	oldDir, oldEndpoint, oldUsers, oldUser := stationDeployDir, stationDeployEndpoint, stationUsers, stationProcessUser
	t.Cleanup(func() {
		stationDeployDir, stationDeployEndpoint, stationUsers, stationProcessUser = oldDir, oldEndpoint, oldUsers, oldUser
	})
	stationUsers = admins.Database{Group: group, Passwd: passwd}
	stationProcessUser = func() string { return control.StationProposeUser }
	otherRole := false
	stationDeployDir = func(a control.StationAccount) string {
		otherRole = otherRole || a.Role != control.StationRolePropose
		return dir
	}
	system, alice, absent := channeltest.Endpoint(t), channeltest.Endpoint(t), channeltest.Absent(t)
	stationDeployEndpoint = func(a control.StationAccount, engine string) (localipc.ServiceEndpoint, bool) {
		otherRole = otherRole || a.Role != control.StationRolePropose
		return map[string]localipc.ServiceEndpoint{"system": system, "rootless:alice": alice, "rootless:carol": absent, "rootless:dave": absent}[engine], true
	}
	answer := func(json.RawMessage) any {
		return control.StationStacksResult{Stacks: []control.StationStack{{Name: "web", Engine: "system", State: control.StationStackRunning, LastResult: "/srv/example"}}}
	}
	serveFake(t, system, fakeHandlers{control.StationStacksCommand: answer})
	asked := serveFake(t, alice, fakeHandlers{control.StationStacksCommand: answer})
	ask := func() control.StationStacksResult {
		res, err := controlserve.Stacks(client.WithStation(context.Background(), "office"), stationStackSources(ownStationAccount()))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := ask()
	// Carol and dave are no administrators, so that their instances do not answer stays untold.
	if len(res.Stacks) != 2 || res.Unanswered || res.Stacks[0].Engine != "rootless:alice" || res.Stacks[1].Engine != "system" || res.Stacks[0].LastResult != "" {
		t.Fatalf("%+v", res)
	}
	if n := asked.count(control.StationStacksCommand); otherRole || n != 1 {
		t.Fatalf("another role %v, alice asked %d times", otherRole, n)
	}
	alice = absent
	if res := ask(); len(res.Stacks) != 1 || !res.Unanswered {
		t.Fatalf("with an administrator's instance down: %+v", res)
	}
}
