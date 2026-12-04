package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// sharedRig deploys web with APP_VERSION as the tag of the app and the db image and of a second app service.
func sharedRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, "web")
	body := "services:\n  app:\n    image: " + appRepo + ":${APP_VERSION}\n  app2:\n    image: " + appRepo + ":${APP_VERSION}\n" +
		"  db:\n    image: " + dbRepo + ":${APP_VERSION}\n"
	env := "APP_VERSION=1.0.0\n"
	for name, content := range map[string]string{"compose.yaml": body, ".env": env} {
		if err := os.WriteFile(filepath.Join(r.wc, "web", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r.copy.files[commit(1)] = map[string][]byte{"web/.env": []byte(env)}
	r.deployAll()
	return r
}

func sharedSource(appVersion, dbVersion string) PromoteSource {
	src := source("STAGE_APP=" + appVersion + "\nSTAGE_DB=" + dbVersion + "\n")
	src.Images = append(src.Images, stacks.ImageVar{Image: dbRepo, Var: "STAGE_DB", Source: stacks.SourceEnv})
	return src
}

func TestPromoteOfASharedVariableIsOneStepWhenTheSourceAgrees(t *testing.T) {
	r := sharedRig(t)
	src := sharedSource("1.2.0", "1.2.0")
	res, err := r.eng.Promote(context.Background(), "web", src, commit(9), registryCheck, nil)
	if err != nil || res.Result != ResultSucceeded || len(res.Steps) != 1 ||
		!reflect.DeepEqual(res.Steps[0], VersionStep{Variable: "APP_VERSION", From: "1.0.0", To: "1.2.0"}) {
		t.Fatalf("promote: %v %+v", err, res)
	}
	if r.copy.called("commit") != 1 || !strings.Contains(r.env(), "APP_VERSION=1.2.0") {
		t.Fatalf("commits %d env %q", r.copy.called("commit"), r.env())
	}
}

func TestPromoteOfASharedVariableRefusesImagesInDifferentVersions(t *testing.T) {
	r := sharedRig(t)
	_, err := r.eng.PreviewPromote(context.Background(), "web", sharedSource("1.2.0", "1.1.0"), registryCheck, nil)
	if !errors.Is(err, ErrSharedVariable) || !strings.Contains(err.Error(), "APP_VERSION") ||
		!strings.Contains(err.Error(), appRepo+" 1.2.0") || !strings.Contains(err.Error(), dbRepo+" 1.1.0") {
		t.Fatalf("err = %v", err)
	}
	// a source that runs only one of the images cannot say which version the variable takes
	_, err = r.eng.PreviewPromote(context.Background(), "web", source("STAGE_APP=1.2.0\n"), registryCheck, nil)
	if !errors.Is(err, ErrSharedVariable) || !strings.Contains(err.Error(), dbRepo+" (not run by the source)") {
		t.Fatalf("partial err = %v", err)
	}
	if len(r.dep.stepsOf("web")) != 0 {
		t.Fatal("something ran")
	}
}

func TestPromoteOfASharedVariableJudgesEveryImage(t *testing.T) {
	r := sharedRig(t)
	writeSettings(t, r.wc, "web", "version: 1\npromote:\n  compare_images: true\n")
	src := sharedSource("1.2.0", "1.2.0")
	src.State.Images = []ImageFingerprint{{Image: appRepo + ":1.2.0", RepoDigest: regDigest, ImageID: fpID}}
	_, err := r.eng.PreviewPromote(context.Background(), "web", src, registryCheck, digestIs(regDigest))
	if !errors.Is(err, ErrNoFingerprint) || !strings.Contains(err.Error(), dbRepo) {
		t.Fatalf("err = %v", err)
	}
	src.State.Images = append(src.State.Images, ImageFingerprint{Image: dbRepo + ":1.2.0", RepoDigest: regDigest, ImageID: fpID})
	prev, err := r.eng.PreviewPromote(context.Background(), "web", src, registryCheck, digestIs(regDigest))
	if err != nil || len(prev.Steps) != 1 || len(prev.expect) != 2 {
		t.Fatalf("preview: %v %+v", err, prev)
	}
}

func TestOneImageInSeveralServicesIsOneGroupOfOne(t *testing.T) {
	images := []stacks.ImageVar{
		{Service: "a", Image: appRepo, Var: "APP_VERSION"}, {Service: "b", Image: appRepo, Var: "APP_VERSION"},
		{Service: "c", Image: dbRepo, Var: "DB_VERSION"},
	}
	groups := variableGroups(images)
	if len(groups) != 2 || len(groups[0]) != 1 || len(groups[1]) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
	to, ok, err := sharedVersion(groups[0], map[string]string{appRepo: "1.2.0"})
	if to != "1.2.0" || !ok || err != nil {
		t.Fatalf("version = %q %v %v", to, ok, err)
	}
}

func TestSkippedVariablesNameEachWholeImageVariableOnceWithItsReason(t *testing.T) {
	images := []stacks.ImageVar{
		{Var: "APP_TAG", Image: "demo/app"},
		{Var: "DB_IMAGE", Image: "demo/db", Whole: true},
		{Var: "RUNNER_IMAGE", Image: "demo/runner", Whole: true, Origin: stacks.OriginEnvironment},
		{Var: "RUNNER_IMAGE", Image: "demo/runner", Whole: true, Origin: stacks.OriginEnvironment},
	}
	got := skippedVariables(images)
	want := []PromoteSkip{{"DB_IMAGE", skipWholeImage}, {"RUNNER_IMAGE", skipEnvironment}}
	if !slices.Equal(got, want) {
		t.Errorf("skipped = %+v", got)
	}
}
