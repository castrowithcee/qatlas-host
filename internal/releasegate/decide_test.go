package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const tree = "1111111111111111111111111111111111111111"

func greenRuns() []checkRun {
	return []checkRun{{ID: 1, Name: "test", Status: "completed", Conclusion: "success"}, {ID: 2, Name: "other", Status: "completed", Conclusion: "failure"}}
}

func proofStatus(id int64, state, tree string) commitStatus {
	return commitStatus{ID: id, Context: statusContext, State: state, Description: "tree=" + tree + " scenario and acceptance passed"}
}

type verifyCase struct {
	name     string
	version  string
	ref      string
	exists   bool
	runs     []checkRun
	statuses []commitStatus
	want     string // empty means success
	reason   string
}

func verifyCases() []verifyCase {
	const main = "refs/heads/main"
	green := []commitStatus{proofStatus(5, "success", tree)}
	return []verifyCase{
		{"success", "v1.2.3", main, false, greenRuns(), green, "", ""},
		{"newest CI rerun green", "v1.2.3", main, false,
			[]checkRun{{ID: 1, Name: "test", Status: "completed", Conclusion: "failure"}, {ID: 7, Name: "test", Status: "completed", Conclusion: "success"}}, green, "", ""},
		{"newest proof green after red", "v1.2.3", main, false, greenRuns(),
			[]commitStatus{proofStatus(9, "success", tree), proofStatus(3, "failure", tree)}, "", ""},
		{"bad version", "v1.2", main, false, greenRuns(), green, "not a valid", reasonVersion},
		{"prerelease", "v1.2.3-rc1", main, false, greenRuns(), green, "not a valid", reasonVersion},
		{"other branch", "v1.2.3", "refs/heads/x", false, greenRuns(), green, "refs/heads/main", reasonRef},
		{"existing tag", "v1.2.3", main, true, greenRuns(), green, "already exists", reasonTagExists},
		{"no CI", "v1.2.3", main, false, nil, green, "no CI run", reasonNoCI},
		{"CI running", "v1.2.3", main, false, []checkRun{{ID: 1, Name: "test", Status: "in_progress"}}, green, "still in_progress", reasonCIRunning},
		{"CI red", "v1.2.3", main, false, []checkRun{{ID: 1, Name: "test", Status: "completed", Conclusion: "failure"}}, green, "ended with failure", reasonCIFailed},
		{"CI newest rerun red", "v1.2.3", main, false,
			[]checkRun{{ID: 1, Name: "test", Status: "completed", Conclusion: "success"}, {ID: 2, Name: "test", Status: "completed", Conclusion: "failure"}}, green, "ended with failure", reasonCIFailed},
		{"green CI without proof", "v1.2.3", main, false, greenRuns(), nil, "no \"qhost/final-check\" status", reasonNoProof},
		{"foreign status only", "v1.2.3", main, false, greenRuns(), []commitStatus{{ID: 1, Context: "other", State: "success"}}, "no \"qhost", reasonNoProof},
		{"proof pending", "v1.2.3", main, false, greenRuns(), []commitStatus{proofStatus(1, "pending", tree)}, "pending", reasonProofRunning},
		{"proof red", "v1.2.3", main, false, greenRuns(), []commitStatus{proofStatus(1, "failure", tree)}, "is failure", reasonProofFailed},
		{"proof error", "v1.2.3", main, false, greenRuns(), []commitStatus{proofStatus(1, "error", tree)}, "is error", reasonProofFailed},
		{"newest proof red after green", "v1.2.3", main, false, greenRuns(),
			[]commitStatus{proofStatus(3, "success", tree), proofStatus(4, "failure", tree)}, "is failure", reasonProofFailed},
		{"proof for another tree", "v1.2.3", main, false, greenRuns(),
			[]commitStatus{proofStatus(1, "success", strings.Repeat("2", 40))}, "does not attest the tree", reasonProofTree},
		{"proof without tree", "v1.2.3", main, false, greenRuns(),
			[]commitStatus{{ID: 1, Context: statusContext, State: "success", Description: "ok"}}, "does not attest the tree", reasonProofTree},
	}
}

func TestVerify(t *testing.T) {
	for _, tt := range verifyCases() {
		t.Run(tt.name, func(t *testing.T) {
			err := verify(tt.version, tt.ref, lookups{
				tagExists: func() (bool, error) { return tt.exists, nil },
				checks:    func() ([]checkRun, error) { return tt.runs, nil },
				statuses:  func() ([]commitStatus, error) { return tt.statuses, nil },
				tree:      func() (string, error) { return tree, nil },
			})
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected refusal: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.want)
			}
			if r, ok := errors.AsType[*refusal](err); !ok || r.reason != tt.reason {
				t.Fatalf("refusal of %v, want reason %q", err, tt.reason)
			}
		})
	}
}

func TestVerifySkipsLookupsForInvalidRequests(t *testing.T) {
	l := lookups{
		tagExists: func() (bool, error) { t.Fatal("lookup must not run"); return false, nil },
	}
	if verify("bad", releaseRef, l) == nil || verify("v1.0.0", "refs/heads/x", l) == nil {
		t.Fatal("invalid request accepted")
	}
}

func TestVerifyRefusesWhenStateCannotBeRead(t *testing.T) {
	boom := errors.New("network down")
	ok := lookups{
		tagExists: func() (bool, error) { return false, nil },
		checks:    func() ([]checkRun, error) { return greenRuns(), nil },
		statuses:  func() ([]commitStatus, error) { return []commitStatus{proofStatus(1, "success", tree)}, nil },
		tree:      func() (string, error) { return tree, nil },
	}
	for name, mutate := range map[string]func(*lookups){
		"tag":      func(l *lookups) { l.tagExists = func() (bool, error) { return false, boom } },
		"checks":   func(l *lookups) { l.checks = func() ([]checkRun, error) { return nil, boom } },
		"statuses": func(l *lookups) { l.statuses = func() ([]commitStatus, error) { return nil, boom } },
		"tree":     func(l *lookups) { l.tree = func() (string, error) { return "", boom } },
	} {
		l := ok
		mutate(&l)
		err := verify("v1.0.0", releaseRef, l)
		if r, isRefusal := errors.AsType[*refusal](err); !errors.Is(err, boom) || !isRefusal || r.reason != reasonUnreadable {
			t.Fatalf("%s lookup error = %v", name, err)
		}
	}
}

// Every verify reason needs a step of the workflow named after it, or a refusal would not say why.
func TestWorkflowNamesEveryReason(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{reasonVersion, reasonRef, reasonTagExists, reasonUnreadable, reasonNoCI, reasonCIRunning,
		reasonCIFailed, reasonNoProof, reasonProofRunning, reasonProofFailed, reasonProofTree} {
		if !strings.Contains(string(data), "steps.verify.outputs.reason == '"+reason+"'") {
			t.Errorf("release.yml has no step for reason %q", reason)
		}
	}
}
