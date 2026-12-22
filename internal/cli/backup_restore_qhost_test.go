package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// useRestoreAction replaces the registry by one with the action id and returns what it was asked to do. It fails with
// the secret in its message, as a careless action could.
func useRestoreAction(t *testing.T, id string, secret bool) (args *[]string, got *[]byte) {
	t.Helper()
	args, got = new([]string), new([]byte)
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: id, WantsSecret: secret, Plan: func(a []string, s []byte) (hostchange.Plan, error) {
		*args, *got = a, s
		return hostchange.Plan{}, errors.New("no " + string(s))
	}}); err != nil {
		t.Fatal(err)
	}
	old := changeEnv
	t.Cleanup(func() { changeEnv = old })
	changeEnv = changeEnvironment{registry: func() *hostchange.Registry { return reg }, journalDir: filepath.Join(t.TempDir(), "host", "journal"),
		ownerUID: os.Getuid(), now: time.Now, sudoUID: func() int { return 1000 }, record: func(hostchange.AuditEntry) error { return nil }}
	return args, got
}

func TestBackupRestoreQhostAsksForTheVaultOnlyWhenItIsTakenAndNeverShowsTheSecret(t *testing.T) {
	useHostFixture(t, 0)
	old := restoreQhost
	t.Cleanup(func() { restoreQhost = old })
	restoreQhost = func(context.Context, string, string) ([]hostchange.RestoreCheck, error) {
		return []hostchange.RestoreCheck{{ID: hostchange.RestoreQhostState, Kind: "state", Notes: []string{"replaces 2 channels"}},
			{ID: hostchange.RestoreQhostVault, Kind: "vault"}, {ID: hostchange.RestoreQhostMetrics, Kind: "metrics", Off: true}}, nil
	}
	pass := inventedPassphrase()
	command := []string{"backup", "restore-qhost", "disk", "0123abcd"}

	useVaultTerminal(t, true) // no secret is ready, so asking for one fails the test
	code, stdout, stderr := run(t, append(command, "--output", "json")...)
	if code != 2 || !strings.Contains(stdout, "replaces 2 channels") {
		t.Errorf("unconfirmed: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	args, got := useRestoreAction(t, hostchange.ActionBackupRestoreQhost, true)
	if run(t, append(command, "--skip", hostchange.RestoreQhostVault, "--confirm")...); slices.Contains(*args, hostchange.RestoreQhostVault) || len(*got) != 0 {
		t.Errorf("without the vault: %q, secret of %d bytes", *args, len(*got))
	}

	for flag, want := range map[string]hostchange.RestoreVaultInput{"": {Passphrase: pass}, "--recovery-key": {RecoveryKey: pass}} {
		useVaultTerminal(t, true, pass)
		line := append(slices.Clone(command), "--confirm")
		if flag != "" {
			line = append(line, flag)
		}
		code, stdout, stderr := run(t, line...)
		var in hostchange.RestoreVaultInput
		if err := json.Unmarshal(*got, &in); err != nil || in != want {
			t.Errorf("%s: the action got another input (%v)", flag, err)
		}
		if code == 0 || strings.Contains(stdout+stderr, pass) || slices.Contains(*args, pass) {
			t.Errorf("%s: code %d, or the secret shows: %q %q %q", flag, code, stdout, stderr, *args)
		}
	}
}

func TestEveryConfigurationFileOfQhostHasAReader(t *testing.T) {
	root := t.TempDir()
	def, ok := hostchange.Default().Lookup(hostchange.ActionBackupRestoreQhost)
	if !ok {
		t.Fatal("the action is not registered")
	}
	for _, p := range []string{"/etc/qhost/schedule.json", "/etc/qhost/areas.json", "/etc/qhost/network.json", "/etc/qhost/port-reasons.json", "/etc/qhost/security.json",
		"/etc/qhost/profile/base.yaml", "/etc/qhost/profile/base.origin.json", "/etc/qhost/profile/role.yaml", "/etc/qhost/profile/deviation.origin.json",
		"/etc/qhost-deploy/window.json", "/etc/qhost-deploy/backup.json", "/etc/qhost-deploy/display-name.json"} {
		full := filepath.Join(root, p)
		if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o755), os.WriteFile(full, []byte("[1"), 0o644)); err != nil {
			t.Fatal(err)
		}
		if err := (qhostRestorer{}).CheckConfig(root, p); err == nil || strings.Contains(err.Error(), "no reader") {
			t.Errorf("%s with damaged content: %v", p, err)
		}
	}
	for _, p := range []string{"/etc/qhost/recipes.json", "/etc/qhost/vpn.json", "/etc/qhost/backup.json", "/etc/qhost/other.json"} {
		var arg *hostchange.ArgumentError
		if _, err := def.Plan([]string{"disk", "0123abcd", p}, nil); !errors.As(err, &arg) {
			t.Errorf("%s can be taken over: %v", p, err)
		}
	}
}

func TestRestoreDeployBindsASourceWithStoppedStacks(t *testing.T) {
	d := useFolderHost(t)
	engineHost(t, d)
	dir := filepath.Join(t.TempDir(), "stacks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	pinned, kind := true, control.SourceCaseLocal
	fake := startFakeService(t, fakeHandlers{
		control.StatusCommand: statusWith(nil),
		control.SourceInspectCommand: func(raw json.RawMessage) any {
			return inspectWith(control.SourceInspectResult{Case: kind, Reason: "no", Fix: "way"})(raw)
		},
		control.SourceAddCommand: func(json.RawMessage) any { return control.SourceAddResult{} },
		control.RepoProbeCommand: func(json.RawMessage) any {
			return control.RepoProbeResult{Host: "git.example.org", Fingerprint: "SHA256:made-up", Pinned: pinned}
		},
		control.RepoSetCommand: func(json.RawMessage) any { return control.RepoSetResult{} },
	})
	bind := func(url string) error {
		return deployRestorer{}.Bind(context.Background(), control.EngineSystem, hostchange.DeploySource{Path: dir, URL: url})
	}
	url := strings.Join([]string{"git", "git.example.org:own.git"}, "@")
	if err := errors.Join(bind(""), bind(url)); err != nil {
		t.Fatal(err)
	}
	for _, req := range fake.requests {
		if (req.Command == control.SourceAddCommand || req.Command == control.RepoSetCommand) && !strings.Contains(string(req.Args), `"stopped":true`) {
			t.Errorf("%s would start the stacks: %s", req.Command, req.Args)
		}
	}
	bound := fake.count(control.SourceAddCommand) + fake.count(control.RepoSetCommand)
	pinned = false
	if err := bind(url); err == nil || !strings.Contains(err.Error(), "SHA256:made-up") {
		t.Errorf("a git server nobody confirmed: %v", err)
	}
	for _, c := range []string{control.SourceCaseReject, control.SourceCaseFiles, control.SourceCaseEmpty} {
		if kind = c; bind("") == nil {
			t.Errorf("a folder of the case %s was bound", c)
		}
	}
	if err := (deployRestorer{}).Bind(context.Background(), control.EngineSystem, hostchange.DeploySource{Path: dir + "-gone"}); err == nil || !strings.Contains(err.Error(), "restore-data") {
		t.Errorf("a missing folder: %v", err)
	}
	if n := fake.count(control.SourceAddCommand) + fake.count(control.RepoSetCommand); bound != 2 || n != bound {
		t.Errorf("%d calls bound a folder, then %d", bound, n)
	}
}

func TestBackupRestoreStacksTakesTheStoppedStacksOnly(t *testing.T) {
	useHostFixture(t, 0)
	d := useFolderHost(t)
	engineHost(t, d)
	startFakeService(t, fakeHandlers{control.StatusCommand: func(json.RawMessage) any {
		return control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{{Name: "shop"}, {Name: "mail", Deployed: "0123abc"}, {Name: "past", Removed: true}}}}
	}})
	data, _ := json.Marshal(hostdescription.Description{Format: 1, Needs: hostdescription.Needs{Stacks: []hostdescription.StackLoad{{Engine: "system", Stack: "wiki"}}}})
	useCompare(t, hostchange.SnapshotRecord{Description: data}, nil)
	args, _ := useRestoreAction(t, hostchange.ActionBackupRestoreStacks, false)
	code, stdout, stderr := run(t, "backup", "restore-stacks", "disk", "0123abcd", "--output", "json")
	for _, want := range []string{"stack:system/shop", "REPLACES its data", "stack:system/wiki", "restore-deploy first"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("code %d, stdout lacks %q: %q %q", code, want, stdout, stderr)
		}
	}
	if strings.Contains(stdout, "past") {
		t.Errorf("a stack that left its source is offered: %q", stdout)
	}
	run(t, "backup", "restore-stacks", "disk", "0123abcd", "--confirm")
	if want := []string{"disk", "0123abcd", "stack:system/shop"}; !slices.Equal(*args, want) {
		t.Errorf("the action got %q, want %q", *args, want)
	}
}
