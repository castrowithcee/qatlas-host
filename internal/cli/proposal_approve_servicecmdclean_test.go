package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// storageCleanHandlers answers the overview of a service and counts and answers its cleanup.
func storageCleanHandlers(cleanups *int) map[string]func(json.RawMessage) any {
	return map[string]func(json.RawMessage) any{
		control.StorageCommand: func(json.RawMessage) any {
			return control.StorageResult{Stores: []control.StorageInfo{
				{Key: "audit", Name: "Action log", SizeBytes: 5, Retention: control.StorageRetention{Seconds: 90 * 86400}},
				{Key: "service-log", Name: "Service log", Retention: control.StorageRetention{Seconds: 14 * 86400}},
				{Key: "metrics.db", Name: "Usage history", Retention: control.StorageRetention{Seconds: 48 * 3600}},
				{Key: "backups", Name: "Backups", Retention: control.StorageRetention{Detail: "per stack rules"}},
			}}
		},
		control.StorageCleanupCommand: func(json.RawMessage) any {
			*cleanups++
			return control.StorageCleanupResult{Stores: []control.StorageCleanupInfo{{Key: "audit", FreedBytes: 7},
				{Key: "service-log", FreedBytes: 3, Code: control.CodeNoSpace, Message: "too little space"}}}
		},
	}
}

func TestStorageCleanApproveShowsWhatIsDeletedAndCleansTheDeployServiceOnly(t *testing.T) {
	useFolderHost(t)
	var deployCleanups, hostCleanups int
	env := &serviceCmdApproveEnv{kind: control.ProposalKindStorageClean, content: control.ProposalStorageClean{}}
	startFakeService(t, env.handlers(storageCleanHandlers(&deployCleanups)))
	startFakeHostService(t, fakeHandlers{control.StorageCleanupCommand: func(json.RawMessage) any { hostCleanups++; return control.StorageCleanupResult{} }})
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", approveID, "--output", "json")
	if code != 0 || deployCleanups != 1 || hostCleanups != 0 || !env.result.Applied {
		t.Fatalf("code %d, deploy %d, host %d, result %+v, stdout %q, stderr %q", code, deployCleanups, hostCleanups, env.result, stdout, stderr)
	}
	mustContain(t, stderr, "Action log, keeps 90d", "Service log, keeps 14d", "deleted for good", "cannot be restored",
		"Backups, run history, notification channels and settings are not touched", "whole day files")
	for _, other := range []string{"Usage history", "per stack rules"} {
		if strings.Contains(stderr, other) {
			t.Errorf("the effect names %q, which this cleanup does not touch: %q", other, stderr)
		}
	}
	mustContain(t, stdout, `"freed_bytes"`, "10", "audit=7B", "too little space")
}

func TestHostStorageCleanApproveCleansTheHostServiceOnly(t *testing.T) {
	useFolderHost(t)
	var deployCleanups, hostCleanups int
	startFakeService(t, fakeHandlers{control.StorageCleanupCommand: func(json.RawMessage) any { deployCleanups++; return control.StorageCleanupResult{} }})
	env := &serviceCmdApproveEnv{id: demoHostApproveID, kind: control.ProposalKindHostStorageClean, content: control.ProposalStorageClean{}}
	startFakeHostService(t, env.handlers(storageCleanHandlers(&hostCleanups)))
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", demoHostApproveID, "--output", "json")
	if code != 0 || deployCleanups != 0 || hostCleanups != 1 || !env.result.Applied {
		t.Fatalf("code %d, deploy %d, host %d, result %+v, stderr %q", code, deployCleanups, hostCleanups, env.result, stderr)
	}
	mustContain(t, stderr, "Usage history, keeps 2d", "compacted afterwards", "deleted for good")
	if strings.Contains(stderr, "Service log, keeps") {
		t.Errorf("the effect names a store of a deploy service: %q", stderr)
	}
}

func TestStorageCleanApproveDeclineAndChangedProposalCleanNothing(t *testing.T) {
	useFolderHost(t)
	var cleanups int
	env := &serviceCmdApproveEnv{kind: control.ProposalKindStorageClean, content: control.ProposalStorageClean{}}
	startFakeService(t, env.handlers(storageCleanHandlers(&cleanups)))
	useTerminalStdin(t, "n\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || cleanups != 0 || strings.Contains(env.history(), "approve") {
		t.Fatalf("declined: code %d, cleanups %d", code, cleanups)
	}
	env.showN = 0
	env.fingerprint = func(n int) string { return map[bool]string{true: "fp-one", false: "fp-two"}[n == 1] }
	useTerminalStdin(t, "y\n")
	if code, _, _ := run(t, "proposal", "approve", approveID); code == 0 || cleanups != 0 {
		t.Fatalf("changed: code %d, cleanups %d", code, cleanups)
	}
}

// useHookReceiver makes a host below a temporary root and sets the receiver up when unit is not empty. The runner
// records what it is asked to run.
func useHookReceiver(t *testing.T, unit []byte) *[]string {
	t.Helper()
	root := t.TempDir()
	var ran []string
	old := deploySetup
	deploySetup = deploySetupHost{euid: func() int { return 0 }, host: deploysetup.Host{Root: root, WaitNoRun: noWaitDeploy,
		Run: func(_ context.Context, name string, args ...string) error {
			ran = append(ran, name+" "+strings.Join(args, " "))
			return nil
		}}}
	t.Cleanup(func() { deploySetup = old })
	if unit != nil {
		for path, content := range map[string][]byte{deploysetup.HookUnitPath(): unit,
			deploysetup.HookConfigPath: []byte(`{"version":1,"listen":"127.0.0.1:8099","hooks":[]}`)} {
			full := filepath.Join(root, path)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, content, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return &ran
}

func hookRefreshEnv(t *testing.T) *serviceCmdApproveEnv {
	useFolderHost(t)
	startFakeService(t, fakeHandlers{})
	env := &serviceCmdApproveEnv{id: demoHostApproveID, kind: control.ProposalKindHookRefresh, content: control.ProposalHookRefresh{}}
	startFakeHostService(t, env.handlers(nil))
	return env
}

func TestHookRefreshApproveShowsTheReceiverAndRefreshesItLikeTheCommand(t *testing.T) {
	env := hookRefreshEnv(t)
	ran := useHookReceiver(t, packaging.HookUnit)
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", demoHostApproveID, "--output", "json")
	if code != 0 || !env.result.Applied || len(*ran) != 1 || (*ran)[0] != "systemctl restart qhost-hook.service" {
		t.Fatalf("code %d, ran %v, result %+v, stdout %q, stderr %q", code, *ran, env.result, stdout, stderr)
	}
	mustContain(t, stderr, "listens on 127.0.0.1:8099, 0 hooks", "not reachable for a moment", "Hooks, secrets and the address stay as they are")
	mustContain(t, stdout, `"unit_written"`, `"restarted"`, "true")
}

func TestHookRefreshApproveRefusesWithoutAReceiverAndWithoutRoot(t *testing.T) {
	env := hookRefreshEnv(t)
	ran := useHookReceiver(t, nil)
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", demoHostApproveID)
	if code == 0 || len(*ran) != 0 || strings.Contains(env.history(), "approve") || !strings.Contains(stderr, "not set up") {
		t.Fatalf("not set up: code %d, ran %v, stderr %q", code, *ran, stderr)
	}
	ran = useHookReceiver(t, packaging.HookUnit)
	deploySetup.euid = func() int { return 1000 }
	useTerminalStdin(t, "y\n")
	if code, _, stderr := run(t, "proposal", "approve", demoHostApproveID); code == 0 || len(*ran) != 0 || !strings.Contains(stderr, "needs root") {
		t.Fatalf("no root: code %d, ran %v, stderr %q", code, *ran, stderr)
	}
}

func TestAgentAsRootNamesTheKindsOfCleanupAndRefresh(t *testing.T) {
	asEuid(t, 0)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"storage", "clean", "--yes", "--agent"}, "--kind host-storage-clean"},
		{[]string{"storage", "clean", "--engine", "system", "--yes", "--agent"}, "With --engine the kind is storage-clean"},
		{[]string{"hook-service", "refresh", "--agent"}, "--kind hook-service-refresh"},
	} {
		code, _, stderr := run(t, tc.args...)
		if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: code %d, stderr %q", tc.args, code, stderr)
		}
	}
}
