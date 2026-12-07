package hostservice

import (
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func testProposal(content string) control.ProposalSubmitArgs {
	return control.ProposalSubmitArgs{Kind: control.ProposalKindHostNotifyTest, Content: json.RawMessage(content)}
}

func TestAdministratorProposesATestOfAChannelOfTheHostAndRootApprovesItAndSendsIt(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(0)
	sender := &fakeSender{}
	e := startNotify(t, &peer, sender)
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	peer.Store(4100) // an administrator without root
	var info control.ProposalInfo
	if err := e.do(control.ProposalSubmitCommand, testProposal(`{"name":"ops"}`), &info); err != nil {
		t.Fatal(err)
	}
	if info.Kind != control.ProposalKindHostNotifyTest {
		t.Fatalf("info = %+v", info)
	}
	// Submitting sends nothing, and an administrator cannot approve.
	if len(sender.sent) != 0 {
		t.Fatalf("sent %d messages when submitting", len(sender.sent))
	}
	wantCode(t, e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil), control.CodeNotRoot)

	peer.Store(0)
	if err := e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.ProposalResultCommand, control.ProposalResultArgs{ID: info.ID, Fingerprint: info.Fingerprint, Applied: true}, nil); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(sender.sent))
	}
}

func TestProposalOfATestNamesAChannelThatExists(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(0)
	e := startNotify(t, &peer, &fakeSender{})
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	peer.Store(4100)
	for name, tc := range map[string]struct{ content, code string }{
		"unknown channel": {`{"name":"other"}`, control.CodeNoSuchChannel},
		"bad name":        {`{"name":"Ops Channel"}`, control.CodeInvalid},
		"no name":         {`{}`, control.CodeInvalid},
		"unknown field":   {`{"name":"ops","message":"hello"}`, control.CodeInvalid},
		"not an object":   {`"ops"`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, e.do(control.ProposalSubmitCommand, testProposal(tc.content), nil), tc.code)
		})
	}
	// The host service keeps no proposal of the kind of a deploy service.
	wantCode(t, e.do(control.ProposalSubmitCommand,
		control.ProposalSubmitArgs{Kind: control.ProposalKindNotifyTest, Content: json.RawMessage(`{"name":"ops"}`)}, nil), control.CodeInvalid)
}
