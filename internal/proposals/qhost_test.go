package proposals

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

// qhostHarness holds one proposal of qhost itself, on a host whose account of the service is a user with the name qhost.
func qhostHarness(t *testing.T) (*harness, Owned) {
	t.Helper()
	h := newHarness(t)
	passwd := filepath.Join(filepath.Dir(filepath.Dir(h.dir)), "passwd")
	if err := os.WriteFile(passwd, []byte("qhost:x:4200:4200::/:/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	own, err := h.submitAs(Qhost(7))
	if err != nil || own.Origin != control.ProposalOriginQhost || own.Suspicion != 7 || own.SubmitterName != control.ProposalQhostName {
		t.Fatalf("own = %+v, %v", own, err)
	}
	return h, own
}

func TestNoUserSubmitsAsQhost(t *testing.T) {
	h, own := qhostHarness(t)
	for uid, name := range map[uint32]string{4200: "qhost", uint32(os.Getuid()): "uid-" + strconv.Itoa(os.Getuid())} {
		got, err := h.submit(uid, kindExample, okContent)
		if err != nil || got.SubmitterName != name || got.Origin != "" || got.Suspicion != 0 || got.Fingerprint == own.Fingerprint {
			t.Fatalf("user %d = %+v, %v", uid, got, err)
		}
	}
	for _, field := range []string{`"origin":"qhost"`, `"suspicion":7`, `"submitter_name":"qhost itself"`} {
		raw := json.RawMessage(`{"kind":"example","content":{"name":"x"},` + field + `}`)
		if _, err := h.p.Submit(control.WithPeer(context.Background(), admin), raw); err == nil || codeOf(t, err) != control.CodeBadRequest {
			t.Fatalf("%s: %v", field, err)
		}
	}
}

func TestAProposalOfQhostBelongsToNoUser(t *testing.T) {
	h, own := qhostHarness(t)
	for _, uid := range []uint32{uint32(os.Getuid()), 4200, admin} {
		if uid == 0 {
			continue // root withdraws everything
		}
		if err := h.withdraw(uid, own.ID); err == nil || codeOf(t, err) != control.CodeNotSubmitter {
			t.Fatalf("withdraw of %d = %v", uid, err)
		}
	}
	if h.own(Qhost(0)) != 1 || h.own(Submitter{UID: uint32(os.Getuid())}) != 0 {
		t.Fatal("a list holds proposals of others")
	}
	shown, err := h.show(own.ID)
	if err != nil || shown.ProposalInfo != own.ProposalInfo || !Bound(shown) {
		t.Fatalf("show = %+v, %v", shown, err)
	}
	if shown.Origin = ""; Bound(shown) {
		t.Fatal("the fingerprint does not cover the origin")
	}
}

func TestQhostTakesOnlyItsOwnOpenProposalsBack(t *testing.T) {
	h := newHarness(t)
	own, _ := h.submitAs(Qhost(1))
	user, _ := h.submit(admin, kindExample, okContent)
	if done, err := h.p.Retire(user.ID, "why"); done || err != nil {
		t.Fatalf("retired the proposal of a user: %v", err)
	}
	if done, err := h.p.Retire(own.ID, "the suspicion was cleared"); !done || err != nil {
		t.Fatal(done, err)
	}
	if got, _ := h.show(own.ID); got.State != control.ProposalWithdrawn || got.Message != "the suspicion was cleared" {
		t.Fatalf("retired = %+v", got)
	}
	if done, err := h.p.Retire(own.ID, "again"); done || err != nil {
		t.Fatal(done, err)
	}
}

func TestTheProposalsOfQhostAreBoundedAndMakeRoom(t *testing.T) {
	var told int
	h := notifyingHarness(t, func(Submission) { told++ })
	first, err := h.submitAs(Qhost(1))
	if err != nil {
		t.Fatal(err)
	}
	for range control.ProposalMaxOpen - 1 {
		if _, err := h.submitAs(Qhost(1)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.submitAs(Qhost(2)); err == nil || codeOf(t, err) != control.CodeProposalLimit {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := h.p.Retire(first.ID, "why"); err != nil {
		t.Fatal(err)
	}
	for range maxStationStored + 5 {
		h.now = h.now.Add(time.Second)
		o, err := h.submitAs(Qhost(2))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.p.Retire(o.ID, "why"); err != nil {
			t.Fatal(err)
		}
	}
	if n := h.own(Qhost(0)); n != maxStationStored {
		t.Fatalf("kept %d", n)
	}
	if _, err := h.show(first.ID); err == nil {
		t.Fatal("the oldest closed one stayed")
	}
	if told != 0 {
		t.Fatalf("%d messages on proposals of qhost", told)
	}
}

func TestAMootProposalIsWithdrawnWithTheReason(t *testing.T) {
	h := newHarness(t)
	own, _ := h.submitAs(Qhost(1))
	approve, _ := json.Marshal(control.ProposalApproveArgs{ID: own.ID, Fingerprint: own.Fingerprint})
	if _, err := h.p.Approve(context.Background(), approve); err != nil {
		t.Fatal(err)
	}
	result, _ := json.Marshal(control.ProposalResultArgs{ID: own.ID, Fingerprint: own.Fingerprint, Moot: true, Message: "nothing to change"})
	v, err := h.p.Result(context.Background(), result)
	if err != nil {
		t.Fatal(err)
	}
	if got := v.(control.ProposalInfo); got.State != control.ProposalWithdrawn || got.Message != "nothing to change" {
		t.Fatalf("moot = %+v", got)
	}
}

func TestOnlyAProposalOfQhostIsFormat6(t *testing.T) {
	h := newHarness(t)
	own, _ := h.submitAs(Qhost(1))
	user, _ := h.submit(admin, kindExample, okContent)
	for id, want := range map[string]string{own.ID: `"schema":6`, user.ID: `"schema":3`} {
		if data, err := os.ReadFile(h.p.path(id)); err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("%s not in %s, %v", want, data, err)
		}
	}
	id, err := h.p.newID()
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"schema":5,"id":"` + id + `","kind":"example","content":{"name":"x"},"fingerprint":"","submitter_uid":4100,` +
		`"submitter_name":"example-admin","submitted":"2030-01-09T00:00:00Z","state":"open"}`
	formatnumtest.Seed(t, h.p.path(id), doc)
	if got, err := h.show(id); err != nil || got.Origin != "" || got.State != control.ProposalOpen {
		t.Fatalf("format 5 = %+v, %v", got, err)
	}
	formatnumtest.Unchanged(t, h.p.path(id), doc)
}
