package service

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// A host that was updated and then went back to an older program keeps the proposals of the newer kinds in its
// store. The older program lists and shows them, refuses to submit the kind, and applies nothing for it.
func TestStoredProposalOfAKindThisProgramDoesNotKnowStaysReadable(t *testing.T) {
	h := newProposalHarness(t)
	const future = "future-kind"
	stateDir := filepath.Dir(h.dir)
	newer := proposals.New(stateDir, filepath.Join(filepath.Dir(stateDir), "passwd"), func() time.Time { return h.now }, h.hooks.log,
		func(_ context.Context, kind string, content json.RawMessage) (any, *control.Error) {
			if kind != future {
				return nil, invalid("unknown proposal kind")
			}
			return json.RawMessage(content), nil
		})
	raw, _ := json.Marshal(control.ProposalSubmitArgs{Kind: future, Content: json.RawMessage(`{"a":1}`)})
	v, err := newer.Submit(control.WithPeer(context.Background(), admin), raw)
	if err != nil {
		t.Fatal(err)
	}
	id := v.(control.ProposalInfo).ID

	got, err := h.show(id)
	if err != nil || got.Kind != future || got.State != control.ProposalOpen {
		t.Fatalf("show = %+v, %v", got, err)
	}
	list, err := h.p.List(context.Background(), nil)
	if err != nil || len(list.(control.ProposalListResult).Proposals) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if _, err := h.submit(admin, future, `{"a":1}`); codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("submit of the unknown kind = %v", err)
	}
	if _, err := h.submit(admin, control.ProposalKindSourceMove, `{"path":"/srv/example-app","into":"/srv/stacks"}`); err == nil {
		t.Fatal("a move was accepted without a preview")
	}
}
