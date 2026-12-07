package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

func promoteHarness(t *testing.T) *proposalHarness {
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(name string) bool { return name == "web" || name == "web-test" }
	return h
}

func TestStackPromoteProposalIsStoredAsSubmitted(t *testing.T) {
	h := promoteHarness(t)
	info, err := h.submit(admin, control.ProposalKindStackPromote, `{"stack":"web-test","source":"web","reason":"why"}`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.show(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	var c control.ProposalStackPromote
	if err := json.Unmarshal(got.Content, &c); err != nil || c != (control.ProposalStackPromote{Stack: "web-test", Source: "web", Reason: "why"}) {
		t.Fatalf("content = %s, %v", got.Content, err)
	}
}

func TestStackPromoteProposalRefusals(t *testing.T) {
	h := promoteHarness(t)
	for name, tc := range map[string]struct{ content, code string }{
		"unknown target": {`{"stack":"other","source":"web"}`, control.CodeNoSuchStack},
		"unknown source": {`{"stack":"web-test","source":"other"}`, control.CodeNoSuchStack},
		"same stack":     {`{"stack":"web","source":"web"}`, control.CodeInvalid},
		"bad name":       {`{"stack":"web-test","source":"../web"}`, control.CodeInvalid},
		"no source":      {`{"stack":"web-test"}`, control.CodeInvalid},
		"a version":      {`{"stack":"web-test","source":"web","version":"9.9.9"}`, control.CodeInvalid},
		"a commit":       {`{"stack":"web-test","source":"web","commit":"` + strings.Repeat("a", 40) + `"}`, control.CodeInvalid},
		"control in why": {"{\"stack\":\"web-test\",\"source\":\"web\",\"reason\":\"a\\u001bb\"}", control.CodeInvalid},
		"long reason":    {`{"stack":"web-test","source":"web","reason":"` + strings.Repeat("x", control.ProposalMaxReasonChars+1) + `"}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.submit(admin, control.ProposalKindStackPromote, tc.content)
			if codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func datadirHarness(t *testing.T, findings ...control.FindingInfo) *proposalHarness {
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(name string) bool { return name == "web" }
	h.hooks.stackStatus = func(name string) (control.StackStatus, bool) {
		return control.StackStatus{Name: name, Findings: findings}, name == "web"
	}
	return h
}

var missingFinding = control.FindingInfo{Kind: engine.FindingDataDirMissing, Dirs: []control.DirInfo{{Path: "data/db", Owner: "999:999"}}}

func TestStackDatadirProposalIsStoredInItsCanonicalForm(t *testing.T) {
	h := datadirHarness(t, missingFinding)
	for in, want := range map[string]control.ProposalStackDatadir{
		`{"stack":"web"}`: {Stack: "web", Mode: "0750"},
		`{"stack":"web","owner":"1000:1000","mode":"750","reason":"why"}`: {Stack: "web", Owner: "1000:1000", Mode: "0750", Reason: "why"},
	} {
		info, err := h.submit(admin, control.ProposalKindStackDatadir, in)
		if err != nil {
			t.Fatal(err)
		}
		got, err := h.show(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		var c control.ProposalStackDatadir
		if err := json.Unmarshal(got.Content, &c); err != nil || c != want {
			t.Fatalf("content = %s, %v, want %+v", got.Content, err, want)
		}
	}
}

func TestStackDatadirProposalRefusals(t *testing.T) {
	h := datadirHarness(t, missingFinding)
	for name, tc := range map[string]struct{ content, code string }{
		"unknown stack":  {`{"stack":"other"}`, control.CodeNoSuchStack},
		"bad stack":      {`{"stack":"../web"}`, control.CodeInvalid},
		"bad owner":      {`{"stack":"web","owner":"root"}`, control.CodeInvalid},
		"owner range":    {`{"stack":"web","owner":"4294967295:1"}`, control.CodeInvalid},
		"setuid mode":    {`{"stack":"web","mode":"4750"}`, control.CodeInvalid},
		"mode not octal": {`{"stack":"web","mode":"rwx"}`, control.CodeInvalid},
		"a path":         {`{"stack":"web","paths":["../../etc"]}`, control.CodeInvalid},
		"control in why": {"{\"stack\":\"web\",\"reason\":\"a\\u001bb\"}", control.CodeInvalid},
		"trailing data":  {`{"stack":"web"} {}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.submit(admin, control.ProposalKindStackDatadir, tc.content)
			if codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
	none := datadirHarness(t, control.FindingInfo{Kind: engine.FindingDataDirMissing})
	if _, err := none.submit(admin, control.ProposalKindStackDatadir, `{"stack":"web"}`); codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("without a missing directory: %v", err)
	}
}
