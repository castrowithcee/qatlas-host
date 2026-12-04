package engine

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const groupSettings = "version: 2\nupdate:\n  groups:\n    demo: [APP_VERSION, DB_VERSION]\n"

// groupRig deploys web with the group demo of APP_VERSION and DB_VERSION, both at 1.0.0.
func groupRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, "web")
	body := "services:\n  app:\n    image: registry.example.test/demo/app:${APP_VERSION}\n  db:\n    image: registry.example.test/demo/db:${DB_VERSION}\n"
	env := "APP_VERSION=1.0.0\nDB_VERSION=1.0.0\n"
	for name, content := range map[string]string{"compose.yaml": body, ".env": env} {
		if err := os.WriteFile(filepath.Join(r.wc, "web", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeSettings(t, r.wc, "web", groupSettings)
	r.copy.files[commit(1)] = map[string][]byte{"web/.env": []byte(env)}
	r.dep.backupName = backupOf
	r.deployAll()
	return r
}

func groupStep(from, to string) VersionStep {
	return VersionStep{Variable: "APP_VERSION", Also: []string{"DB_VERSION"}, From: from, To: to}
}

func TestGroupStepSetsEveryVariableInOneCommitAndRun(t *testing.T) {
	r := groupRig(t)
	res := r.update(groupStep("1.0.0", "1.1.0"))
	if len(res) != 1 || res[0].Result != ResultSucceeded || len(r.copy.commits) != 1 || len(r.dep.backedUp) != 1 {
		t.Fatalf("results %+v, commits %d, backups %v", res, len(r.copy.commits), r.dep.backedUp)
	}
	if got := r.env(); got != "APP_VERSION=1.1.0\nDB_VERSION=1.1.0\n" {
		t.Fatalf("env = %q", got)
	}
	want := "Update web APP_VERSION from 1.0.0 to 1.1.0; DB_VERSION from 1.0.0 to 1.1.0"
	if c := r.copy.commits[0]; c.Message != want {
		t.Fatalf("message = %q", c.Message)
	}
	head, _, _ := strings.Cut(r.runLog(r.stack("web")), "\n")
	if !strings.HasSuffix(head, "(update APP_VERSION 1.0.0 -> 1.1.0, DB_VERSION 1.0.0 -> 1.1.0)") {
		t.Fatalf("head = %q", head)
	}
}

func TestGroupFailureRollsBackAndLocksTheVersionForEveryVariable(t *testing.T) {
	r := groupRig(t)
	r.dep.fail("check", errBoom)
	res := r.update(groupStep("1.0.0", "1.1.0"))
	if res[0].Result != ResultRolledBack {
		t.Fatalf("results = %+v", res)
	}
	if got := r.env(); got != "APP_VERSION=1.0.0\nDB_VERSION=1.0.0\n" {
		t.Fatalf("env = %q", got)
	}
	want := map[string]string{"APP_VERSION": "1.1.0", "DB_VERSION": "1.1.0"}
	if got := r.stack("web").FailedVersions; !reflect.DeepEqual(got, want) {
		t.Fatalf("failed versions = %v", got)
	}
}

func TestGroupRollbackInTheObservationTimeLocksEveryVariable(t *testing.T) {
	r := groupRig(t)
	r.update(groupStep("1.0.0", "1.1.0"))
	if _, err := r.rollbackUpdate(commit(2001)); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"APP_VERSION": "1.1.0", "DB_VERSION": "1.1.0"}
	if got := r.stack("web").FailedVersions; !reflect.DeepEqual(got, want) {
		t.Fatalf("failed versions = %v", got)
	}
}

func TestGroupSuccessLiftsTheLockOfEveryVariable(t *testing.T) {
	r := groupRig(t)
	r.dep.fail("check", errBoom)
	r.update(groupStep("1.0.0", "1.1.0"))
	r.update(groupStep("1.0.0", "1.2.0"))
	if st := r.stack("web"); st.LastRun.Result != ResultSucceeded || len(st.FailedVersions) != 0 {
		t.Fatalf("%+v / %v", st.LastRun, st.FailedVersions)
	}
}

func TestGroupStepwiseRunsOneRunPerStepForTheWholeGroup(t *testing.T) {
	r := groupRig(t)
	res := r.update(groupStep("1.0.0", "1.2.0"), groupStep("1.2.0", "2.3.0"))
	if len(res) != 2 || res[0].Commit != commit(2001) || res[1].Commit != commit(2002) || len(r.copy.commits) != 2 {
		t.Fatalf("results = %+v", res)
	}
	if got := r.env(); got != "APP_VERSION=2.3.0\nDB_VERSION=2.3.0\n" {
		t.Fatalf("env = %q", got)
	}
}

func TestGroupStepIsStaleWhenAMemberMoved(t *testing.T) {
	r := groupRig(t)
	bad := groupStep("1.0.0", "1.1.0")
	bad.Also = []string{"NOPE"}
	if _, err := r.eng.Update(t.Context(), "web", []VersionStep{bad}); !errors.Is(err, ErrStalePlan) {
		t.Fatalf("err = %v", err)
	}
	bad.Also = []string{"APP_VERSION"}
	if _, err := r.eng.Update(t.Context(), "web", []VersionStep{bad}); !errors.Is(err, ErrStalePlan) {
		t.Fatalf("duplicate variable: err = %v", err)
	}
}

func TestPromoteMovesAGroupTogetherOrNotAtAll(t *testing.T) {
	r := groupRig(t)
	src := source("STAGE_APP=1.2.0\n")
	if _, err := r.eng.PreviewPromote(t.Context(), "web", src, registryCheck, nil); !errors.Is(err, ErrSharedVariable) {
		t.Fatalf("source runs one variable of the group only: %v", err)
	}
}

func TestPromoteSetsTheWholeGroupWhenTheSourceAgrees(t *testing.T) {
	r := groupRig(t)
	res, err := r.eng.Promote(t.Context(), "web", sharedSource("1.2.0", "1.2.0"), commit(9), registryCheck, nil)
	if err != nil || res.Result != ResultSucceeded || len(res.Steps) != 2 || len(r.copy.commits) != 1 {
		t.Fatalf("promote: %v %+v", err, res)
	}
	if got := r.env(); got != "APP_VERSION=1.2.0\nDB_VERSION=1.2.0\n" {
		t.Fatalf("env = %q", got)
	}
	if _, err := r.eng.PreviewPromote(t.Context(), "web", sharedSource("1.2.0", "1.3.0"), registryCheck, nil); !errors.Is(err, ErrSharedVariable) {
		t.Fatalf("source with two versions: %v", err)
	}
}
