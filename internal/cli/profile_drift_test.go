package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// useDrift gives the base layer a profile that wants automatic updates on an invented host that has them off. The
// planned step is a change that runs in a temporary folder: it removes the profile of the layer role.
func useDrift(t *testing.T, uid int) (root string, steps *[]profile.Step) {
	t.Helper()
	root = t.TempDir()
	dir := filepath.Join(root, profile.Dir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for layer, text := range map[profile.Layer]string{profile.LayerBase: "format: 1\nupdates: {automatic: true}\n", profile.LayerRole: "format: 1\nfirewall: {ports: []}\n"} {
		if err := os.WriteFile(filepath.Join(dir, layer.File()), []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	newChangeFixture(t, uid)
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterProfileActions(reg, hostchange.ProfileHost{Root: root}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry, changeEnv.exec = func() *hostchange.Registry { return reg }, hostchange.SystemExecutor{}
	oldDir, oldEnv := profileDir, profileEnvOf
	t.Cleanup(func() { profileDir, profileEnvOf = oldDir, oldEnv })
	profileDir = func() string { return dir }
	steps = &[]profile.Step{{Action: hostchange.ActionProfileUnassign, Args: []string{"role"}}}
	profileEnvOf = func() profile.Env {
		return profile.Env{Updates: func(context.Context) (pkgmgr.AutoUpdates, error) {
			return pkgmgr.AutoUpdates{Supported: len(*steps) > 0}, nil
		}, SetUpUpdates: func(context.Context, pkgmgr.AutoUpdates) (profile.Step, error) { return (*steps)[0], nil }}
	}
	return root, steps
}

func TestProfileCompareListsDifferencesWithTheirSteps(t *testing.T) {
	useDrift(t, 1000)
	code, out, errOut := run(t, "profile", "compare", "--output", "json")
	out = strings.ReplaceAll(strings.ReplaceAll(out, " ", ""), "\n", "")
	if code != 0 || !strings.Contains(out, `"status":"differs"`) || !strings.Contains(out, `"steps":[{"action":"profile.unassign","args":["role"]}]`) ||
		!strings.Contains(out, `"status":"not-supported-yet"`) {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
	if _, table, _ := run(t, "profile", "compare", "--output", "table"); !strings.Contains(table, "profile.unassign role") {
		t.Errorf("table:\n%s", table)
	}
}

func TestProfileApplyNeedsRootAndAConfirmationAndRunsTheSteps(t *testing.T) {
	useDrift(t, 1000)
	if code, _, errOut := run(t, "profile", "apply", "--confirm"); code == 0 || !strings.Contains(errOut, "must run as root") {
		t.Fatalf("without root: code %d, err %q", code, errOut)
	}
	root, steps := useDrift(t, 0)
	target := filepath.Join(root, profile.Dir, "role.yaml")
	if code, _, errOut := run(t, "profile", "apply"); code != 2 || !strings.Contains(errOut, "These commands run as root") {
		t.Fatalf("preview: code %d, err %q", code, errOut)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("the preview changed the host: %v", err)
	}
	if code, _, errOut := run(t, "profile", "apply", "recipes", "--confirm"); code == 0 || !strings.Contains(errOut, "no such building block") {
		t.Fatalf("absent block: code %d, err %q", code, errOut)
	}
	code, out, errOut := run(t, "profile", "apply", "updates", "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(out, "applied") || !strings.Contains(out, "journal_id") {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("the step did not run: %v", err)
	}
	*steps = nil
	code, out, errOut = run(t, "profile", "apply", "--output", "json")
	if code != 0 || strings.Contains(out, "applied") || !strings.Contains(errOut, "updates stays as it is") {
		t.Fatalf("a difference without a step: code %d, out %q, err %q", code, out, errOut)
	}
}
