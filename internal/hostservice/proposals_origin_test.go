package hostservice

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// Nobody but the service itself submits as qhost: neither a user of the host, the account of the service or root over the
// socket, which is also the way of the MCP server, nor a control station over its channel.
func TestNoChannelSubmitsAsQhost(t *testing.T) {
	e, peer, _ := startReporting(t)
	change := json.RawMessage(`{"action":"user.lock","args":["example-reader"]}`)
	for _, uid := range []uint32{0, 4100} {
		peer.Store(uid)
		var info control.ProposalInfo
		if err := e.do(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindHostChange, Content: change, Reason: "from qhost itself"}, &info); err != nil {
			t.Fatal(err)
		}
		if info.Origin != "" || info.Suspicion != 0 || info.SubmitterName == control.ProposalQhostName {
			t.Fatalf("submitted by %d: %+v", uid, info)
		}
		for _, field := range []string{"origin", "suspicion", "submitter_name", "qhost"} {
			wantCode(t, e.do(control.ProposalSubmitCommand, map[string]any{"kind": control.ProposalKindHostChange, "content": change, field: "qhost"}, &info), control.CodeBadRequest)
			wantCode(t, e.do(control.ProposalSubmitCommand, map[string]any{"kind": control.ProposalKindHostChange,
				"content": map[string]any{"action": "user.lock", "args": []string{"example-reader"}, field: "qhost"}}, &info), control.CodeInvalid)
		}
	}
	peer.Store(proposeUID)
	for _, field := range []string{"origin", "suspicion", "station"} {
		err := ask(context.Background(), e.endpoint, "office", control.StationProposeCommand,
			map[string]any{"action": "user.lock", "args": []string{"example-reader"}, field: "qhost"}, &control.StationProposal{})
		wantCode(t, err, control.CodeBadRequest)
	}
	var mine control.StationProposal
	if err := ask(context.Background(), e.endpoint, "office", control.StationProposeCommand, lock, &mine); err != nil {
		t.Fatal(err)
	}
	peer.Store(0)
	var shown control.ProposalShowResult
	if err := e.do(control.ProposalShowCommand, control.ProposalIDArgs{ID: mine.ID}, &shown); err != nil || shown.Origin != "" || shown.Station != "office" {
		t.Fatalf("shown = %+v, %v", shown, err)
	}
}

// A suspicion shows its proposals, and everybody who reads the proposals sees their origin.
func TestSecurityShowsTheProposalsOfASuspicion(t *testing.T) {
	var peer atomic.Uint32
	e, p := answeringEnv(t, &peer)
	if p.Action != "address.block" || !slices.Equal(p.Args, []string{attacker, "24h"}) || p.State != control.ProposalOpen {
		t.Fatalf("proposal = %+v", p)
	}
	peer.Store(4100)
	var list control.ProposalListResult
	if err := e.do(control.ProposalListCommand, nil, &list); err != nil || len(list.Proposals) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if got := list.Proposals[0]; got.Origin != control.ProposalOriginQhost || got.Suspicion != 1 || got.SubmitterName != control.ProposalQhostName {
		t.Fatalf("listed = %+v", got)
	}
	wantCode(t, e.do(control.ProposalWithdrawCommand, control.ProposalIDArgs{ID: p.ID}, nil), control.CodeNotSubmitter)
}

func TestSecurityClearTakesTheProposalsBackAndTheLogTellsThemApart(t *testing.T) {
	var peer atomic.Uint32
	e, p := answeringEnv(t, &peer)
	if err := e.do(control.HostSecurityClearCommand, control.HostSecurityClearArgs{ID: 1, Reason: "was me"}, nil); err != nil {
		t.Fatal(err)
	}
	var shown control.ProposalShowResult
	if err := e.do(control.ProposalShowCommand, control.ProposalIDArgs{ID: p.ID}, &shown); err != nil || shown.State != control.ProposalWithdrawn || shown.Message != noteCleared {
		t.Fatalf("shown = %+v, %v", shown, err)
	}
	var own []string
	for _, r := range e.entries(t) {
		if strings.HasPrefix(r.Entry.Action, "proposal.own-") {
			own = append(own, r.Entry.Action)
			if r.Entry.ClientUID == nil || *r.Entry.ClientUID != uint32(os.Getuid()) {
				t.Fatalf("entry = %+v", r.Entry)
			}
		}
	}
	// The newest entry comes first.
	if !slices.Equal(own, []string{auditlog.OperationProposalOwnWithdraw, auditlog.OperationProposalOwnSubmit}) {
		t.Fatalf("own entries = %v", own)
	}
}

// answeringEnv starts the host service with an open suspicion that its first look answered with the block of the address.
func answeringEnv(t *testing.T, peer *atomic.Uint32) (env, control.HostCountermeasure) {
	t.Helper()
	hooks := newSecRig().hooks()
	hooks.Bans = func(context.Context) (control.SoftwareBansResult, error) {
		return control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: control.BanToolFail2ban, State: control.BanStateOK}}}, nil
	}
	e := startCfg(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(stateDir string, c *Config) {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			t.Fatal(err)
		}
		store, err := securitystore.Open(filepath.Join(stateDir, securitystore.File))
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		x := securitystore.Suspicion{Time: newSecRig().now, User: "demo", Address: attacker, Failures: 12}
		if _, err := store.AddSuspicion(context.Background(), x); err != nil {
			t.Fatal(err)
		}
		c.security = &hooks
	})
	var res control.HostSecurityResult
	testwait.Until(t, 10*time.Second, "the proposals of the suspicion", func() bool {
		res = control.HostSecurityResult{}
		return e.do(control.HostSecurityCommand, nil, &res) == nil && len(res.Suspicions) == 1 && len(res.Suspicions[0].Proposals) == 1
	})
	return e, res.Suspicions[0].Proposals[0]
}
