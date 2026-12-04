package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func envImageStack(t *testing.T) stacks.Stack {
	st := newStack(t, false)
	st.Images = []stacks.ImageVar{
		{Service: "app", Image: "reg.example.test/demo/app", Var: "APP_TAG", Value: "1.0.0"},
		{Service: "app", Image: "reg.example.test/demo/runner", Var: "RUNNER_IMAGE", Value: "1.0.1", Whole: true, Origin: stacks.OriginEnvironment},
	}
	return st
}

func TestPullEnvImagesPullsTheImageOfAnEnvironmentVariableOnly(t *testing.T) {
	r := &fakeRunner{}
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}}
	set := map[string]string{"APP_TAG": "1.1.0", "RUNNER_IMAGE": "reg.example.test/demo/runner:1.1.0"}
	if err := x.PullEnvImages(context.Background(), envImageStack(t), set, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || strings.Join(r.calls[0].Args, " ") != "pull reg.example.test/demo/runner:1.1.0" {
		t.Fatalf("calls = %+v", r.calls)
	}
	// A run that sets no variable of such an image pulls none.
	r.calls = nil
	if err := x.PullEnvImages(context.Background(), envImageStack(t), map[string]string{"APP_TAG": "1.1.0"}, &fakeLog{}); err != nil || len(r.calls) != 0 {
		t.Fatalf("calls = %+v, err %v", r.calls, err)
	}
}

func TestPullEnvImagesRefusesAReferenceThatIsNoName(t *testing.T) {
	r := &fakeRunner{}
	x := &Executor{Runner: r}
	err := x.PullEnvImages(context.Background(), envImageStack(t), map[string]string{"RUNNER_IMAGE": "--all-tags"}, &fakeLog{})
	if err == nil || len(r.calls) != 0 {
		t.Fatalf("err %v, calls %+v", err, r.calls)
	}
}

func TestDeployerPullPullsEnvironmentImagesAfterTheCompose(t *testing.T) {
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	set := map[string]string{"RUNNER_IMAGE": "reg.example.test/demo/runner:1.1.0"}
	if err := d.Pull(context.Background(), envImageStack(t), set, nil); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 || r.calls[1].Args[0] != "pull" || r.calls[1].Args[1] != set["RUNNER_IMAGE"] {
		t.Fatalf("calls = %+v", r.calls)
	}
}

// The fingerprints come from the running containers, so an image only an environment variable names, which no
// container runs, neither adds nor lacks one.
func TestImageFingerprintsIgnoreAnEnvironmentImage(t *testing.T) {
	st := envImageStack(t)
	r := dockerRunner{ps: psTwo, imageOf: map[string]string{cWeb: idA, cDB: idB}, digests: map[string]string{idA: `[]`, idB: `[]`}}
	x := &Executor{Runner: &r, Env: []string{"PATH=/bin"}}
	got, err := x.ImageFingerprints(context.Background(), st, &fakeLog{})
	if err != nil || len(got) != 2 {
		t.Fatalf("fingerprints = %+v, err %v", got, err)
	}
}
