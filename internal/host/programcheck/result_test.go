package programcheck

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

var (
	start = time.Date(2030, 1, 2, 7, 0, 0, 0, time.UTC)
	sum   = strings.Repeat("ab", 32)
)

func TestTheResultIsReadAsItWasWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.json")
	if _, ok, err := Read(path, start); ok || err != nil {
		t.Fatalf("without a run: %v, %v", ok, err)
	}
	r := Report{Started: start, Finished: start.Add(time.Minute), Outcome: Incomplete, Reason: ReasonUnread, Compared: 12, WithoutSums: 1,
		Programs: programs([]pkgmgr.ChangedProgram{{Path: "/usr/bin/<a>\x1b[31m" + strings.Repeat("ä", 2000), Package: "demo", SHA256: sum}})}
	if err := write(path, os.Getgid(), r); err != nil {
		t.Fatal(err)
	}
	got, ok, err := Read(path, start)
	if err != nil || !ok || !reflect.DeepEqual(got, r) {
		t.Fatalf("%+v, %v, %v; want %+v", got, ok, err, r)
	}
	if p := got.Programs[0].Path; len(p) > 1024 || !strings.HasPrefix(p, `/usr/bin/<a>\x1b[31m`) {
		t.Errorf("path %q", p)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, %v", info, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".result-*")); len(left) != 0 {
		t.Errorf("left %q", left)
	}
}

func TestARunNobodySawEndHasFailed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.json")
	if err := write(path, -1, Report{Started: start, Outcome: Started}); err != nil {
		t.Fatal(err)
	}
	if r, _, err := Read(path, start.Add(MaxRun)); err != nil || r.Outcome != Started {
		t.Errorf("a run that may still go on: %+v, %v", r, err)
	}
	if r, _, err := Read(path, start.Add(MaxRun+time.Second)); err != nil || r.Outcome != Failed || r.Reason != ReasonStopped {
		t.Errorf("a run that was cut off: %+v, %v", r, err)
	}
}

func TestAResultThatDoesNotFitIsRefused(t *testing.T) {
	const rest = `"started":"2030-01-02T07:00:00Z","finished":"2030-01-02T07:01:00Z","outcome":"complete","compared":1,"without_sums":0,"programs":[]`
	path := filepath.Join(t.TempDir(), "result.json")
	for name, doc := range formatnumtest.Cases("format", resultFormat, rest) {
		t.Run(name, func(t *testing.T) {
			formatnumtest.Seed(t, path, doc)
			_, _, err := Read(path, start)
			formatnumtest.Refused(t, err, path)
			formatnumtest.Unchanged(t, path, doc)
		})
	}
	program := func(p string) string { return strings.Replace(rest, "[]", "["+p+"]", 1) }
	for name, doc := range map[string]string{
		"unknown outcome":     strings.Replace(rest, "complete", "fine", 1),
		"complete and reason": rest + `,"reason":"unread"`,
		"failed, no reason":   strings.Replace(rest, "complete", "failed", 1),
		"no end":              strings.Replace(rest, `"finished":"2030-01-02T07:01:00Z",`, "", 1),
		"negative":            strings.Replace(rest, `"compared":1`, `"compared":-1`, 1),
		"more fields":         rest + `,"command":"x"`,
		"relative path":       program(`{"path":"ls","package":"demo","sha256":"` + sum + `"}`),
		"control character":   program(`{"path":"/usr/bin/\u001b[31m","package":"demo","sha256":"` + sum + `"}`),
		"no checksum":         program(`{"path":"/usr/bin/ls","package":"demo","sha256":"x"}`),
	} {
		formatnumtest.Seed(t, path, `{"format":1,`+doc+`}`)
		if r, ok, err := Read(path, start); err == nil || ok {
			t.Errorf("%s: %+v", name, r)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(link, start); err == nil {
		t.Error("a link was followed")
	}
}
