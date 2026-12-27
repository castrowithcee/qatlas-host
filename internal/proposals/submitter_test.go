package proposals

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stationAccount is the user ID the invented control stations share.
const stationAccount = 4301

var office, desk = Submitter{UID: stationAccount, Station: "office"}, Submitter{UID: stationAccount, Station: "desk"}

func (h *harness) submitAs(by Submitter) (Owned, error) {
	h.t.Helper()
	return h.p.SubmitAs(context.Background(), by, control.ProposalSubmitArgs{Kind: kindExample, Content: json.RawMessage(okContent)})
}

func (h *harness) own(by Submitter) int {
	h.t.Helper()
	got, err := h.p.ListOwn(by)
	if err != nil {
		h.t.Fatal(err)
	}
	return len(got)
}

func TestAProposalOfAControlStationKeepsItsOrigin(t *testing.T) {
	h := newHarness(t)
	mine, err := h.submitAs(office)
	if err != nil || mine.Station != "office" || mine.SubmitterUID != stationAccount {
		t.Fatalf("submit = %+v, %v", mine, err)
	}
	theirs, _ := h.submitAs(desk)
	user, _ := h.submitAs(Submitter{UID: stationAccount})
	if mine.Fingerprint == theirs.Fingerprint || mine.Fingerprint == user.Fingerprint {
		t.Fatal("the fingerprint does not cover the control station")
	}
	shown, err := h.show(mine.ID)
	if err != nil || shown.ProposalInfo != mine.ProposalInfo {
		t.Fatalf("show = %+v, %v", shown, err)
	}
}

func TestAControlStationReachesItsOwnProposalsOnly(t *testing.T) {
	h := newHarness(t)
	mine, _ := h.submitAs(office)
	local, _ := h.submit(admin, kindExample, okContent)
	for _, id := range []string{mine.ID, local.ID, "p-0000000000000000", "../x"} {
		_, err := h.p.WithdrawOwn(desk, id)
		if err == nil || codeOf(t, err) != control.CodeNotFound || err.Error() != "no such proposal" {
			t.Fatalf("withdraw %s = %v", id, err)
		}
	}
	// A user of the host with the user ID of the account does not reach them either.
	if err := h.withdraw(stationAccount, mine.ID); err == nil || codeOf(t, err) != control.CodeNotSubmitter {
		t.Fatalf("withdraw of a user = %v", err)
	}
	if h.own(office) != 1 || h.own(desk) != 0 || h.own(Submitter{UID: admin}) != 1 {
		t.Fatal("a list holds proposals of others")
	}
	if got, err := h.p.WithdrawOwn(office, mine.ID); err != nil || got.State != control.ProposalWithdrawn {
		t.Fatalf("withdraw = %+v, %v", got, err)
	}
	if _, err := h.p.WithdrawOwn(office, mine.ID); err == nil || codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("second withdraw = %v", err)
	}
}

func TestTheLimitsOfAControlStationAreItsOwn(t *testing.T) {
	h := newHarness(t)
	for range control.ProposalMaxOpen {
		if _, err := h.submitAs(office); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.submitAs(office); err == nil || codeOf(t, err) != control.CodeProposalLimit {
		t.Fatalf("over the limit: %v", err)
	}
	for kept := 0; kept < maxStationStored; kept++ {
		p, err := h.submitAs(desk)
		if err != nil {
			t.Fatalf("after %d: %v", kept, err)
		}
		if _, err := h.p.WithdrawOwn(desk, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.submitAs(desk); err == nil || codeOf(t, err) != control.CodeProposalLimit || !strings.Contains(err.Error(), "28 days") {
		t.Fatalf("over the kept ones: %v", err)
	}
	if _, err := h.submit(admin, kindExample, okContent); err != nil {
		t.Fatalf("a user is held up by the control stations: %v", err)
	}
	h.now = h.now.Add(keep + time.Hour)
	if _, err := h.submitAs(desk); err != nil {
		t.Fatalf("after the retention: %v", err)
	}
}

func TestANewStationDoesNotInheritTheProposalsOfItsID(t *testing.T) {
	h := newHarness(t)
	old, _ := h.submitAs(office)
	other, _ := h.submitAs(desk)
	local, _ := h.submit(admin, kindExample, okContent)
	if err := h.p.EndStation("office"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.WithdrawOwn(office, old.ID); err == nil || codeOf(t, err) != control.CodeNotFound || h.own(office) != 0 {
		t.Fatalf("withdraw = %v", err)
	}
	for _, want := range []control.ProposalInfo{old.ProposalInfo, other.ProposalInfo, local} {
		if got, err := h.show(want.ID); err != nil || got.ProposalInfo != want {
			t.Fatalf("show = %+v, %v", got, err)
		}
	}
	if h.own(desk) != 1 || h.own(Submitter{UID: admin}) != 1 {
		t.Fatal("others lost their proposals")
	}
}

func TestTheServiceFollowsAndClosesAProposalOfAnybody(t *testing.T) {
	h := newHarness(t)
	s := h.p
	o, err := h.submitAs(office)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{control.ProposalOpen, control.ProposalWithdrawn, control.ProposalWithdrawn} {
		if st, err := s.State(o.ID); err != nil || st != want {
			t.Fatalf("%s, %v; want %s", st, err, want)
		}
		if err := s.Close(o.ID); err != nil {
			t.Fatal(err)
		}
	}
	gone := "p-0123456789abcdef"
	if st, err := s.State(gone); err != nil || st != "" || s.Close(gone) != nil {
		t.Fatalf("a proposal that is gone: %q, %v", st, err)
	}
}
