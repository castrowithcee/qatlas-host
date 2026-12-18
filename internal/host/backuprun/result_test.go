package backuprun

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// testLayout is the layout of the unit below a temporary folder, the result given to the group of the test.
func testLayout(t *testing.T) layout {
	t.Helper()
	dir := t.TempDir()
	g, err := user.LookupGroupId(strconv.Itoa(os.Getgid()))
	if err != nil {
		t.Skipf("the group of the test has no name: %v", err)
	}
	l := layout{cache: filepath.Join(dir, "cache"), state: filepath.Join(dir, "state"), metrics: filepath.Join(dir, "qhost", "metrics.db"), deploy: filepath.Join(dir, "lib", "qhost-deploy*"), group: g.Name}
	for _, d := range []string{l.cache, l.state, filepath.Dir(l.metrics)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// sh runs a script of the unit as systemd would, with the variables of a stop step.
func sh(t *testing.T, script string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("/bin/sh", append([]string{"-c", script}, args...)...)
	cmd.Env = append(os.Environ(), "SERVICE_RESULT=success", "EXIT_STATUS=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustSh(t *testing.T, script string, args ...string) {
	t.Helper()
	if out, err := sh(t, script, args...); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func readResult(t *testing.T, l layout) Result {
	t.Helper()
	r, ok, err := ReadResult(l.result())
	if err != nil || !ok {
		t.Fatalf("result: %v %v", ok, err)
	}
	info, err := os.Stat(l.result())
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the result has the mode %v, want 0640", info.Mode().Perm())
	}
	if _, err := os.Stat(l.run()); !os.IsNotExist(err) {
		t.Errorf("the files of the run are still there: %v", err)
	}
	return r
}

const summaryLine = `{"message_type":"summary","files_new":3,"files_changed":1,"files_unmodified":10,"data_added":2048,` +
	`"total_bytes_processed":10240,"total_duration":1.5,"snapshot_id":"0123abcd"}`

func TestARunLeavesItsResultWithSizeAndNewData(t *testing.T) {
	l := testLayout(t)
	dir := filepath.Dir(l.cache)
	for _, p := range []string{"data/a", "data/b", "keep"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	mustSh(t, l.initScript())
	mustSh(t, l.captureScript(), stepPackages, l.staging()+"/packages.txt", "echo", "demo-package\tinstall")
	mustSh(t, l.captureScript(), stepInclude, l.run()+"/include", "/bin/sh", "-c", includeScript(false), stepInclude,
		dir+"/data/*", dir+"/keep", dir+"/missing", dir+"/none/*", l.staging())
	mustSh(t, l.captureScript(), stepBackup, l.run()+"/backup.out", "printf", `{"message_type":"status"}\n%s\n`, summaryLine)
	include, _ := os.ReadFile(l.run() + "/include")
	if want := strings.Join([]string{dir + "/data/a", dir + "/data/b", dir + "/keep", l.staging()}, "\n") + "\n"; string(include) != want {
		t.Errorf("include\n%s\nwant\n%s", include, want)
	}
	if got, _ := os.ReadFile(l.staging() + "/packages.txt"); string(got) != "demo-package\tinstall\n" {
		t.Errorf("package list %q", got)
	}
	mustSh(t, l.resultScript(false), "result", "disk")
	r := readResult(t, l)
	if !r.OK() || r.Target != "disk" || r.Summary == nil || r.Summary.DataAdded != 2048 || r.Summary.TotalBytesProcessed != 10240 ||
		r.Summary.SnapshotID != "0123abcd" || r.Error != "" || r.Duration() < 0 || r.Duration() > time.Minute || r.Started.IsZero() {
		t.Errorf("result %+v %+v", r, r.Summary)
	}
}

func TestAFailedStepIsNamedWithTheEndOfItsErrors(t *testing.T) {
	l := testLayout(t)
	mustSh(t, l.initScript())
	if _, err := sh(t, l.captureScript(), stepBackup, l.run()+"/backup.out", "/bin/sh", "-c",
		`echo "Fatal: unable to open repository"; printf "line\001two\n" >&2; echo "repository is locked" >&2; exit 1`); err == nil {
		t.Fatal("the failed step ended well")
	}
	if _, err := sh(t, l.resultScript(false), "result", "disk"); err != nil {
		t.Fatal(err)
	}
	r := readResult(t, l)
	if r.OK() || r.FailedStep != stepBackup || r.Summary != nil || !strings.Contains(r.Error, "repository is locked") ||
		strings.ContainsAny(r.Error, "\x01\n") {
		t.Errorf("result %+v", r)
	}
}

func TestTheChainedStepsRunInOrderAndEndAtTheFirstThatFails(t *testing.T) {
	l := testLayout(t)
	mustSh(t, l.initScript())
	log := filepath.Join(filepath.Dir(l.cache), "log")
	step := func(name, script string) []string {
		return []string{"/bin/sh", "-c", l.captureScript(), name, l.run() + "/" + name + ".out", "/bin/sh", "-c", script, name, log, "a b", "", "$HOME", "3"}
	}
	const note = `echo "$0 $# $2|$3|$4|$5" >> "$1"`
	good := chain(step(stepBackup, note), step(stepForget, note), []string{"true"})
	mustSh(t, good[2], good[3:]...)
	bad := chain(step(stepBackup, note+"; echo locked >&2; exit 7"), step(stepForget, note))
	if _, err := sh(t, bad[2], bad[3:]...); err == nil || err.(*exec.ExitError).ExitCode() != 7 {
		t.Errorf("the chain ended with %v, want the code 7 of its failed step", err)
	}
	const words = " 5 a b||$HOME|3\n"
	if got, _ := os.ReadFile(log); string(got) != "backup"+words+"forget"+words+"backup"+words {
		t.Errorf("the steps ran as\n%s", got)
	}
	mustSh(t, l.resultScript(false), "result", "disk")
	if r := readResult(t, l); r.FailedStep != stepBackup || !strings.Contains(r.Error, "locked") {
		t.Errorf("result %+v", r)
	}
}

func TestTheHistoryDatabaseIsCopiedWithItsLogOrLeftOut(t *testing.T) {
	l := testLayout(t)
	mustSh(t, l.initScript())
	mustSh(t, l.captureScript(), stepMetrics, "/dev/null", "/bin/sh", "-c", l.metricsScript())
	if _, err := os.Stat(l.staging() + "/metrics.db"); !os.IsNotExist(err) {
		t.Errorf("a copy of a missing database: %v", err)
	}
	for _, f := range []string{l.metrics, l.metrics + "-wal"} {
		if err := os.WriteFile(f, []byte("content of "+filepath.Base(f)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustSh(t, l.captureScript(), stepMetrics, "/dev/null", "/bin/sh", "-c", l.metricsScript())
	for _, f := range []string{"metrics.db", "metrics.db-wal"} {
		if got, _ := os.ReadFile(filepath.Join(l.staging(), f)); string(got) != "content of "+f {
			t.Errorf("copy of %s: %q", f, got)
		}
	}
}

func TestTheRuntimeDatabasesOfTheInstancesAreCopiedWithoutFollowingLinks(t *testing.T) {
	l := testLayout(t)
	lib := filepath.Dir(filepath.Dir(l.deploy))
	lib = filepath.Join(lib, "lib")
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("not for the backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"qhost-deploy", "qhost-deploy-bob", "qhost-deploy-eve"} {
		if err := os.MkdirAll(filepath.Join(lib, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"qhost-deploy", "qhost-deploy-bob"} {
		if err := os.WriteFile(filepath.Join(lib, d, runtimeFile), []byte("data of "+d), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(lib, "qhost-deploy-bob", runtimeFile+"-wal"), []byte("log of bob"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(lib, "qhost-deploy-eve", runtimeFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(lib, "qhost-deploy"), filepath.Join(lib, "qhost-deploy-link")); err != nil {
		t.Fatal(err)
	}
	mustSh(t, l.initScript())
	mustSh(t, l.captureScript(), stepMetrics, "/dev/null", "/bin/sh", "-c", l.metricsScript())
	copies := map[string]string{"qhost-deploy.db": "data of qhost-deploy", "qhost-deploy-bob.db": "data of qhost-deploy-bob", "qhost-deploy-bob.db-wal": "log of bob"}
	for name, want := range copies {
		if got, _ := os.ReadFile(filepath.Join(l.staging(), "runtime", name)); string(got) != want {
			t.Errorf("copy %s: %q, want %q", name, got, want)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(l.staging(), "runtime"))
	if len(entries) != len(copies) {
		t.Errorf("the staging folder holds %d files, want %d: a link was followed", len(entries), len(copies))
	}
}

func TestResultsOfAnotherFormatOrWithUnknownLinesAreRefused(t *testing.T) {
	good := "format=1\ntarget=disk\nstarted=\nfinished=1700000000\nservice_result=timeout\nexit_status=\nfailed_step=\nsummary=\nerror=\n"
	r, err := ParseResult([]byte(good))
	if err != nil || r.OK() || r.ServiceResult != "timeout" || !r.Started.IsZero() || r.Duration() != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, bad := range []string{"target=disk\nfinished=1\n", "format=2\nfinished=1\n", ""} {
		if _, err := ParseResult([]byte(bad)); !formatnum.Is(err) {
			t.Errorf("%q: %v, want a format error", bad, err)
		}
	}
	for _, bad := range []string{good + "more=1\n", good + "target=other\n", "format=1\ntarget=disk\n", good + "junk\n",
		strings.Replace(good, "finished=1700000000", "finished=soon", 1), strings.Replace(good, "summary=", "summary={", 1)} {
		if _, err := ParseResult([]byte(bad)); err == nil || formatnum.Is(err) {
			t.Errorf("%q: %v, want a refusal", bad, err)
		}
	}
	if !slices.Contains(FixedExclude, machineKey) {
		t.Error("the machine key is not left out")
	}
}
