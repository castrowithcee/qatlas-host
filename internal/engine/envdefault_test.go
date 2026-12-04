package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	defaultBody = "services:\n  app:\n    image: ${X_IMAGE:-registry.example.test/demo/app:1.0.1}\n" +
		"  db:\n    image: registry.example.test/demo/db:${DB_TAG:-5.0.0}\n"
	defaultEnv = "OTHER=kept"
)

// defaultRig deploys web whose images get their versions only from defaults in the compose file; its .env has
// no line for either variable and no final line end.
func defaultRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, "web")
	for name, content := range map[string]string{"compose.yaml": defaultBody, ".env": defaultEnv} {
		if err := os.WriteFile(filepath.Join(r.wc, "web", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r.copy.files[commit(1)] = map[string][]byte{"web/.env": []byte(defaultEnv)}
	r.dep.backupName = backupOf
	r.deployAll()
	return r
}

func TestUpdateAddsTheWholeImageAndTheTagOfADefaultToTheEnvFile(t *testing.T) {
	r := defaultRig(t)
	var pulled []string
	r.dep.hook = func(_ context.Context, step string, st stacks.Stack) error {
		if step == "pull" {
			pulled = append(pulled, st.Images[0].Value)
		}
		return nil
	}
	res := r.update(VersionStep{Variable: "X_IMAGE", From: "1.0.1", To: "1.0.2"})
	if res[0].Result != ResultSucceeded {
		t.Fatalf("update: %+v", res)
	}
	if got := r.env(); got != "OTHER=kept\nX_IMAGE=registry.example.test/demo/app:1.0.2\n" {
		t.Fatalf("env = %q", got)
	}
	want := "Update web X_IMAGE from 1.0.1 to 1.0.2 (added the line X_IMAGE=registry.example.test/demo/app:1.0.2 to .env)"
	if c := r.copy.commits[0]; c.Message != want || c.Path != "web/.env" {
		t.Fatalf("commit = %+v", c)
	}
	if len(pulled) != 1 || pulled[0] != "registry.example.test/demo/app:1.0.2" {
		t.Fatalf("pulled %v", pulled)
	}
	if got := r.stack("web"); got.Deployed != commit(2001) {
		t.Fatalf("deployed %q", got.Deployed)
	}
	// The compose file stays as it is, and a tag with a default gets a line with the tag alone.
	if b, _ := os.ReadFile(filepath.Join(r.wc, "web", "compose.yaml")); string(b) != defaultBody {
		t.Fatalf("compose changed: %q", b)
	}
	r.update(VersionStep{Variable: "DB_TAG", From: "5.0.0", To: "5.0.1"})
	if got := r.env(); !strings.HasSuffix(got, "X_IMAGE=registry.example.test/demo/app:1.0.2\nDB_TAG=5.0.1\n") {
		t.Fatalf("env = %q", got)
	}
}

func TestReturnRemovesTheLineTheUpdateAdded(t *testing.T) {
	r := defaultRig(t)
	first := r.update(VersionStep{Variable: "X_IMAGE", From: "1.0.1", To: "1.0.2"})[0].Run
	r.resetSteps()
	plan, err := r.eng.CheckReturn(context.Background(), "web", first, DataKeep)
	wantStep := VersionStep{Variable: "X_IMAGE", From: "1.0.2", To: "1.0.1"}
	if err != nil || len(plan.Steps) != 1 || !reflect.DeepEqual(plan.Steps[0], wantStep) || len(plan.Unset) != 1 || plan.Unset[0] != "X_IMAGE" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	res, err := r.doReturn(first, DataKeep)
	if err != nil || res.Result != ResultSucceeded {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if got := r.env(); got != "OTHER=kept\n" {
		t.Fatalf("env = %q", got)
	}
	c := r.copy.commits[len(r.copy.commits)-1]
	if !strings.Contains(c.Message, "(removed the line X_IMAGE from .env)") {
		t.Fatalf("message = %q", c.Message)
	}
}

func TestReturnOfARunWithoutAnAddedLineSetsTheOldWholeImage(t *testing.T) {
	r := newRig(t, "web")
	env := "X_IMAGE=registry.example.test/demo/app:1.0.1\n"
	for name, content := range map[string]string{"compose.yaml": defaultBody, ".env": env} {
		if err := os.WriteFile(filepath.Join(r.wc, "web", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r.copy.files[commit(1)] = map[string][]byte{"web/.env": []byte(env)}
	r.dep.backupName = backupOf
	r.deployAll()
	run := r.update(VersionStep{Variable: "X_IMAGE", From: "1.0.1", To: "1.0.2"})[0].Run
	if got := r.env(); got != "X_IMAGE=registry.example.test/demo/app:1.0.2\n" {
		t.Fatalf("env = %q", got)
	}
	plan, err := r.eng.CheckReturn(context.Background(), "web", run, DataKeep)
	if err != nil || len(plan.Unset) != 0 || len(plan.Steps) != 1 || plan.Steps[0].To != "1.0.1" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if res, err := r.doReturn(run, DataKeep); err != nil || res.Result != ResultSucceeded {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if got := r.env(); got != env {
		t.Fatalf("env = %q", got)
	}
}

func TestUpdateDoesNotAddALineForAVariableThatSecretsEnvSets(t *testing.T) {
	r := defaultRig(t)
	if err := os.WriteFile(filepath.Join(r.wc, "web", stacks.SecretsFile), []byte("X_IMAGE=registry.example.test/demo/app:1.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := r.update(VersionStep{Variable: "X_IMAGE", From: "1.0.1", To: "1.0.2"})
	if res[0].Result == ResultSucceeded || !strings.Contains(res[0].Error, "secrets.env") || len(r.copy.commits) != 0 {
		t.Fatalf("result = %+v, commits %d", res, len(r.copy.commits))
	}
	if got := r.env(); got != defaultEnv {
		t.Fatalf("env = %q", got)
	}
}
