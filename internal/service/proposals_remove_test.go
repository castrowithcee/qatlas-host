package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestNotifyRemoveProposalNamesAChannelThatExists(t *testing.T) {
	h := serviceCmdHarness(t, true)
	info, err := h.submit(admin, control.ProposalKindNotifyRemove, `{"name":"ops"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.show(info.ID); err != nil || string(got.Content) != `{"name":"ops"}` {
		t.Fatalf("show = %s, %v", got.Content, err)
	}
	for name, tc := range map[string]struct{ content, code string }{
		"unknown channel": {`{"name":"other"}`, control.CodeNoSuchChannel},
		"bad name":        {`{"name":"Ops Channel"}`, control.CodeInvalid},
		"no name":         {`{}`, control.CodeInvalid},
		"unknown field":   {`{"name":"ops","purge":true}`, control.CodeInvalid},
		"not an object":   {`"ops"`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindNotifyRemove, tc.content); codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
	h.hooks.channelKnown = func(string) (bool, error) { return false, errors.New("read failed") }
	if _, err := h.submit(admin, control.ProposalKindNotifyRemove, `{"name":"ops"}`); codeOf(t, err) != control.CodeInternal || strings.Contains(err.Error(), "read failed") {
		t.Fatalf("err = %v", err)
	}
}

func TestGrantRemoveProposalStoresTheGrantItNames(t *testing.T) {
	h, store := grantProposalHarness(t)
	g, _, err := store.Upsert(control.Grant{User: "example-primary", UID: other, Action: "stack.restart", Stack: "demo-stack"})
	if err != nil {
		t.Fatal(err)
	}
	info, err := h.submit(admin, control.ProposalKindGrantRemove, `{"id":"`+g.ID+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := h.show(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	var c control.ProposalGrantRemove
	if json.Unmarshal(got.Content, &c) != nil || c != (control.ProposalGrantRemove{ID: g.ID, User: "example-primary", Action: "stack.restart", Stack: "demo-stack"}) {
		t.Fatalf("content = %s", got.Content)
	}
	for name, tc := range map[string]struct{ content, code string }{
		"unknown grant":  {`{"id":"g-00000000"}`, control.CodeNoSuchGrant},
		"bad id":         {`{"id":"../g"}`, control.CodeInvalid},
		"no id":          {`{}`, control.CodeInvalid},
		"user supplied":  {`{"id":"` + g.ID + `","user":"someone"}`, control.CodeInvalid},
		"not an object":  {`[]`, control.CodeInvalid},
		"trailing value": {`{"id":"` + g.ID + `"} {}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindGrantRemove, tc.content); codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
	bare := newProposalHarness(t)
	if _, err := bare.submit(admin, control.ProposalKindGrantRemove, `{"id":"`+g.ID+`"}`); codeOf(t, err) != control.CodeInternal {
		t.Fatalf("without grants: %v", err)
	}
}

func TestCredentialDeleteProposalNamesAStoredCredentialAndHoldsNoValue(t *testing.T) {
	h := newProposalHarness(t)
	h.hooks.credentialKnown = func(name string) (bool, error) { return name == "github.com", nil }
	info, err := h.submit(admin, control.ProposalKindCredentialDelete, `{"name":"github.com"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.show(info.ID); err != nil || string(got.Content) != `{"name":"github.com"}` {
		t.Fatalf("show = %s, %v", got.Content, err)
	}
	for name, tc := range map[string]struct{ content, code string }{
		"unknown credential": {`{"name":"other"}`, control.CodeNoSuchCredential},
		"bad name":           {`{"name":"../x"}`, control.CodeInvalid},
		"no name":            {`{}`, control.CodeInvalid},
		"value member":       {`{"name":"github.com","value":"example-secret"}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindCredentialDelete, tc.content); codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
	h.hooks.credentialKnown = func(string) (bool, error) { return false, errors.New("read failed") }
	if _, err := h.submit(admin, control.ProposalKindCredentialDelete, `{"name":"github.com"}`); codeOf(t, err) != control.CodeInternal {
		t.Fatalf("read failure: %v", err)
	}
}
