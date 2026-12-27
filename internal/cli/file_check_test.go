package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
)

func TestHostSecurityShowListsTheGroupsAndTheirFiles(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	res := control.HostSecurityResult{
		FileCheck: &control.HostFileCheck{Started: at, Finished: at, Outcome: "complete", Compared: 9, Explained: 4, Open: 3, AgeSeconds: 7200},
		FileGroups: []control.HostFileGroup{{ID: "g3", Folder: "/etc", Kind: "changed", Count: 3, Since: at,
			Files: []control.HostFileChange{{ID: "f1", Path: "/etc/a", Since: at}, {ID: "f2", Path: "/etc/b", Since: at}}}}}
	rows := securityRows(res)
	var got []string
	for _, r := range rows {
		if r["kind"] != "file-check" && r["kind"] != "system-files-changed" {
			t.Errorf("row %v", r)
		}
		got = append(got, strings.TrimSpace(strings.Join([]string{toText(r["id"]), r["detail"].(string)}, " ")))
	}
	want := "0 complete, 2 hours ago, 4 changes explained, 3 open|g3 /etc: 3 changed, the first 2 follow|f1 /etc/a (changed)|f2 /etc/b (changed)"
	if strings.Join(got, "|") != want {
		t.Errorf("rows %q\nwant %q", strings.Join(got, "|"), want)
	}
	for want, c := range map[string]control.HostFileCheck{
		"no look for changed system files yet": {},
		"cannot be read":                       {Unreadable: true},
		"delete the folder":                    {Outcome: "failed", Reason: "stored-state"},
		"too old":                              {Outcome: "complete", Stale: true},
	} {
		if got := fileCheckText(c); !strings.Contains(got, want) {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if rows := securityRows(control.HostSecurityResult{}); len(rows) != 0 {
		t.Errorf("without the recipe: %v", rows)
	}
}

func toText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return "0"
}

func TestCheckFilesNeedsTheRecipeAndStartsTheUnit(t *testing.T) {
	old, oldEUID := aideInstalled, hostEnv.euid
	t.Cleanup(func() { aideInstalled, hostEnv.euid = old, oldEUID })
	hostEnv.euid = func() int { return 0 }
	installed := false
	aideInstalled = func() bool { return installed }
	_, calls := useProgramCheckHost(t, "", "LoadState=loaded", "ActiveState=inactive", "Job=0")
	if code, _, errOut := run(t, "host", "security", "check-files"); code == 0 || !strings.Contains(errOut, "recipe.install aide") || len(*calls) != 0 {
		t.Fatalf("without the recipe: code %d, %q, %q", code, errOut, *calls)
	}
	installed = true
	code, out, errOut := run(t, "host", "security", "check-files")
	if code != 0 || !strings.Contains(out, "started") || (*calls)[len(*calls)-1] != "systemctl start --no-block -- "+filecheck.ServiceUnit {
		t.Fatalf("code %d, %q, %q, %q", code, out, errOut, *calls)
	}
}

func TestFilesAreAcceptedByRootOnly(t *testing.T) {
	useProgramCheckHost(t, "")
	old := hostEnv.euid
	t.Cleanup(func() { hostEnv.euid = old })
	hostEnv.euid = func() int { return 1000 }
	for _, args := range [][]string{{"host", "security", "check-files"}, {"host", "security", "accept", "g3"}, {"file-check"}} {
		if code, _, errOut := run(t, args...); code == 0 || !strings.Contains(errOut, "root") {
			t.Errorf("%v: code %d, %q", args, code, errOut)
		}
	}
}
