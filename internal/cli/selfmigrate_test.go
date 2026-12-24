package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

// useTestTransition registers one transition that writes a marker below the root and counts its runs.
func useTestTransition(t *testing.T, fail error) (marker string, applied *int) {
	t.Helper()
	applied = new(int)
	old := transitions
	t.Cleanup(func() { transitions = old })
	transitions = []transition{{
		name: "invented-marker",
		done: func(_ context.Context, root string) (bool, error) {
			_, err := os.Lstat(filepath.Join(root, "invented-marker"))
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return err == nil, err
		},
		apply: func(_ context.Context, root string) error {
			if fail != nil {
				return fail
			}
			*applied++
			return os.WriteFile(filepath.Join(root, "invented-marker"), []byte("applied\n"), 0o644)
		},
	}}
	return "invented-marker", applied
}

func TestSelfUpdateRunsTheTransitionStepOnceWithThePreviousVersion(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0", true)
	code, stdout, stderr := run(t, "update", "--yes", "--confirm")
	if code != 0 {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got := h.steps(t); !slices.Equal(got, []string{"update migrate v0.1.0"}) {
		t.Fatalf("transition steps = %q, want one with the previous version", got)
	}
	if got := h.restarted(); !slices.Equal(got, []string{"qhost", "qhost-deploy"}) {
		t.Fatalf("restarted = %q", got)
	}
	if got := selfUpdate.client().TransitionArgs; !slices.Equal(got, []string{"update", "migrate"}) {
		t.Fatalf("TransitionArgs = %q", got)
	}
}

func TestMigrateWithThePreviousVersionRunsTheTransitionsAndARepeatChangesNothing(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	marker, applied := useTestTransition(t, nil)
	code, _, stderr := run(t, "update", "migrate", "v0.1.0")
	if code != 0 || *applied != 1 || !strings.Contains(stderr, "transition invented-marker: applied\n") {
		t.Fatalf("code %d, applied %d, stderr %q", code, *applied, stderr)
	}
	if _, err := os.Stat(filepath.Join(h.dir, marker)); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "update", "migrate", "--output", "json")
	if code != 0 || *applied != 1 || !strings.Contains(stderr, "transition invented-marker: already recorded\n") {
		t.Fatalf("repeat: code %d, applied %d, stderr %q", code, *applied, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil || got["transitions"] != float64(1) || got["applied"] != "" {
		t.Fatalf("repeat: stdout %q, %v", stdout, err)
	}
	if code, _, _ := run(t, "update", "migrate", "v0.1.0", "v0.0.9"); code == 0 {
		t.Fatal("two arguments were accepted")
	}
}

func TestSelfUpdateWarnsWhenTheTransitionsFail(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0", "v0.2.0"), signer, "v0.1.0")
	if err := os.WriteFile(h.exe+".fail", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, "update", "--yes", "--confirm")
	if code != 0 || !strings.Contains(stderr, "transitions of the new release did not all run") ||
		!strings.Contains(stderr, "Run 'sudo qhost update migrate' to retry.") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if !strings.HasSuffix(h.program(t), "# new program v0.2.0\n") || !slices.Equal(h.restarted(), []string{"qhost"}) {
		t.Fatalf("program %q, restarted %q", h.program(t), h.restarted())
	}
}

func TestMigrateEndsWithTheRevertCodeAfterARunThatWasTakenBackAndNamesTheDoctor(t *testing.T) {
	signer := releasetest.NewSigner(t)
	useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	useTestTransition(t, errors.New("invented failure"))
	code, _, stderr := run(t, "update", "migrate")
	if code != selfupdate.ExitTransitionReverted || !strings.Contains(stderr, "transition invented-marker failed: apply: invented failure") ||
		!strings.Contains(stderr, "the run was taken back") || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

// useInventedTransitions lets 'update migrate' run list below a temporary root, which it returns.
func useInventedTransitions(t *testing.T, list ...transition) string {
	t.Helper()
	root := useMigrateHost(t)
	transitions = list
	return root
}

func invented(name string, apply func(ctx context.Context, root string) error) transition {
	return transition{name: name, done: func(context.Context, string) (bool, error) { return false, nil }, apply: apply}
}

var errInvented = errors.New("invented failure")

func failing(context.Context, string) error { return errInvented }

func TestMigrateBacksUpEachTransitionAndALaterFailureTakesTheWholeRunBack(t *testing.T) {
	undone := false
	first := invented("first-step", func(ctx context.Context, root string) error {
		onUndo(ctx, func(context.Context) error { undone = true; return nil })
		if err := os.WriteFile(filepath.Join(root, "etc/invented.conf"), []byte("after\n"), 0o644); err != nil {
			return err
		}
		return os.Chmod(filepath.Join(root, "var/lib/invented"), 0o700)
	})
	first.paths = func(context.Context, string) ([]string, []string) {
		return []string{"/etc/invented.conf"}, []string{"/var/lib/invented"}
	}
	root := useInventedTransitions(t, first, invented("second-step", failing))
	writeTestFile(t, filepath.Join(root, "etc/invented.conf"), "before\n")
	writeTestFile(t, filepath.Join(root, "var/lib/invented/state"), "kept\n")
	if err := os.Chmod(filepath.Join(root, "var/lib/invented"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, "update", "migrate")
	if code != selfupdate.ExitTransitionReverted || !strings.Contains(stderr, "transition first-step: applied\n") ||
		!strings.Contains(stderr, "transition first-step: taken back\n") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "etc/invented.conf")); string(got) != "before\n" || !undone {
		t.Fatalf("file %q, undo called %v", got, undone)
	}
	if info, err := os.Stat(filepath.Join(root, "var/lib/invented")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode not restored: %v %v", info, err)
	}
	if _, err := os.Lstat(filepath.Join(root, transitionLog)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("log: %v", err)
	}
}

func TestMigrateNamesWhatARollbackLeftAndKeepsTheNewProgram(t *testing.T) {
	first := invented("first-step", func(ctx context.Context, _ string) error {
		onUndo(ctx, func(context.Context) error { return errors.New("invented undo failure") })
		return nil
	})
	useInventedTransitions(t, first, invented("second-step", failing))
	code, _, stderr := run(t, "update", "migrate")
	if code == 0 || code == selfupdate.ExitTransitionReverted || !strings.Contains(stderr, "not taken back: first-step") ||
		!strings.Contains(stderr, "invented undo failure") || !strings.Contains(stderr, "sudo qhost doctor") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestMigrateRecordsATransitionTheHostHasWithoutABackup(t *testing.T) {
	had := transition{name: "had-step", done: func(context.Context, string) (bool, error) { return true, nil },
		apply: failing,
		// A FIFO cannot be backed up: the run only succeeds if nothing is backed up.
		paths: func(context.Context, string) ([]string, []string) { return []string{"/run/invented.fifo"}, nil }}
	root := useInventedTransitions(t, had)
	if err := os.MkdirAll(filepath.Join(root, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "run/invented.fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, "update", "migrate")
	if code != 0 || !strings.Contains(stderr, "transition had-step: already present, recorded\n") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if log, err := os.ReadFile(filepath.Join(root, transitionLog)); err != nil || !strings.Contains(string(log), `"had-step"`) {
		t.Fatalf("log %q, %v", log, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, transitionBackups)); len(entries) != 0 {
		t.Fatalf("backups %v", entries)
	}
}

func TestMigrateEndsWithTheRevertCodeWhenTheLogCannotBeRead(t *testing.T) {
	root := useInventedTransitions(t, invented("first-step", func(context.Context, string) error { return nil }))
	log := filepath.Join(root, transitionLog)
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(t, "update", "migrate"); code != selfupdate.ExitTransitionReverted || !strings.Contains(stderr, "damaged") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if got, _ := os.ReadFile(log); string(got) != "damaged" {
		t.Fatalf("the log changed: %q", got)
	}
}

func TestMigrateRemovesTheOldDeployAccountOnlyAfterTheServiceRestartedAsRoot(t *testing.T) {
	root, commands, _ := useOldDeployHost(t, 0)
	t.Setenv("TMPDIR", t.TempDir())
	old := selfUpdate
	t.Cleanup(func() { selfUpdate = old })
	selfUpdate = selfUpdateHost{euid: func() int { return 0 }, root: root}
	useControlHost(t, root)
	code, _, stderr := run(t, "update", "migrate")
	if code != 0 || !strings.Contains(stderr, "transition deploy-service-as-root: applied\n") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	// The first reload is that of the unit of the heavy turn, which the transitions install.
	want := []string{"systemd-tmpfiles --create /etc/tmpfiles.d/qhost-deploy.conf", "systemctl daemon-reload",
		"systemd-tmpfiles --create /etc/tmpfiles.d/qhost-stations.conf", "systemd-tmpfiles --create /etc/tmpfiles.d/qhost-events.conf",
		"systemd-tmpfiles --create /etc/tmpfiles.d/qhost-traefik.conf",
		"systemctl daemon-reload", "systemctl try-restart qhost-deploy", "systemctl is-active --quiet qhost-deploy", "userdel qhost-deploy"}
	// The setup of the root helper follows the transitions.
	if len(*commands) < len(want) || !slices.Equal((*commands)[:len(want)], want) {
		t.Fatalf("commands:\n%v\nwant first\n%v", *commands, want)
	}
	// The doctor no longer sees the transition.
	if done, err := deployRootTransition.done(context.Background(), root); err != nil || !done {
		t.Fatalf("done = %v, %v", done, err)
	}
}

func TestRunTransitionRunsOnlyTheNamedOne(t *testing.T) {
	var ran []string
	step := func(name string) transition {
		return invented(name, func(context.Context, string) error { ran = append(ran, name); return nil })
	}
	list := []transition{step("first-step"), step("second-step")}
	root := t.TempDir()
	if _, err := runTransition(context.Background(), root, list, "second-step", io.Discard); err != nil || !slices.Equal(ran, []string{"second-step"}) {
		t.Fatalf("ran %v, %v", ran, err)
	}
	if _, err := runTransition(context.Background(), root, list, "unknown-step", io.Discard); err == nil {
		t.Fatal("an unknown transition ran")
	}
}

func TestMigrateOnAHostWithoutTheDeployServiceOnlyInstallsTheHeavyTurnUnitSetsUpTheControlAccountAndNeedsRoot(t *testing.T) {
	signer := releasetest.NewSigner(t)
	h := useFakeHost(t, newFakeReleases(t, signer, false, "v0.1.0"), signer, "v0.1.0")
	t.Setenv("TMPDIR", t.TempDir())
	useControlHost(t, h.dir)
	code, stdout, stderr := run(t, "update", "migrate", "--output", "json")
	if code != 0 || !strings.HasPrefix(stderr, "transition deploy-service-as-root: already present, recorded\n") ||
		strings.ReplaceAll(stdout, " ", "") != `{"transitions":14,"applied":"heavy-turn-unit,control-station-account,control-propose-account"}`+"\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	useTestTransition(t, nil)
	selfUpdate.euid = func() int { return 1000 }
	if code, _, stderr := run(t, "update", "migrate"); code == 0 || !strings.Contains(stderr, "root") {
		t.Fatalf("not root: code %d, stderr %q", code, stderr)
	}
	if entries, _ := os.ReadDir(h.dir); slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "invented-marker" }) {
		t.Fatal("a refused run applied the transition")
	}
}

func TestSelfUpdateRefusesAnInstalledVersionOlderThanTheReleaseUpdatesFrom(t *testing.T) {
	signer := releasetest.NewSigner(t)
	releases := newFakeReleasesWith(t, signer, false, map[string]string{"v0.3.0": `{"updatesFrom": "v0.2.5", "reinstall": ""}`},
		"v0.2.0", "v0.3.0")
	h := useFakeHost(t, releases, signer, "v0.2.0")
	code, _, stderr := run(t, "update", "--yes", "--confirm")
	if code != 2 || !strings.Contains(stderr, "updates directly only from v0.2.5") ||
		!strings.Contains(stderr, "Update to v0.2.5 first with 'sudo qhost update v0.2.5 --confirm'") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if h.program(t) != "old program" || len(h.calls) != 0 {
		t.Fatal("a refused update changed the installation")
	}
}

func TestSelfUpdateRefusesAReleaseThatNeedsAFreshSetup(t *testing.T) {
	signer := releasetest.NewSigner(t)
	step := "Back up the stacks, then install v0.3.0 with the installer."
	releases := newFakeReleasesWith(t, signer, false,
		map[string]string{"v0.3.0": `{"updatesFrom": "v0.1.0", "reinstall": "` + step + `"}`}, "v0.2.0", "v0.3.0")
	h := useFakeHost(t, releases, signer, "v0.2.0")
	code, _, stderr := run(t, "update", "v0.3.0", "--yes", "--confirm")
	if code != 2 || !strings.Contains(stderr, "needs a fresh setup") || !strings.Contains(stderr, step) {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if h.program(t) != "old program" || len(h.calls) != 0 {
		t.Fatal("a refused update changed the installation")
	}
}

func TestSelfUpdateRefusesInvalidRequirements(t *testing.T) {
	signer := releasetest.NewSigner(t)
	releases := newFakeReleasesWith(t, signer, false, map[string]string{"v0.3.0": `{"updatesFrom": "soon"}`}, "v0.2.0", "v0.3.0")
	h := useFakeHost(t, releases, signer, "v0.2.0")
	code, _, stderr := run(t, "update", "--yes", "--confirm")
	if code == 0 || !strings.Contains(stderr, "installation is unchanged") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	if h.program(t) != "old program" || len(h.calls) != 0 {
		t.Fatal("a refused update changed the installation")
	}
}
