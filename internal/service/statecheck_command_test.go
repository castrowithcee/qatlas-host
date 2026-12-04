package service_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// stateCheckHost is a service whose state directory lies below a doctor root, as the doctor reads it.
func stateCheckHost(t *testing.T) (h *harness, root string) {
	t.Helper()
	root = t.TempDir()
	unit := filepath.Join(root, deploysetup.UnitPath())
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, packaging.DeployUnit, 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, doctor.DeployStateDir)
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	return startWith(t, nil, func(c *service.Config) { c.StateDir = state }), root
}

// storedFindings runs the check of the stored state of the deploy service as root (the files) or as an
// administrator (the service).
func storedFindings(t *testing.T, h *harness, root string, asRoot bool) []kit.Finding {
	t.Helper()
	reg, err := doctor.New(doctor.Env{
		Root: root, IsRoot: func() bool { return asRoot },
		Ask: func(_ context.Context, target, command string, result any) error {
			if target != doctor.TargetDeploy {
				t.Errorf("asked %q", target)
			}
			return h.call(command, nil, result)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := reg.Run(context.Background(), "deploy-stored")
	if err != nil {
		t.Fatal(err)
	}
	var out []kit.Finding
	for _, f := range report.Findings {
		if f.Check == "deploy-stored" {
			f.Repair = nil // closures differ; the sentence of the repair is not under test
			out = append(out, f)
		}
	}
	return out
}

func TestStateCheckThroughTheServiceEqualsTheFiles(t *testing.T) {
	h, root := stateCheckHost(t)
	if got := storedFindings(t, h, root, false); len(got) != 1 || got[0].Severity != kit.SeverityOK {
		t.Fatalf("intact state through the service = %+v", got)
	}
	state := filepath.Join(root, doctor.DeployStateDir)
	for name, content := range map[string]string{
		"sources.json":     `{"version":99,"sources":[]}`,
		"stacks-repo.json": `{"version":0}`,
		"grants.json":      `no object here`,
	} {
		if err := os.WriteFile(filepath.Join(state, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	viaFiles, viaService := storedFindings(t, h, root, true), storedFindings(t, h, root, false)
	if len(viaFiles) != 3 || viaFiles[0].Severity != kit.SeverityError {
		t.Fatalf("findings through the files = %+v", viaFiles)
	}
	if !reflect.DeepEqual(viaFiles, viaService) {
		t.Fatalf("through the files:\n%+v\nthrough the service:\n%+v", viaFiles, viaService)
	}
	for _, f := range viaService {
		if strings.Contains(f.Subject+f.Cause, root) {
			t.Errorf("finding shows the root: %+v", f)
		}
	}
}

func TestStateCheckAnswersNamesAndNumbersOnly(t *testing.T) {
	h, root := stateCheckHost(t)
	const secret = "example-secret-value-1234"
	file := filepath.Join(root, doctor.DeployStateDir, "sources.json")
	if err := os.WriteFile(file, []byte(`{"version":99,"token":"`+secret+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var res control.StateCheckResult
	if err := h.call(control.StateCheckCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	want := control.StateRefusal{File: file, Kind: control.StateRefusalFormat, Field: "version", Found: 99, Present: true, Expected: 2}
	if len(res.Refusals) != 1 || res.Refusals[0] != want {
		t.Fatalf("refusals = %+v, want %+v", res.Refusals, want)
	}
}
