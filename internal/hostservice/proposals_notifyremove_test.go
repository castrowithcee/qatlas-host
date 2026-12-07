package hostservice

import (
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func removeProposal(kind, content string) control.ProposalSubmitArgs {
	return control.ProposalSubmitArgs{Kind: kind, Content: json.RawMessage(content)}
}

func TestAdministratorProposesTheRemovalOfAChannelOfTheHostAndRootApprovesIt(t *testing.T) {
	var peer atomic.Uint32
	e := startNotify(t, &peer, &fakeSender{})
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	peer.Store(4100) // an administrator without root
	var info control.ProposalInfo
	if err := e.do(control.ProposalSubmitCommand, removeProposal(control.ProposalKindHostNotifyRemove, `{"name":"ops"}`), &info); err != nil {
		t.Fatal(err)
	}
	// Submitting removes nothing, and an administrator can neither approve nor remove.
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	wantCode(t, e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil), control.CodeNotRoot)
	wantCode(t, e.do(control.NotifyRemoveCommand, control.NotifyNameArgs{Name: "ops"}, nil), control.CodeNotRoot)

	peer.Store(0)
	if err := e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.NotifyRemoveCommand, control.NotifyNameArgs{Name: "ops"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 0 {
		t.Fatalf("list after = %+v, %v", list, err)
	}
}

func TestProposalOfARemovalNamesAChannelThatExists(t *testing.T) {
	var peer atomic.Uint32
	e := startNotify(t, &peer, &fakeSender{})
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	peer.Store(4100)
	for name, tc := range map[string]struct{ content, code string }{
		"unknown channel": {`{"name":"other"}`, control.CodeNoSuchChannel},
		"bad name":        {`{"name":"Ops Channel"}`, control.CodeInvalid},
		"no name":         {`{}`, control.CodeInvalid},
		"unknown field":   {`{"name":"ops","purge":true}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, e.do(control.ProposalSubmitCommand, removeProposal(control.ProposalKindHostNotifyRemove, tc.content), nil), tc.code)
		})
	}
	// The host service keeps no proposal of the kind of a deploy service.
	wantCode(t, e.do(control.ProposalSubmitCommand, removeProposal(control.ProposalKindNotifyRemove, `{"name":"ops"}`), nil), control.CodeInvalid)
}
