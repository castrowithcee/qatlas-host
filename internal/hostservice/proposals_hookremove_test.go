package hostservice

import (
	"net"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestHookRemoveProposalNamesAWebhookTheReceiverHasAndStoresItsStack(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(4100) // an administrator without root
	e := startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(c *Config) {
		c.Hooks = func() ([]control.ProposalHookRemove, error) {
			return []control.ProposalHookRemove{{ID: "h-0a1b2c3d", Stack: "web", Instance: "system"}}, nil
		}
	})
	var info control.ProposalInfo
	if err := e.do(control.ProposalSubmitCommand, removeProposal(control.ProposalKindHookRemove, `{"id":"h-0a1b2c3d"}`), &info); err != nil || info.ID == "" {
		t.Fatalf("info = %+v, %v", info, err)
	}
	var shown control.ProposalShowResult
	if err := e.do(control.ProposalShowCommand, control.ProposalIDArgs{ID: info.ID}, &shown); err != nil {
		t.Fatal(err)
	}
	if got, want := string(shown.Content), `{"id":"h-0a1b2c3d","stack":"web","instance":"system"}`; got != want {
		t.Fatalf("content %s, want %s", got, want)
	}
	wantCode(t, e.do(control.ProposalApproveCommand, control.ProposalApproveArgs{ID: info.ID, Fingerprint: info.Fingerprint}, nil), control.CodeNotRoot)
	for name, tc := range map[string]struct{ content, code string }{
		"unknown hook":  {`{"id":"h-ffffffff"}`, control.CodeNoSuchHook},
		"bad id":        {`{"id":"../etc"}`, control.CodeInvalid},
		"no id":         {`{}`, control.CodeInvalid},
		"unknown field": {`{"id":"h-0a1b2c3d","stack":"db"}`, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			wantCode(t, e.do(control.ProposalSubmitCommand, removeProposal(control.ProposalKindHookRemove, tc.content), nil), tc.code)
		})
	}
}

func TestHookRemoveProposalIsRefusedWithoutAReceiver(t *testing.T) {
	var peer atomic.Uint32
	peer.Store(4100)
	e := startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(*Config) {})
	wantCode(t, e.do(control.ProposalSubmitCommand, removeProposal(control.ProposalKindHookRemove, `{"id":"h-0a1b2c3d"}`), nil), control.CodeInvalid)
}
