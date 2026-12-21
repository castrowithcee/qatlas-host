package handover

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// rejected is a delivered trip whose import an administrator of the target rejected, with the proof the target gives.
func rejected(t *testing.T) (*trip, string) {
	t.Helper()
	x := delivered(t)
	_, err := x.b.Import(context.Background(), office, x.id)
	x.ok(err)
	x.b.props.states[x.b.record(x.id).Proposal] = control.ProposalRejected
	h, err := x.b.Status(office, x.id)
	x.ok(err)
	if _, ok := h.Checked(control.EngineSystem, x.id); !ok || h.State != control.HandoverRejected || h.EndProof == "" {
		t.Fatalf("the target: %+v", h)
	}
	return x, h.EndProof
}

// wantHeld checks that the source holds the stack for an administrator.
func (x *trip) wantHeld() {
	x.t.Helper()
	x.wantBack(control.HandoverNeedsAdmin, 0)
	if note := x.a.record(x.id).Note; !strings.Contains(note, "only when it does not run there") {
		x.t.Errorf("note %q", note)
	}
}

func TestTheSourceStartsTheStackOnlyWithTheProofOfTheTarget(t *testing.T) {
	for name, proof := range map[string]string{"none": "", "wrong": NewReceipt()} {
		x, right := rejected(t)
		if h, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: proof}); err != nil || h.State != control.HandoverNeedsAdmin {
			t.Fatalf("%s: %+v, %v", name, h, err)
		}
		x.wantHeld()
		// A second end without the proof leaves it so.
		_, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: proof})
		x.ok(err)
		x.wantHeld()
		_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: right})
		x.ok(err)
		x.wantBack(control.HandoverEnded, 1)
	}
}

func TestTheTargetGivesTheProofOnlyAfterItsEnd(t *testing.T) {
	x := delivered(t)
	want := func(state string) {
		t.Helper()
		h, err := x.b.Status(office, x.id)
		if err != nil || h.State != state || h.EndProof != "" || x.b.record(x.id).EndProof == "" {
			t.Fatalf("%s: %+v, %v", state, h, err)
		}
	}
	want(control.HandoverComplete)
	_, err := x.b.Import(context.Background(), office, x.id)
	x.ok(err)
	want(control.HandoverImportProposed)
	_, err = x.b.Begin(context.Background(), x.b.approve(x.id))
	x.ok(err)
	want(control.HandoverImporting)
	x.pass(workGrace)
	x.b.Sweep(context.Background())
	want(control.HandoverNeedsAdmin)
	x.importDone(control.HandoverOutcomeDone)
	want(control.HandoverImported)
	// The station that ends the source anyway does not start the stack there.
	_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id})
	x.ok(err)
	x.wantHeld()
}

func TestARecordOfTheReleaseBeforeTheProofDoesNotStartTheStack(t *testing.T) {
	// The source had exported before the update: its record has no secret of the end, and its pieces carry none.
	x := newTrip(t)
	x.propose()
	x.export(true)
	r := x.a.record(x.id)
	r.EndSHA256, r.EndSeal = "", nil
	x.ok(x.a.store.save(r))
	if raw := string(readFileOf(t, x.a, x.id, recordFile)); strings.Contains(raw, "end_") {
		t.Fatalf("the record is not one of the release before: %s", raw)
	}
	x.a.restart(x.a.StateDir)
	x.transfer()
	h, err := x.b.End(office, control.StationHandoverEndArgs{ID: x.id})
	if err != nil || h.State != control.HandoverEnded || h.EndProof != "" {
		t.Fatalf("the target: %+v, %v", h, err)
	}
	for _, proof := range []string{"", NewReceipt()} {
		_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: proof})
		x.ok(err)
		x.wantHeld()
	}

	// The source had delivered before the update and gets the proof of a new target nonetheless.
	x, proof := rejected(t)
	r = x.a.record(x.id)
	r.EndSHA256 = ""
	x.ok(x.a.store.save(r))
	_, err = x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: proof})
	x.ok(err)
	x.wantHeld()
}

func TestTheTargetRefusesASealItCannotOpen(t *testing.T) {
	x := newTrip(t)
	x.propose()
	x.export(true)
	p := x.piece(0)
	_, seal, err := newEndSeal(x.a.record(x.id).Recipient)
	x.ok(err)
	p.EndSeal = seal[:len(seal)-1]
	_, err = x.b.Write(office, p)
	wantCode(t, err, control.CodeInvalid)
	// Sealed for another key.
	other, err := x.b.Open(office, control.StationHandoverOpenArgs{Stack: "blog", SourceName: "old"})
	x.ok(err)
	if _, p.EndSeal, err = newEndSeal(other.Recipient); err != nil {
		t.Fatal(err)
	}
	_, err = x.b.Write(office, p)
	wantCode(t, err, control.CodeInvalid)
	if h, err := x.b.Status(office, x.id); err != nil || h.Received != 0 {
		t.Fatalf("%+v, %v", h, err)
	}
	x.transfer()
}

func TestTheSecretOfTheEndIsShownNowhere(t *testing.T) {
	x, proof := rejected(t)
	_, err := x.a.End(office, control.StationHandoverEndArgs{ID: x.id, Proof: proof})
	x.ok(err)
	x.wantBack(control.HandoverEnded, 1)
	if strings.Contains(string(readFileOf(t, x.a, x.id, recordFile)), proof) {
		t.Error("the source keeps the secret itself")
	}
	x.wantNoSecret(proof)
}
