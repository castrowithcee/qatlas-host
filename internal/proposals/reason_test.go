package proposals

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/approval"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func (h *harness) submitWithReason(uid uint32, reason string) (control.ProposalInfo, error) {
	h.t.Helper()
	raw, _ := json.Marshal(control.ProposalSubmitArgs{Kind: kindExample, Content: json.RawMessage(okContent), Reason: reason})
	v, err := h.p.Submit(control.WithPeer(context.Background(), uid), raw)
	if err != nil {
		return control.ProposalInfo{}, err
	}
	return v.(control.ProposalInfo), nil
}

func TestReasonIsStoredShownAndCoveredByTheFingerprint(t *testing.T) {
	h := newHarness(t)
	plain, err := h.submit(admin, kindExample, okContent)
	if err != nil {
		t.Fatal(err)
	}
	// Without a reason the fingerprint is the one of format 1.
	old, err := approval.Fingerprint(fingerprintLabel, struct {
		Kind    string          `json:"kind"`
		Content json.RawMessage `json:"content"`
	}{kindExample, json.RawMessage(okContent)})
	if err != nil || plain.Fingerprint != old || plain.Reason != "" {
		t.Fatalf("plain = %+v, old fingerprint %s, %v", plain, old, err)
	}
	with, err := h.submitWithReason(admin, "Needed for the nightly\x1b[31m backup.\nSecond line.")
	if err != nil {
		t.Fatal(err)
	}
	if with.Reason != "Needed for the nightly [31m backup. Second line." || with.Fingerprint == plain.Fingerprint {
		t.Fatalf("with = %+v", with)
	}
	shown, err := h.show(with.ID)
	if err != nil || shown.Reason != with.Reason {
		t.Fatalf("show = %+v, %v", shown, err)
	}
	v, err := h.p.List(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range v.(control.ProposalListResult).Proposals {
		found = found || p.ID == with.ID && p.Reason == with.Reason
	}
	if !found {
		t.Fatal("the list does not carry the reason")
	}
}

func TestReasonOverTheLimitIsRefused(t *testing.T) {
	h := newHarness(t)
	if _, err := h.submitWithReason(admin, strings.Repeat("ä", control.ProposalMaxReasonChars)); err != nil {
		t.Fatal(err)
	}
	_, err := h.submitWithReason(admin, strings.Repeat("ä", control.ProposalMaxReasonChars+1))
	if codeOf(t, err) != control.CodeInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestFormat1ProposalIsStillReadWithoutReason(t *testing.T) {
	h := newHarness(t)
	id, err := h.p.newID()
	if err != nil {
		t.Fatal(err)
	}
	doc := `{"schema":1,"id":"` + id + `","kind":"example","content":{"name":"example-one"},"fingerprint":"abc",` +
		`"submitter_uid":4100,"submitter_name":"example-admin","submitted":"2030-01-01T00:00:00Z","state":"open"}`
	path := h.p.path(id)
	formatnumtest.Seed(t, path, doc)
	got, err := h.show(id)
	if err != nil || got.Fingerprint != "abc" || got.Reason != "" {
		t.Fatalf("show = %+v, %v", got, err)
	}
	formatnumtest.Unchanged(t, path, doc)
}
