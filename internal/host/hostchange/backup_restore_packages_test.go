package hostchange

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const demoSigningKey = "-----BEGIN PGP PUBLIC KEY BLOCK-----\nmade-up\n"

// restoreWorld is an invented server and snapshot: files of each, the installed packages and those a source offers.
type restoreWorld struct {
	root               string
	snapshot           map[string]string
	installed, offered []string
	failInstall        string
	ran                []string
}

func newRestoreWorld(t *testing.T) *restoreWorld {
	t.Helper()
	restoreTargets(t)
	w := &restoreWorld{root: t.TempDir(), snapshot: map[string]string{}}
	w.write(t, "/etc/os-release", "ID=debian\nVERSION_ID=\"13\"\n")
	oldOut, oldRoot, oldEnv, oldRun := sourceOutput, restoreRoot, restoreEnv, restoreRun
	t.Cleanup(func() { sourceOutput, restoreRoot, restoreEnv, restoreRun = oldOut, oldRoot, oldEnv, oldRun })
	restoreRoot = w.root
	restoreEnv = func() pkgmgr.Env { return pkgmgr.Env{FS: os.DirFS(w.root), Run: w.query} }
	restoreRun = w.run
	sourceOutput = w.source
	return w
}

func (w *restoreWorld) write(t *testing.T, p, content string) {
	t.Helper()
	full := path.Join(w.root, p)
	if err := errors.Join(os.MkdirAll(path.Dir(full), 0o755), os.WriteFile(full, []byte(content), 0o644)); err != nil {
		t.Fatal(err)
	}
}

func (w *restoreWorld) source(_ context.Context, argv []string) ([]byte, error) {
	if argv[0] == "systemctl" {
		return nil, nil
	}
	p := argv[len(argv)-1]
	line := strings.Join(argv, " ")
	if strings.Contains(line, " ls ") {
		var out strings.Builder
		for f := range w.snapshot {
			if path.Dir(f) == p {
				out.WriteString("-rw- 0 0 1 " + f + "\n")
			}
		}
		return []byte(out.String()), nil
	}
	if data, ok := w.snapshot[p]; ok {
		return []byte(data), nil
	}
	return nil, errors.New("no such file: " + line)
}

func (w *restoreWorld) query(_ context.Context, name string, args ...string) ([]byte, error) {
	last := args[len(args)-1]
	if name == "dpkg-query" {
		if slices.Contains(w.installed, last) {
			return []byte("install ok installed\t1.0"), nil
		}
		return nil, errors.New("no packages found matching " + last)
	}
	var out strings.Builder
	for _, n := range args[2:] {
		if slices.Contains(w.offered, n) {
			out.WriteString(n + ":\n  Installed: (none)\n  Candidate: 1.0\n")
		}
	}
	return []byte(out.String()), nil
}

func (w *restoreWorld) run(_ context.Context, argv []string) ([]byte, error) {
	line := strings.Join(argv, " ")
	w.ran = append(w.ran, line)
	if strings.Contains(line, " update ") {
		if _, err := os.Stat(path.Join(w.root, "/etc/apt/sources.list.d/broken.list")); err == nil {
			return []byte("E: the repository is not signed"), errors.New("exit status 100")
		}
		return nil, nil
	}
	names := argv[slices.Index(argv, "--")+1:]
	if slices.Contains(names, w.failInstall) {
		return []byte("E: held broken packages"), errors.New("exit status 100")
	}
	w.installed = append(w.installed, names...)
	return nil, nil
}

func (w *restoreWorld) step(t *testing.T, entries ...string) map[string]RestoreOutcome {
	t.Helper()
	plan, err := planBackupRestorePackages(append([]string{"disk", "0123abcd"}, entries...), nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := runRestorePackagesStep(context.Background(), plan.Commands[0])
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RestoreOutcome{}
	for _, o := range ParseRestoreOutcomes(out) {
		got[o.ID] = o
	}
	return got
}

func TestRestorePackagesStep(t *testing.T) {
	w := newRestoreWorld(t)
	const demo, broken = "/etc/apt/sources.list.d/demo.list", "/etc/apt/sources.list.d/broken.list"
	w.snapshot = map[string]string{
		demo:                         "deb [signed-by=/etc/apt/keyrings/demo.asc] https://repo.example.org/apt stable main\n",
		"/etc/apt/keyrings/demo.asc": demoSigningKey,
		broken:                       "deb [signed-by=/etc/apt/keyrings/demo.asc] https://broken.example.org/apt stable main\n",
	}
	w.installed, w.offered, w.failInstall = []string{"curl"}, []string{"htop", "conflicting"}, "conflicting"
	entries := []string{"source:" + demo, "source:" + broken, "package:curl", "package:htop", "package:gone", "package:conflicting"}
	labels := useFakeLabels(t)
	got := w.step(t, entries...)
	for _, p := range []string{demo, "/etc/apt/keyrings/demo.asc"} {
		if !slices.Contains(labels.set, "settle "+path.Join(w.root, p)+" label of "+path.Base(p)) {
			t.Errorf("%s was not settled: %q", p, labels.set)
		}
	}
	for id, want := range map[string]string{"source:" + demo: RestoreApplied, "source:" + broken: RestoreSkipped, "package:curl": RestorePresent,
		"package:htop": RestoreApplied, "package:gone": RestoreSkipped, "package:conflicting": RestoreSkipped} {
		if got[id].Status != want {
			t.Errorf("%s: %+v, want %s", id, got[id], want)
		}
	}
	if _, ok := hostFile(broken); ok {
		t.Error("the source that cannot be loaded stayed")
	}
	if _, ok := hostFile("/etc/apt/keyrings/demo.asc"); !ok {
		t.Error("the key of the good source is missing")
	}
	for _, line := range w.ran {
		if strings.Contains(line, " install ") && !strings.Contains(line, "--no-remove") {
			t.Error("an installation that may remove: " + line)
		}
	}

	w.ran = nil
	again := w.step(t, "source:"+demo, "package:htop")
	if again["source:"+demo].Status != RestorePresent || again["package:htop"].Status != RestorePresent || len(w.ran) != 0 {
		t.Errorf("a second run: %+v, ran %q", again, w.ran)
	}
}

func TestCheckRestoreSourcesKeepsWhatIsHere(t *testing.T) {
	w := newRestoreWorld(t)
	const same, other, unsigned = "/etc/apt/sources.list.d/same.list", "/etc/apt/sources.list.d/other.list", "/etc/apt/sources.list.d/unsigned.list"
	line := "deb [signed-by=/etc/apt/keyrings/demo.asc] https://repo.example.org/apt stable main\n"
	w.snapshot = map[string]string{same: line, other: line + "# old\n", unsigned: "deb [trusted=yes] https://x.example.org/apt stable main\n",
		"/etc/apt/keyrings/demo.asc": demoSigningKey}
	w.write(t, other, "deb https://mine.example.org/apt stable main\n")
	w.write(t, "/etc/apt/sources.list.d/mine.list", line)
	checks, err := CheckRestoreSources(context.Background(), "disk", "0123abcd", []string{same, other, unsigned, "/etc/shadow"})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{RestorePresent, RestoreSkipped, RestoreSkipped, RestoreSkipped} {
		if checks[i].Status != want || checks[i].Reason == "" {
			t.Errorf("%s: %+v, want %s", checks[i].File, checks[i], want)
		}
	}
}

func TestPlanRestorePackagesRefusesWhatIsNoEntry(t *testing.T) {
	restoreTargets(t)
	for _, bad := range []string{"package:-oAPT::Pre=x", "package:curl-", "package:a b", "source:/etc/shadow", "source:/etc/apt/sources.list.d/../x.list", "htop"} {
		if _, err := planBackupRestorePackages([]string{"disk", "0123abcd", bad}, nil); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}
