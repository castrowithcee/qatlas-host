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
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// demoStep is an invented reversible change with the deadline after, 0 for none.
func demoStep(id string, after time.Duration) hostchange.Definition {
	plan := hostchange.Plan{Sentence: "Run " + id + ".", Commands: []hostchange.Command{{Argv: []string{"demo-set", id, "x"}}}, RevertAfter: after,
		Capture: func(context.Context) (json.RawMessage, error) { return json.RawMessage(`{}`), nil }}
	return hostchange.Definition{ID: id, Plan: func([]string, []byte) (hostchange.Plan, error) { return plan, nil },
		Inverse: func(json.RawMessage) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Back.", Commands: plan.Commands}, nil
		}}
}

// useSSHSteps gives the base layer a profile that hardens SSH, moves its port with a deadline and then wants a later step.
func useSSHSteps(t *testing.T) *changeFixture {
	t.Helper()
	f := newChangeFixture(t, 0)
	changeEnv.unitDir = t.TempDir()
	reg := hostchange.NewRegistry()
	for id, after := range map[string]time.Duration{hostchange.ActionSSHHarden: 0, hostchange.ActionSSHPort: hostchange.SSHPortRevertAfter, "demo.later": 0} {
		if err := reg.Register(demoStep(id, after)); err != nil {
			t.Fatal(err)
		}
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, profile.LayerBase.File()), []byte("format: 1\nssh: {harden: true, port: 40222}\nupdates: {automatic: true}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	oldDir, oldEnv := profileDir, profileEnvOf
	t.Cleanup(func() { profileDir, profileEnvOf = oldDir, oldEnv })
	profileDir = func() string { return root }
	profileEnvOf = func() profile.Env {
		return profile.Env{Root: true, SSH: func(context.Context) (profile.SSHPlanner, error) {
			return func(w profile.SSHWant) (profile.SSHNeed, error) {
				return profile.SSHNeed{Differences: []string{profile.SSHNotHardened}, Steps: []profile.Step{{Action: hostchange.ActionSSHHarden},
					{Action: hostchange.ActionSSHPort, Args: []string{"40222"}}}}, nil
			}, nil
		}, Updates: func(context.Context) (pkgmgr.AutoUpdates, error) { return pkgmgr.AutoUpdates{Supported: true}, nil },
			SetUpUpdates: func(context.Context, pkgmgr.AutoUpdates) (profile.Step, error) {
				return profile.Step{Action: "demo.later"}, nil
			}}
	}
	return f
}

// applyRan runs profile apply and checks its exit code, what it says and that the later step did not run.
func (f *changeFixture) applyRan(t *testing.T, code int, args []string, want ...string) (out string) {
	t.Helper()
	got, out, errOut := run(t, append([]string{"profile", "apply"}, args...)...)
	if got != code {
		t.Fatalf("%q: code %d, out %q, err %q", args, got, out, errOut)
	}
	for _, w := range want {
		if !strings.Contains(errOut, w) {
			t.Errorf("%q does not say %q: %q", args, w, errOut)
		}
	}
	if strings.Contains(errOut, "Run demo.later.") || strings.Contains(strings.Join(f.w.calls, "|"), "demo.later") {
		t.Errorf("%q shows or runs the step that waits: %q, calls %q", args, errOut, f.w.calls)
	}
	return out
}

func TestProfileApplyEndsAtANewSSHPortUntilItIsConfirmed(t *testing.T) {
	f := useSSHSteps(t)
	f.applyRan(t, 2, nil, "within 10m0s, the root helper takes the change back", "The steps after it (1) wait")
	f.applyRan(t, 2, []string{"--confirm", "--revert-after", "10s"}, "between 1m0s and 24h0m0s")
	if len(f.w.calls) != 0 {
		t.Fatalf("something ran before the confirmation: %q", f.w.calls)
	}
	out := f.applyRan(t, 0, []string{"--confirm", "--revert-after", "1m", "--output", "json"}, "'sudo qhost host confirm ", "The steps after it (1) wait")
	if strings.Count(out, `"applied"`) != 2 || !strings.Contains(out, `"revert_at":"2030-01-02T03:05:`) {
		t.Errorf("out %q", out)
	}
	if orders, _ := filepath.Glob(filepath.Join(changeEnv.unitDir, "qhost-revert-*.timer")); len(orders) != 1 {
		t.Errorf("orders %q, want only that of the port", orders)
	}
	f.applyRan(t, 1, []string{"updates", "--confirm"}, "waits for its confirmation")
}

func TestProfileCompareNamesTheInputOfAStep(t *testing.T) {
	_, steps := useDrift(t, 0)
	(*steps)[0].Keys, (*steps)[0].Password = []string{"demo-key"}, true
	_, out, _ := run(t, "profile", "compare", "--output", "json")
	if out = strings.Join(strings.Fields(out), ""); !strings.Contains(out, `"keys":["demo-key"],"password":true`) {
		t.Fatalf("out %q", out)
	}
}
