package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// demoPermissionActions are the two actions with invented plans, so that no test reads the files of the host.
func demoPermissionActions(t *testing.T) {
	t.Helper()
	for _, id := range []string{hostchange.ActionPermissionAdd, hostchange.ActionPermissionRemove} {
		err := changeEnv.registry().Register(hostchange.Definition{
			ID: id,
			Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
				return hostchange.Plan{
					Sentence: "Change the permissions of " + args[0] + ".",
					Commands: []hostchange.Command{{Argv: append([]string{id}, args...)}},
					Capture:  func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
				}, nil
			},
			Inverse: func(json.RawMessage) (hostchange.Plan, error) { return hostchange.Plan{Sentence: "Put it back."}, nil },
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

var demoStationKey = "SHA256:" + strings.Repeat("A", 43)

func TestControlPermissionAddAndRemoveRunTheirActionsAsRoot(t *testing.T) {
	f := newChangeFixture(t, 0)
	demoPermissionActions(t)
	if code, _, errOut := run(t, "control", "permission", "add", "desk", "services", "--key", demoStationKey); code != 2 || !strings.Contains(errOut, "Change the permissions of desk.") || len(f.w.calls) != 0 {
		t.Fatalf("without --confirm: code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
	for _, args := range [][]string{{"add", "desk", "services", "--key", demoStationKey, "--expires", "2030-12-31"}, {"add", "desk", "services", "--key", demoStationKey}, {"remove", "desk", "services"}} {
		if code, _, errOut := run(t, append(append([]string{"control", "permission"}, args...), "--confirm")...); code != 0 {
			t.Fatalf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	want := "control.permission-add desk services " + demoStationKey + " 2030-12-31;control.permission-add desk services " + demoStationKey + ";control.permission-remove desk services"
	if got := strings.Join(f.w.calls, ";"); got != want {
		t.Fatalf("ran %s", got)
	}
	for _, args := range [][]string{{"add", "desk", "--key", demoStationKey}, {"add", "Desk", "services", "--key", demoStationKey}, {"remove", "desk", "services", "--key", demoStationKey}, {"remove"}, {"remove", "a;b", "services"}} {
		if code, _, _ := run(t, append(append([]string{"control", "permission"}, args...), "--confirm")...); code == 0 {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestControlPermissionAddNeedsTheKeyTheStationShows(t *testing.T) {
	f := newChangeFixture(t, 0)
	demoPermissionActions(t)
	for _, args := range [][]string{nil, {"--key", ""}, {"--key", "SHA256:short"}} {
		code, _, errOut := run(t, append([]string{"control", "permission", "add", "desk", "services", "--confirm"}, args...)...)
		if code != 2 || !strings.Contains(errOut, "'qhost control allowed' there") || !strings.Contains(errOut, "Do not take it from 'qhost control list'") {
			t.Errorf("%v: code %d, stderr %q", args, code, errOut)
		}
	}
	if len(f.w.calls) != 0 {
		t.Fatalf("ran %v", f.w.calls)
	}
}

func TestControlPermissionChangesNeedRootAndAPerson(t *testing.T) {
	f := newChangeFixture(t, 1000)
	demoPermissionActions(t)
	for verb, more := range map[string][]string{"add": {"--key", demoStationKey}, "remove": nil} {
		if code, _, errOut := run(t, append([]string{"control", "permission", verb, "desk", "services", "--confirm"}, more...)...); code != 1 || !strings.Contains(errOut, "sudo") {
			t.Errorf("%s without root: code %d, stderr %q", verb, code, errOut)
		}
		if !rootGuarded()["control permission "+verb] {
			t.Errorf("an agent as root may run %s", verb)
		}
	}
	if len(f.w.calls) != 0 {
		t.Fatalf("ran %v", f.w.calls)
	}
}

func TestControlPermissionListShowsTheStateAndFailsForAnUnusableFile(t *testing.T) {
	useHostFixture(t, 1000)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "station-permissions.json")
	old := permissionGate
	t.Cleanup(func() { permissionGate = old })
	permissionGate = func() stationgate.Gate {
		return stationgate.Gate{Home: filepath.Join(dir, "missing"), Permissions: path, Owner: uint32(os.Getuid()), Now: time.Now}
	}
	key := "SHA256:" + strings.Repeat("A", 43)
	err = stationperms.Change(path, uint32(os.Getuid()), func([]stationperms.Permission) []stationperms.Permission {
		return []stationperms.Permission{{Station: "desk", Key: key, Group: "services", Expires: "2030-12-31"}}
	})
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "control", "permission", "list", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{`"desk"`, `"services"`, `"service.restart"`, `"2030-12-31"`, `"not-coupled"`, key} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %s: %s", want, out)
		}
	}
	sameAsCommand(t, "host.control.permission.list", `{}`, "control", "permission", "list")
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run(t, "control", "permission", "list"); code != 1 || out != "" || !strings.Contains(errOut, "writable by root only") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}
