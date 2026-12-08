package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const (
	hookRemoveHashA = `"sha256:` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `"`
	hookRemoveHashB = `"sha256:` + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" + `"`
)

// hookRemoveEnv sets up a receiver with the given hooks of the stack web and a host service that keeps a proposal
// to remove the hook h-0a1b2c3d.
func hookRemoveEnv(t *testing.T, hooks string) (*serviceCmdApproveEnv, string) {
	t.Helper()
	useFolderHost(t)
	startFakeService(t, fakeHandlers{})
	useHookReceiver(t, packaging.HookUnit)
	deploySetup.host.Chown = func(string, int, int) error { return nil }
	path := filepath.Join(deploySetup.host.Root, deploysetup.HookConfigPath)
	cfg := `{"version":2,"listen":"127.0.0.1:8099","hooks":[` + hooks + `]}`
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	// The write hands the file to the group of the receiver, which it reads from the group database.
	if err := os.MkdirAll(filepath.Join(deploySetup.host.Root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deploySetup.host.Root, "etc/group"), []byte("qhost-hook:x:995:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &serviceCmdApproveEnv{id: demoHostApproveID, kind: control.ProposalKindHookRemove,
		content: control.ProposalHookRemove{ID: "h-0a1b2c3d", Stack: "web", Instance: "system"}}
	startFakeHostService(t, env.handlers(nil))
	return env, path
}

func hookEntry(id, stack, hash string) string {
	return `{"id":"` + id + `","stack":"` + stack + `","instance":"system","hash":` + hash + `}`
}

func TestHookRemoveApproveWarnsAndRemovesOnlyThatHook(t *testing.T) {
	env, path := hookRemoveEnv(t, hookEntry("h-0a1b2c3d", "web", hookRemoveHashA)+","+hookEntry("h-11111111", "web", hookRemoveHashB))
	useTerminalStdin(t, "y\n")
	code, stdout, stderr := run(t, "proposal", "approve", demoHostApproveID, "--output", "json")
	if code != 0 || !env.result.Applied {
		t.Fatalf("code %d, result %+v, stdout %q, stderr %q", code, env.result, stdout, stderr)
	}
	mustContain(t, oneLine(stderr), "webhook: h-0a1b2c3d", "stack: web", "WARNING: the secret address of this webhook stops working for the stack web; 1 other webhook(s)", "cannot be brought back")
	mustContain(t, stdout, `"removed"`, "true", "h-0a1b2c3d")
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), "h-0a1b2c3d") || !strings.Contains(string(raw), "h-11111111") {
		t.Fatalf("configuration %q, %v", raw, err)
	}
	if strings.Contains(stderr+stdout, "aaaaaaaa") {
		t.Fatalf("a hash appears: %q %q", stderr, stdout)
	}
}

func TestHookRemoveApproveWarnsThatTheStackKeepsNoWebhook(t *testing.T) {
	_, _ = hookRemoveEnv(t, hookEntry("h-0a1b2c3d", "web", hookRemoveHashA))
	useTerminalStdin(t, "y\n")
	code, _, stderr := run(t, "proposal", "approve", demoHostApproveID)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	mustContain(t, oneLine(stderr), "WARNING: the stack web has no other webhook: afterwards a call can no longer make qhost check it at once or update it in automatic mode.")
}

func TestHookRemoveApproveRefusesAGoneOrAnotherHookAndADecline(t *testing.T) {
	for name, hooks := range map[string]string{
		"gone":          hookEntry("h-11111111", "web", hookRemoveHashB),
		"other stack":   hookEntry("h-0a1b2c3d", "db", hookRemoveHashA),
		"receiver none": "",
	} {
		t.Run(name, func(t *testing.T) {
			env, path := hookRemoveEnv(t, hooks)
			before, _ := os.ReadFile(path)
			useTerminalStdin(t, "y\n")
			code, _, stderr := run(t, "proposal", "approve", demoHostApproveID)
			after, _ := os.ReadFile(path)
			if code == 0 || strings.Contains(env.history(), "approve") || !strings.Contains(stderr, "nothing was applied") || string(before) != string(after) {
				t.Fatalf("code %d, order %q, stderr %q", code, env.history(), stderr)
			}
		})
	}
	env, path := hookRemoveEnv(t, hookEntry("h-0a1b2c3d", "web", hookRemoveHashA))
	useTerminalStdin(t, "n\n")
	run(t, "proposal", "approve", demoHostApproveID)
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), "h-0a1b2c3d") || strings.Contains(env.history(), "approve") {
		t.Fatalf("a declined approval changed something: %q, %q", raw, env.history())
	}
}

func TestAgentAsRootNamesTheKindOfTheHookRemoveCommand(t *testing.T) {
	asEuid(t, 0)
	code, _, stderr := run(t, "hook", "remove", "h-0a1b2c3d", "--yes", "--agent")
	if code != 1 || !strings.Contains(stderr, "agent-as-root") || !strings.Contains(stderr, "--kind hook-remove") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}
