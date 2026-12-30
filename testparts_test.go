package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// unitJobs are the jobs of a workflow as far as the parts of the Go tests go.
type unitJobs struct {
	Jobs map[string]struct {
		If       string `yaml:"if"`
		Needs    any    `yaml:"needs"`
		Strategy struct {
			Matrix struct {
				Include []map[string]string `yaml:"include"`
			} `yaml:"matrix"`
		} `yaml:"strategy"`
		Steps []struct {
			If  string            `yaml:"if"`
			Env map[string]string `yaml:"env"`
			Run string            `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// unitParts are the parts of scripts/test-part that job runs, and what keeps them from running.
func unitParts(workflow []byte, job string) (parts, gaps []string) {
	var wf unitJobs
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		return nil, []string{err.Error()}
	}
	for _, in := range wf.Jobs[job].Strategy.Matrix.Include {
		if in["unit"] != "" {
			parts = append(parts, in["unit"])
		}
	}
	for _, step := range wf.Jobs[job].Steps {
		if strings.Contains(step.Run, `just test-part "$UNIT"`) && step.Env["UNIT"] == "${{ matrix.unit }}" &&
			(step.If == "" || step.If == "matrix.unit != ''") {
			return parts, nil
		}
	}
	return parts, []string{fmt.Sprintf("no step of the job %q runs just test-part for every matrix.unit", job)}
}

// checksGaps lists what the required check of ci.yml lets through.
func checksGaps(workflow []byte) (gaps []string) {
	var wf unitJobs
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		return []string{err.Error()}
	}
	checks := wf.Jobs["checks"]
	if checks.If != "always()" {
		gaps = append(gaps, "the job checks is skipped, not red, when a job it waits for fails")
	}
	for _, job := range []string{"tests", "repeat"} {
		if needs, _ := checks.Needs.([]any); !slices.Contains(needs, any(job)) {
			gaps = append(gaps, fmt.Sprintf("the job checks does not wait for %q", job))
		}
	}
	if len(checks.Steps) != 1 || !strings.Contains(checks.Steps[0].Env["RESULTS"], "needs.*.result") ||
		!strings.Contains(checks.Steps[0].Run, `"$result" != success`) {
		gaps = append(gaps, "the job checks does not ask every result to be success")
	}
	return gaps
}

func goPackages(t *testing.T, command string, args ...string) []string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), command, args...).Output()
	if err != nil {
		t.Fatalf("%s %v: %v", command, args, err)
	}
	return strings.Fields(string(out))
}

func TestUnitPartsCoverEveryPackage(t *testing.T) {
	want := goPackages(t, "go", "list", "./...")
	slices.Sort(want)
	for file, job := range map[string]string{".github/workflows/ci.yml": "tests", ".github/workflows/final-check.yml": "part"} {
		workflow, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		parts, gaps := unitParts(workflow, job)
		for _, gap := range gaps {
			t.Errorf("%s: %s", file, gap)
		}
		var got []string
		for _, part := range parts {
			got = append(got, goPackages(t, "scripts/test-part", "-l", part)...)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the parts %v run %d packages, want each of the %d once", file, parts, len(got), len(want))
		}
	}
	// Only a run without a filter opens every screen.
	script, err := os.ReadFile("scripts/test-part")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "\nexec go test -count=1 $packages\n") {
		t.Error("scripts/test-part does not run every test of its packages")
	}
}

func TestTheRequiredCheckIsRedWithAnyOfItsJobs(t *testing.T) {
	workflow, err := os.ReadFile(".github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, gap := range checksGaps(workflow) {
		t.Error(gap)
	}
	for name, change := range map[string][2]string{
		"tests not awaited":  {"needs: [tests, repeat]", "needs: [repeat]"},
		"repeat not awaited": {"needs: [tests, repeat]", "needs: [tests]"},
		"skipped when red":   {"needs: [tests, repeat]\n    if: always()", "needs: [tests, repeat]"},
		"skipped is green":   {`"$result" != success`, `"$result" = failure`},
	} {
		changed := strings.Replace(string(workflow), change[0], change[1], 1)
		if changed == string(workflow) {
			t.Fatalf("%s: the change did not apply", name)
		}
		if len(checksGaps([]byte(changed))) == 0 {
			t.Errorf("%s: no gap reported", name)
		}
	}
}
