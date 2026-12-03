package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const rollbackRun = "20300110T120000Z-0123abcd"

// rollbackHarness gives the proposal harness a return check that answers the way back at head, or an error.
func rollbackHarness(t *testing.T, head string, checkErr error) *proposalHarness {
	t.Helper()
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(n string) bool { return n == "demo-stack" }
	h.hooks.rollbackCheck = func(_ context.Context, stack, run string) (control.ReturnCheckResult, error) {
		if checkErr != nil {
			return control.ReturnCheckResult{}, checkErr
		}
		return control.ReturnCheckResult{Stack: stack, Run: run, Head: head,
			Steps: []control.ReturnStepInfo{{Variable: "APP_VERSION", From: "2.0", To: "1.0"}}}, nil
	}
	return h
}

func TestRollbackProposalIsStoredBoundToRunAndHeadWithoutRoot(t *testing.T) {
	h := rollbackHarness(t, "head-one", nil)
	content := `{"stack":"demo-stack","run":"` + rollbackRun + `"}`
	info, err := h.submit(other, control.ProposalKindRollback, content)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := h.show(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	var c control.ProposalRollback
	if err := json.Unmarshal(shown.Content, &c); err != nil {
		t.Fatal(err)
	}
	if c.Stack != "demo-stack" || c.Run != rollbackRun || len(c.Base) != 64 {
		t.Fatalf("content %+v", c)
	}
	if strings.Contains(string(shown.Content), "data") {
		t.Fatalf("the content names a data choice: %s", shown.Content)
	}
	// Another head is another binding.
	moved := rollbackHarness(t, "head-two", nil)
	again, err := moved.submit(other, control.ProposalKindRollback, content)
	if err != nil || again.Fingerprint == info.Fingerprint {
		t.Fatalf("fingerprints %q and %q, %v", info.Fingerprint, again.Fingerprint, err)
	}
}

func TestRollbackProposalRefusals(t *testing.T) {
	notPossible := control.NewError(control.CodeNotUpdatable, "the run is not a successful update of the stack's versions")
	cases := map[string]struct {
		content  string
		checkErr error
		code     string
	}{
		"way back not possible": {`{"stack":"demo-stack","run":"` + rollbackRun + `"}`, notPossible, control.CodeNotUpdatable},
		"unknown stack":         {`{"stack":"nope-stack","run":"` + rollbackRun + `"}`, nil, control.CodeInvalid},
		"bad stack name":        {`{"stack":"../x","run":"` + rollbackRun + `"}`, nil, control.CodeInvalid},
		"bad run id":            {`{"stack":"demo-stack","run":"../x"}`, nil, control.CodeInvalid},
		"no run":                {`{"stack":"demo-stack"}`, nil, control.CodeInvalid},
		"keep_data":             {`{"stack":"demo-stack","run":"` + rollbackRun + `","keep_data":true}`, nil, control.CodeInvalid},
		"restore_data":          {`{"stack":"demo-stack","run":"` + rollbackRun + `","restore_data":true}`, nil, control.CodeInvalid},
		"data":                  {`{"stack":"demo-stack","run":"` + rollbackRun + `","data":"keep"}`, nil, control.CodeInvalid},
		"base":                  {`{"stack":"demo-stack","run":"` + rollbackRun + `","base":"x"}`, nil, control.CodeInvalid},
	}
	for name, c := range cases {
		h := rollbackHarness(t, "head-one", c.checkErr)
		if _, err := h.submit(other, control.ProposalKindRollback, c.content); err == nil || codeOf(t, err) != c.code {
			t.Errorf("%s: err = %v, want code %s", name, err, c.code)
		}
	}
}
