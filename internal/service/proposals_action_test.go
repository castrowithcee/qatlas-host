package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func actionHarness(t *testing.T) *proposalHarness {
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(name string) bool { return name == "web" }
	return h
}

func TestStackActionProposalIsStoredAsSubmitted(t *testing.T) {
	for _, action := range control.StackActions {
		t.Run(action, func(t *testing.T) {
			h := actionHarness(t)
			info, err := h.submit(admin, control.ProposalKindStackAction, `{"stack":"web","action":"`+action+`","reason":"why"}`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := h.show(info.ID)
			if err != nil {
				t.Fatal(err)
			}
			var c control.ProposalStackAction
			if err := json.Unmarshal(got.Content, &c); err != nil {
				t.Fatal(err)
			}
			if c != (control.ProposalStackAction{Stack: "web", Action: action, Reason: "why"}) {
				t.Fatalf("content = %s", got.Content)
			}
		})
	}
}

func TestStackActionProposalRefusals(t *testing.T) {
	h := actionHarness(t)
	for name, tc := range map[string]struct{ content, code string }{
		"unknown stack":  {`{"stack":"other","action":"stop"}`, control.CodeNoSuchStack},
		"bad stack name": {`{"stack":"../web","action":"stop"}`, control.CodeInvalid},
		"no stack":       {`{"action":"stop"}`, control.CodeInvalid},
		"unknown action": {`{"stack":"web","action":"promote"}`, control.CodeInvalid},
		"hold action":    {`{"stack":"web","action":"pause"}`, control.CodeInvalid},
		"no action":      {`{"stack":"web"}`, control.CodeInvalid},
		"unknown field":  {`{"stack":"web","action":"stop","command":"true"}`, control.CodeInvalid},
		"control in why": {"{\"stack\":\"web\",\"action\":\"stop\",\"reason\":\"a\\u001bb\"}", control.CodeInvalid},
		"long reason":    {`{"stack":"web","action":"stop","reason":"` + strings.Repeat("x", control.ProposalMaxReasonChars+1) + `"}`, control.CodeInvalid},
		"trailing data":  {`{"stack":"web","action":"stop"} {}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.submit(admin, control.ProposalKindStackAction, tc.content)
			if codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// A proposal of an existing kind that the previous program stored, in the first format without a number, is
// still read, shown and listed after the new kind was added.
func TestStoredProposalOfAKnownKindInThePreviousFormatIsRead(t *testing.T) {
	h := actionHarness(t)
	const id = "p-0123456789abcdef"
	doc := `{"id":"` + id + `","kind":"stack-hold","content":{"stack":"web","action":"pause","base":"off"},"fingerprint":"` +
		`","submitter_uid":4100,"submitter_name":"example-admin","submitted":"2030-01-10T11:00:00Z","state":"open"}`
	path := filepath.Join(h.dir, id+".json")
	formatnumtest.Seed(t, path, doc)

	got, err := h.show(id)
	if err != nil || got.Kind != control.ProposalKindStackHold || got.State != control.ProposalOpen {
		t.Fatalf("show = %+v, %v", got, err)
	}
	var c control.ProposalStackHold
	if err := json.Unmarshal(got.Content, &c); err != nil || c.Stack != "web" || c.Action != control.HoldActionPause {
		t.Fatalf("content = %s, %v", got.Content, err)
	}
	list, err := h.p.List(t.Context(), nil)
	if err != nil || len(list.(control.ProposalListResult).Proposals) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	formatnumtest.Unchanged(t, path, doc)
}
