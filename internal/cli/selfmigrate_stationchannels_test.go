package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// useStationChannelsHost is a host below root with the accounts of the control stations, the system deploy service
// and the instance of alice as an earlier release set them up. Its commands only make the folders of a rule.
func useStationChannelsHost(t *testing.T, root string) *[]string {
	t.Helper()
	ids := "root:x:0:0::/root:/bin/sh\nalice:x:1001:1001::/home/alice:/bin/sh\n"
	groups := "root:x:0:\nqhost:x:990:\n"
	for _, a := range []string{"qhost-control", "qhost-control-propose"} {
		ids += a + ":x:99:99::/var/lib/" + a + ":/bin/sh\n"
		groups += a + ":x:99:\n"
	}
	writeTestFile(t, filepath.Join(root, "etc/passwd"), ids)
	writeTestFile(t, filepath.Join(root, "etc/group"), groups)
	writeTestFile(t, filepath.Join(root, deploysetup.UnitPath()), "earlier unit\n")
	writeTestFile(t, filepath.Join(root, deploysetup.TemplatePath()), "earlier template\n")
	setUpInstances(t, root, "alice")
	commands := new([]string)
	old := deploySetup
	t.Cleanup(func() { deploySetup = old })
	deploySetup = deploySetupHost{euid: func() int { return 0 }, host: deploysetup.Host{Root: root, WaitNoRun: noWaitDeploy,
		Run: func(_ context.Context, name string, args ...string) error {
			*commands = append(*commands, name+" "+strings.Join(args, " "))
			if name == "systemd-tmpfiles" {
				return makeRuleFolders(root, args[1])
			}
			return nil
		}}}
	return commands
}

func TestAHostOfAnEarlierReleaseGetsTheStackChannelsOnce(t *testing.T) {
	root := t.TempDir()
	commands := useStationChannelsHost(t, root)
	steps := []transition{stationChannelsTransition}
	applied, err := runTransitions(context.Background(), root, steps, io.Discard)
	if err != nil || !slices.Equal(applied, []string{stationChannelsName}) {
		t.Fatalf("applied %v, %v", applied, err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, deploysetup.UnitPath())); string(got) != string(packaging.DeployUnit) {
		t.Errorf("unit %q", got)
	}
	for _, role := range []string{"read", "propose"} {
		for _, dir := range []string{"system", "rootless-alice"} {
			if info, err := os.Stat(filepath.Join(root, "run/qhost-stations", role, dir)); err != nil || !info.IsDir() {
				t.Errorf("%s/%s: %v", role, dir, err)
			}
		}
	}
	*commands = nil
	if applied, err := runTransitions(context.Background(), root, steps, io.Discard); err != nil || len(applied) != 0 || len(*commands) != 0 {
		t.Fatalf("second run: %v, %q, %v", applied, *commands, err)
	}
}

func TestTheStackChannelsAreTakenBackWithTheRun(t *testing.T) {
	root := t.TempDir()
	useStationChannelsHost(t, root)
	failing := invented("failing-step", func(context.Context, string) error { return os.ErrPermission })
	if _, err := runTransitions(context.Background(), root, []transition{stationChannelsTransition, failing}, io.Discard); err == nil {
		t.Fatal("the run stands")
	}
	for p, want := range map[string]string{deploysetup.UnitPath(): "earlier unit\n", deploysetup.TemplatePath(): "earlier template\n"} {
		if got, _ := os.ReadFile(filepath.Join(root, p)); string(got) != want {
			t.Errorf("%s = %q", p, got)
		}
	}
	for _, p := range []string{deploysetup.StationsTmpfilesConf, deploysetup.StationsDir} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s stays", p)
		}
	}
}

// The installer restarts the host service only, so the step after it restarts the deploy services, once.
func TestPostInstallRestartsTheDeployServicesThatGotTheirStackChannels(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	t.Setenv("TMPDIR", t.TempDir())
	commands := useStationChannelsHost(t, h.dir)
	old := transitions
	t.Cleanup(func() { transitions = old })
	transitions = []transition{stationChannelsTransition}
	restarts := func() (out []string) {
		for _, c := range *commands {
			if strings.Contains(c, "restart") && !strings.HasSuffix(c, ".socket") && !strings.HasSuffix(c, ".timer") {
				out = append(out, c)
			}
		}
		return out
	}
	if code, _, stderr := run(t, "update", "postinstall"); code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if want := []string{"systemctl try-restart qhost-deploy", "systemctl restart " + instanceOf(t, "alice").Unit()}; !slices.Equal(restarts(), want) {
		t.Fatalf("restarts %q, want %q", restarts(), want)
	}
	*commands = nil
	if code, _, stderr := run(t, "update", "postinstall"); code != 0 || len(restarts()) != 0 {
		t.Fatalf("repeat: code %d, restarts %q, stderr %q", code, restarts(), stderr)
	}
}
