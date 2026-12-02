package service_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Identity data is never replaced: a project name, an image or a path that equals a value of an env file stays
// readable in the preview and in the inspection.
func TestMoveShowsIdentityDataThatEqualsAnEnvValue(t *testing.T) {
	h, into := moveSource(t, &fakeDocker{}, nil)
	files := projectFiles()
	files[".env"] = "WEB_VERSION=1.2.3\nCOMPOSE_PROJECT_NAME=demoproj\nIMAGE_NOTE=registry.example.test/demo/web\n"
	files["secrets.env"] = "DB_PASSWORD=demoproj\n"
	files["compose.yaml"] = "services:\n  app:\n    image: registry.example.test/demo/web:1.2.3\n"
	p := project(t, "demoproj", files)

	res := h.move(p, into)
	if len(res.Blocks) != 0 || res.Project != "demoproj" || res.NewProject != "demoproj" {
		t.Fatalf("result = %+v", res)
	}
	w, ok := issue(res.Warnings, control.MoveFixedTags)
	if !ok || len(w.Items) != 1 || w.Items[0] != "app: registry.example.test/demo/web" {
		t.Fatalf("fixed tags = %+v", res.Warnings)
	}

	st := inspectedStack(t, h.inspect(p, ""), "demoproj")
	if st.Project != "demoproj" || len(st.EnvFiles) == 0 || strings.Contains(strings.Join(st.EnvFiles, " "), "[redacted]") {
		t.Fatalf("inspected stack = %+v", st)
	}
}

func TestMoveNamesTheRealNewProjectInTheBlock(t *testing.T) {
	h, into := moveSource(t, &fakeDocker{}, nil)
	files := projectFiles()
	files[".env"] = "WEB_VERSION=1.2.3\nCOMPOSE_PROJECT_NAME=demoproj\n"
	files["secrets.env"] = "DB_PASSWORD=demoproj\n"
	res := h.move(project(t, "folder", files), into)
	if res.NewProject != "demoproj" {
		t.Fatalf("new project = %q", res.NewProject)
	}
	// The folder name differs from the pinned name, so nothing changes in the name.
	wantNoBlock(t, res, control.MoveProjectName)
}
