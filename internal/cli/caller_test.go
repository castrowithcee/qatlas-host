package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// acceptLocalRecords lets a host service take the entries of local functions of the class root.
func acceptLocalRecords(t *testing.T) *fakeService {
	t.Helper()
	return startFakeHostService(t, fakeHandlers{control.HostLocalCommand: func(json.RawMessage) any { return struct{}{} }})
}

func lastRequest(t *testing.T, svc *fakeService, command string) control.Request {
	t.Helper()
	svc.mu.Lock()
	defer svc.mu.Unlock()
	for i := len(svc.requests) - 1; i >= 0; i-- {
		if svc.requests[i].Command == command {
			return svc.requests[i]
		}
	}
	t.Fatalf("no %s request in %v", command, svc.calls)
	return control.Request{}
}

func TestRequestsClaimSudoAccountTerminalAndAgent(t *testing.T) {
	svc := startFakeService(t, fakeHandlers{control.StatusCommand: statusWith(nil)})
	t.Setenv("SUDO_UID", "1000")
	for _, tc := range []struct {
		args     []string
		terminal bool
		agent    bool
	}{
		{[]string{"status"}, false, false},
		{[]string{"--agent", "status"}, false, true},
	} {
		useControllingTerminal(t, tc.terminal)
		run(t, tc.args...)
		req := lastRequest(t, svc, control.StatusCommand)
		if req.SudoUID != 1000 || req.Terminal == nil || *req.Terminal != tc.terminal || req.Agent != tc.agent || req.Origin != control.OriginCLI {
			t.Errorf("%v: request = %+v", tc.args, req)
		}
	}
	useControllingTerminal(t, true)
	run(t, "status")
	if req := lastRequest(t, svc, control.StatusCommand); req.Terminal == nil || !*req.Terminal {
		t.Errorf("with a terminal: request = %+v", req)
	}
	t.Setenv("SUDO_UID", "-5")
	run(t, "status")
	if req := lastRequest(t, svc, control.StatusCommand); req.SudoUID != 0 {
		t.Errorf("an invalid SUDO_UID was taken: %+v", req)
	}
}

func TestHookAddLeavesAnEntryOfALocalChange(t *testing.T) {
	hookFixture(t, map[string]string{"web": "webhook"})
	t.Setenv("SUDO_UID", "1000")
	useControllingTerminal(t, false)
	host := acceptLocalRecords(t)
	addHook(t, "web")
	req := lastRequest(t, host, control.HostLocalCommand)
	var args control.HostLocalArgs
	if err := json.Unmarshal(req.Args, &args); err != nil || args.Action != control.LocalHookAdd || args.Result != control.HostResultApplied {
		t.Fatalf("args = %s, %v", req.Args, err)
	}
	if req.SudoUID != 1000 || req.Terminal == nil || *req.Terminal {
		t.Errorf("request = %+v", req)
	}
	if strings.Contains(string(req.Args), "web") {
		t.Errorf("the entry names the stack: %s", req.Args)
	}
}

func TestALocalChangeStandsWhenTheHostServiceCannotRecordIt(t *testing.T) {
	hookFixture(t, map[string]string{"web": "webhook"})
	_, _, stderr := addHook(t, "web")
	if !strings.Contains(stderr, "warning: the change is not in the action log: the host service is not running") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestHookRemoveLeavesAnEntry(t *testing.T) {
	hookFixture(t, map[string]string{"web": "webhook"})
	host := acceptLocalRecords(t)
	id, _, _ := addHook(t, "web")
	if code, _, stderr := run(t, "hook", "remove", id, "--yes"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if n := host.count(control.HostLocalCommand); n != 2 {
		t.Fatalf("entries = %d", n)
	}
}

func TestAuditShowsWhatTheClientClaimedAndLeavesOldEntriesEmpty(t *testing.T) {
	startHost(t, true)
	t.Setenv("SUDO_UID", "1000")
	useControllingTerminal(t, false)
	run(t, "--agent", "audit")
	_, stdout, _ := run(t, "audit", "--output", "json", "--action", "log.read", "--limit", "1")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("rows %q: %v", stdout, err)
	}
	if r := rows[0]; r["sudo_uid"] != 1000.0 || r["terminal"] != false || r["agent"] != true {
		t.Fatalf("row = %v", r)
	}
	row := hostAuditRow(control.HostLogEntry{Action: "log.read", Result: "success"})
	for _, k := range []string{"sudo_uid", "terminal", "agent"} {
		if _, ok := row[k]; ok {
			t.Errorf("an entry without claims shows %s", k)
		}
	}
}

// localArgs decodes the arguments of the last host.local request.
func localArgs(t *testing.T, req control.Request) control.HostLocalArgs {
	t.Helper()
	var args control.HostLocalArgs
	if err := json.Unmarshal(req.Args, &args); err != nil {
		t.Fatalf("args = %s, %v", req.Args, err)
	}
	return args
}

func TestSourceSecureLeavesAnEntryOfAFolderPermissionChange(t *testing.T) {
	useFolderHost(t)
	tree := newPermTree(t)
	shareGit(t, tree)
	startFakeService(t, secureHandlers(tree.dir))
	host := acceptLocalRecords(t)
	useStdin(t, strings.NewReader(""))
	if code, _, stderr := run(t, "source", "secure", tree.dir, "--yes"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if args := localArgs(t, lastRequest(t, host, control.HostLocalCommand)); args.Action != control.LocalFolderPermissions || args.Result != control.HostResultApplied {
		t.Fatalf("args = %+v", args)
	}
}

func TestTheInterfaceRecordsAFolderPermissionChangeAsFromATerminal(t *testing.T) {
	useFolderHost(t)
	tree := newPermTree(t)
	shareGit(t, tree)
	host := acceptLocalRecords(t)
	ctx := client.WithCaller(client.WithOrigin(t.Context(), control.OriginTUI), true, false)
	if n, err := (tuiFolders{}).SecureGit(ctx, tree.dir); err != nil || n == 0 {
		t.Fatalf("changed %d, %v", n, err)
	}
	req := lastRequest(t, host, control.HostLocalCommand)
	if args := localArgs(t, req); args.Action != control.LocalFolderPermissions || args.Result != control.HostResultApplied {
		t.Fatalf("args = %+v", args)
	}
	if req.Origin != control.OriginTUI || req.Terminal == nil || !*req.Terminal || req.Agent {
		t.Fatalf("request = %+v", req)
	}
}

func TestAFailedLocalChangeIsRecordedAsFailed(t *testing.T) {
	hookFixture(t, map[string]string{"web": "webhook"})
	host := acceptLocalRecords(t)
	if code, _, _ := run(t, "hook", "remove", "no-such-hook", "--yes"); code == 0 {
		t.Fatal("removing an unknown hook passed")
	}
	if args := localArgs(t, lastRequest(t, host, control.HostLocalCommand)); args.Action != control.LocalHookRemove || args.Result != control.HostResultFailed {
		t.Fatalf("args = %+v", args)
	}
}
