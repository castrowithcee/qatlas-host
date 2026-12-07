package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func serviceCmdHarness(t *testing.T, own bool) *proposalHarness {
	h := newProposalHarness(t)
	h.hooks.stackKnown = func(name string) bool { return name == "web" }
	h.hooks.channelKnown = func(name string) (bool, error) { return name == "ops", nil }
	h.hooks.ownWindow = func() (bool, error) { return own, nil }
	return h
}

func TestStackBackupProposalIsStoredAndRefusals(t *testing.T) {
	h := serviceCmdHarness(t, true)
	info, err := h.submit(admin, control.ProposalKindStackBackup, `{"stack":"web"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.show(info.ID); err != nil || string(got.Content) != `{"stack":"web"}` {
		t.Fatalf("show = %s, %v", got.Content, err)
	}
	for name, tc := range map[string]struct{ content, code string }{
		"unknown stack":  {`{"stack":"other"}`, control.CodeNoSuchStack},
		"bad stack name": {`{"stack":"../web"}`, control.CodeInvalid},
		"no stack":       {`{}`, control.CodeInvalid},
		"unknown field":  {`{"stack":"web","command":"true"}`, control.CodeInvalid},
		"trailing data":  {`{"stack":"web"} {}`, control.CodeInvalid},
		"not an object":  {`"web"`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindStackBackup, tc.content); codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestNotifyTestProposalNamesAChannelThatExists(t *testing.T) {
	h := serviceCmdHarness(t, true)
	if _, err := h.submit(admin, control.ProposalKindNotifyTest, `{"name":"ops"}`); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ content, code string }{
		"unknown channel": {`{"name":"other"}`, control.CodeNoSuchChannel},
		"bad name":        {`{"name":"Ops Channel"}`, control.CodeInvalid},
		"no name":         {`{}`, control.CodeInvalid},
		"message member":  {`{"name":"ops","message":"hello"}`, control.CodeInvalid},
		"secret member":   {`{"name":"ops","secret":"example"}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindNotifyTest, tc.content); codeOf(t, err) != tc.code {
				t.Fatalf("err = %v", err)
			}
		})
	}
	h.hooks.channelKnown = func(string) (bool, error) { return false, errors.New("read failed") }
	if _, err := h.submit(admin, control.ProposalKindNotifyTest, `{"name":"ops"}`); codeOf(t, err) != control.CodeInternal || strings.Contains(err.Error(), "read failed") {
		t.Fatalf("err = %v", err)
	}
}

func TestWindowResetProposalNeedsAnOwnWindow(t *testing.T) {
	h := serviceCmdHarness(t, true)
	info, err := h.submit(admin, control.ProposalKindWindowReset, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	var content map[string]any
	if got, _ := h.show(info.ID); json.Unmarshal(got.Content, &content) != nil || len(content) != 0 {
		t.Fatalf("content = %s", got.Content)
	}
	for name, content := range map[string]string{"member": `{"engine":"system"}`, "null": `null`, "array": `[]`, "empty": ``} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.submit(admin, control.ProposalKindWindowReset, content); codeOf(t, err) != control.CodeInvalid {
				t.Fatalf("err = %v", err)
			}
		})
	}
	follows := serviceCmdHarness(t, false)
	if _, err := follows.submit(admin, control.ProposalKindWindowReset, `{}`); codeOf(t, err) != control.CodeInvalid ||
		!strings.Contains(err.Error(), "host window") {
		t.Fatalf("err = %v", err)
	}
}
