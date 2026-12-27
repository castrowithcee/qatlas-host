package main

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type finalCheckFile struct {
	Jobs struct {
		Part struct {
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
		} `yaml:"part"`
	} `yaml:"jobs"`
}

func TestFinalCheckCoverage(t *testing.T) {
	workflow, err := os.ReadFile(".github/workflows/final-check.yml")
	if err != nil {
		t.Fatal(err)
	}
	sections, err := os.ReadFile("e2e/sections.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, gap := range finalCheckGaps(workflow, sections) {
		t.Error(gap)
	}
}

// shellBlock returns the lines of the single-quoted assignment name='...' in a shell script.
func shellBlock(script, name string) []string {
	_, rest, ok := strings.Cut(script, "\n"+name+"='")
	if !ok {
		return nil
	}
	body, _, _ := strings.Cut(rest, "\n'")
	return strings.Split(strings.TrimSpace(body), "\n")
}

// finalCheckGaps lists what the parts of the final check leave uncovered.
func finalCheckGaps(workflow, sectionsScript []byte) []string {
	var wf finalCheckFile
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		return []string{"final-check.yml does not parse: " + err.Error()}
	}
	script := string(sectionsScript)
	needs := map[string][]string{}
	for _, line := range shellBlock(script, "scenario_needs") {
		if f := strings.Fields(line); len(f) > 0 {
			needs[f[0]] = f[1:]
		}
	}
	var registered []string
	for _, line := range shellBlock(script, "scenario_register") {
		if f := strings.Fields(line); len(f) > 0 {
			registered = append(registered, f[0])
		}
	}
	if len(needs) == 0 || len(registered) == 0 {
		return []string{"scenario_register or scenario_needs not found in e2e/sections.sh"}
	}
	gaps := sectionGaps(wf, needs, registered)
	gaps = append(gaps, commandGaps(wf)...)
	gaps = append(gaps, rhelGaps(wf, needs, shellBlock(script, "scenario_rhel"))...)
	gaps = append(gaps, needsGaps(workflow)...)
	gaps = append(gaps, scenarioStepGaps(wf)...)
	return append(gaps, reportGaps(workflow)...)
}

// needsGaps checks that the job final-check waits for every job but the report, so each one counts in its result.
func needsGaps(workflow []byte) []string {
	var wf struct {
		Jobs map[string]struct {
			Needs any `yaml:"needs"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		return []string{"final-check.yml does not parse: " + err.Error()}
	}
	waits := map[string]bool{}
	switch n := wf.Jobs["final-check"].Needs.(type) {
	case string:
		waits[n] = true
	case []any:
		for _, j := range n {
			waits[fmt.Sprint(j)] = true
		}
	}
	var gaps []string
	for _, job := range slices.Sorted(maps.Keys(wf.Jobs)) {
		if job != "final-check" && job != "report" && !waits[job] {
			gaps = append(gaps, fmt.Sprintf("the job final-check does not wait for the job %q", job))
		}
	}
	return gaps
}

// rockyOnly are the sections whose units do nothing on the Debian host.
var rockyOnly = []string{"firewalld", "firewalld-containers", "recipe-corrections"}

// sectionGaps checks that the parts of the Debian host together run every registered section, with the sections
// they need; those of rockyOnly are left to rhelGaps.
func sectionGaps(wf finalCheckFile, needs map[string][]string, registered []string) []string {
	var gaps []string
	covered := map[string]bool{}
	var add func(string)
	add = func(s string) {
		if covered[s] {
			return
		}
		covered[s] = true
		for _, n := range needs[s] {
			add(n)
		}
	}
	for _, p := range wf.Jobs.Part.Strategy.Matrix.Include {
		for _, s := range strings.Fields(p["sections"]) {
			if _, ok := needs[s]; !ok {
				gaps = append(gaps, fmt.Sprintf("part %q names the unknown section %q", p["part"], s))
				continue
			}
			if p["host"] == "" {
				add(s)
			}
		}
	}
	var missing []string
	for _, s := range slices.Compact(slices.Sorted(slices.Values(registered))) {
		if !covered[s] && !slices.Contains(rockyOnly, s) {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		gaps = append(gaps, "no part of final-check.yml runs the sections "+strings.Join(missing, ", "))
	}
	return gaps
}

// rhelGaps checks that every release of the Rocky host runs all sections of scenario_rhel, and nothing else.
func rhelGaps(wf finalCheckFile, needs map[string][]string, rhel []string) []string {
	if len(rhel) == 0 {
		return []string{"scenario_rhel not found in e2e/sections.sh"}
	}
	var gaps []string
	for _, s := range rhel {
		if _, ok := needs[s]; !ok {
			gaps = append(gaps, fmt.Sprintf("scenario_rhel names the unknown section %q", s))
		}
	}
	ran := map[string]map[string]bool{"rocky9": {}, "rocky10": {}}
	for _, p := range wf.Jobs.Part.Strategy.Matrix.Include {
		host := p["host"]
		if host == "" {
			continue
		}
		if _, ok := ran[host]; !ok {
			gaps = append(gaps, fmt.Sprintf("part %q names the unknown host %q", p["part"], host))
			continue
		}
		for _, s := range strings.Fields(p["sections"]) {
			ran[host][s] = true
			if !slices.Contains(rhel, s) {
				gaps = append(gaps, fmt.Sprintf("part %q runs %q on %s, which is not in scenario_rhel", p["part"], s, host))
			}
		}
	}
	for host, sections := range ran {
		for _, s := range rhel {
			if !sections[s] {
				gaps = append(gaps, fmt.Sprintf("no part runs the section %q on %s", s, host))
			}
		}
	}
	return gaps
}

// commandGaps checks that an existing part runs `just test` and one runs `just test-ext`.
func commandGaps(wf finalCheckFile) []string {
	parts := map[string]bool{}
	for _, p := range wf.Jobs.Part.Strategy.Matrix.Include {
		parts[p["part"]] = true
	}
	ifPart := regexp.MustCompile(`matrix\.part == '([^']+)'`)
	var gaps []string
	for _, cmd := range []string{"just test", "just test-ext"} {
		found := false
		for _, st := range wf.Jobs.Part.Steps {
			m := ifPart.FindStringSubmatch(st.If)
			for _, line := range strings.Split(st.Run, "\n") {
				if strings.TrimSpace(line) == cmd && m != nil && parts[m[1]] {
					found = true
				}
			}
		}
		if !found {
			gaps = append(gaps, fmt.Sprintf("no part runs %q: need a step with `if: matrix.part == '<part>'` of an existing part", cmd))
		}
	}
	return gaps
}

// scenarioStepGaps checks that a step hands matrix.sections to `just test-e2e` through an env variable, and
// matrix.host as E2E_HOST to it and to `just deps`.
func scenarioStepGaps(wf finalCheckFile) []string {
	for _, st := range wf.Jobs.Part.Steps {
		for k, v := range st.Env {
			if strings.Contains(v, "matrix.sections") && regexp.MustCompile(`just test-e2e \$`+k+`\b`).MatchString(st.Run) {
				if !strings.Contains(st.Env["E2E_HOST"], "matrix.host") {
					return []string{"the step of `just test-e2e $" + k + "` does not set E2E_HOST from matrix.host"}
				}
				return nil
			}
		}
	}
	return []string{"no step passes matrix.sections through an env variable to `just test-e2e $VAR`"}
}

type workflowStep struct {
	If  string `yaml:"if"`
	Run string `yaml:"run"`
}

type workflowJobs struct {
	Jobs map[string]struct {
		If    string         `yaml:"if"`
		Steps []workflowStep `yaml:"steps"`
	} `yaml:"jobs"`
}

// reportGaps checks that only runs on main touch issues, that a red run comments on an open issue before it
// opens one, and that a green run closes it.
func reportGaps(workflow []byte) []string {
	var wf workflowJobs
	if err := yaml.Unmarshal(workflow, &wf); err != nil {
		return []string{"final-check.yml does not parse: " + err.Error()}
	}
	var gaps []string
	onFailure, onSuccess := false, false
	for _, name := range slices.Sorted(maps.Keys(wf.Jobs)) {
		job := wf.Jobs[name]
		if !slices.ContainsFunc(job.Steps, func(st workflowStep) bool { return strings.Contains(st.Run, "gh issue") }) {
			continue
		}
		if !strings.Contains(job.If, "github.ref == 'refs/heads/main'") {
			gaps = append(gaps, fmt.Sprintf("job %q touches issues on every branch: its if needs github.ref == 'refs/heads/main'", name))
		}
		if !strings.Contains(job.If, "!cancelled()") {
			gaps = append(gaps, fmt.Sprintf("job %q must run on red and green results: its if needs !cancelled()", name))
		}
		for _, st := range job.Steps {
			if strings.Contains(st.If, "result == 'failure'") && strings.Contains(st.Run, "gh issue comment") &&
				strings.Contains(st.Run, "gh issue create") {
				onFailure = true
			}
			if strings.Contains(st.If, "result == 'success'") && strings.Contains(st.Run, "gh issue close") {
				onSuccess = true
			}
		}
	}
	if !onFailure {
		gaps = append(gaps, "no step comments on an open issue or opens one when the final check fails")
	}
	if !onSuccess {
		gaps = append(gaps, "no step closes the open issue when the final check passes")
	}
	return gaps
}

func TestFinalCheckGapsDetected(t *testing.T) {
	workflow, err := os.ReadFile(".github/workflows/final-check.yml")
	if err != nil {
		t.Fatal(err)
	}
	sections, err := os.ReadFile("e2e/sections.sh")
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(string) string{
		"part removed":    func(s string) string { return strings.Replace(s, "sections: source-git", "sections: source-local", 1) },
		"unknown section": func(s string) string { return strings.Replace(s, "sections: heal", "sections: no-such-section", 1) },
		"test-ext gone":   func(s string) string { return strings.Replace(s, "just test-ext", "true", 1) },
		"rocky10 gone":    func(s string) string { return strings.Replace(s, "host: rocky10", "host: rocky9", 1) },
		"host unused": func(s string) string {
			return strings.Replace(s, "E2E_HOST: ${{ matrix.host }}", "E2E_HOST: debian", 1)
		},
		"sections unused": func(s string) string { return strings.Replace(s, "just test-e2e $SECTIONS", "just test-e2e", 1) },
		"selinux-vm not awaited": func(s string) string {
			return strings.Replace(s, "needs: [part, selinux-vm, restore-vm, user-install]", "needs: [part, restore-vm, user-install]", 1)
		},
		"restore-vm not awaited": func(s string) string {
			return strings.Replace(s, "needs: [part, selinux-vm, restore-vm, user-install]", "needs: [part, selinux-vm, user-install]", 1)
		},
		"user-install not awaited": func(s string) string {
			return strings.Replace(s, "needs: [part, selinux-vm, restore-vm, user-install]", "needs: [part, selinux-vm, restore-vm]", 1)
		},
		"report on every branch": func(s string) string {
			return strings.Replace(s, " && github.ref == 'refs/heads/main'", "", 1)
		},
		"report only when red": func(s string) string { return strings.Replace(s, "!cancelled()", "failure()", 1) },
		"red always opens":     func(s string) string { return strings.Replace(s, "gh issue comment", "gh issue create", 1) },
		"green keeps it open":  func(s string) string { return strings.Replace(s, "gh issue close", "echo", 1) },
	} {
		mutated := mutate(string(workflow))
		if mutated == string(workflow) {
			t.Fatalf("%s: mutation did not apply", name)
		}
		if len(finalCheckGaps([]byte(mutated), sections)) == 0 {
			t.Errorf("%s: no gap reported", name)
		}
	}
}
