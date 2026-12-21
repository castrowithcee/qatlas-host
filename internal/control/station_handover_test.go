package control

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func exampleHandover() StationHandover {
	return StationHandover{ID: "m-" + strings.Repeat("0a", 16), State: HandoverOpen, Recipient: "age1" + strings.Repeat("q", 58),
		Size: 10, SHA256: strings.Repeat("ab", 32), Received: 5, Expires: time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)}
}

func TestAnAnswerAboutAHandoverHasNothingButItsForms(t *testing.T) {
	good := exampleHandover()
	good.Engine = "/srv/example"
	if h, ok := good.Checked(EngineSystem, good.ID); !ok || h.Engine != EngineSystem {
		t.Fatalf("%+v, %v", h, ok)
	}
	done := good
	done.State, done.Receipt = HandoverImported, strings.Repeat("cd", 32)
	if _, ok := done.Checked(EngineSystem, ""); !ok {
		t.Error("an imported handover with its receipt is refused")
	}
	over := good
	over.State, over.EndProof = HandoverRejected, strings.Repeat("ef", 32)
	if _, ok := over.Checked(EngineSystem, ""); !ok {
		t.Error("a rejected handover with its proof of the end is refused")
	}
	for name, change := range map[string]func(*StationHandover){
		"id":              func(h *StationHandover) { h.ID = "/etc/passwd" },
		"another id":      func(h *StationHandover) { h.ID = "m-" + strings.Repeat("0b", 16) },
		"state":           func(h *StationHandover) { h.State = "cannot open /srv/example" },
		"recipient":       func(h *StationHandover) { h.Recipient = "AGE-SECRET-KEY-1" },
		"size":            func(h *StationHandover) { h.Size = HandoverMaxBytes + 1 },
		"checksum":        func(h *StationHandover) { h.SHA256 = "" },
		"received":        func(h *StationHandover) { h.Received = 11 },
		"time":            func(h *StationHandover) { h.Expires = time.Time{} },
		"receipt early":   func(h *StationHandover) { h.Receipt = strings.Repeat("cd", 32) },
		"receipt missing": func(h *StationHandover) { h.State = HandoverImported },
		"proof early":     func(h *StationHandover) { h.EndProof = strings.Repeat("ef", 32) },
		"proof imported": func(h *StationHandover) {
			h.State, h.Receipt, h.EndProof = HandoverImported, strings.Repeat("cd", 32), strings.Repeat("ef", 32)
		},
		"proof form": func(h *StationHandover) { h.State, h.EndProof = HandoverEnded, "/srv/example" },
	} {
		h := good
		change(&h)
		if _, ok := h.Checked(EngineSystem, good.ID); ok {
			t.Errorf("%s: passed", name)
		}
	}
}

func TestAPieceIsTheOneThatWasAskedFor(t *testing.T) {
	h := exampleHandover()
	ask := StationHandoverReadArgs{ID: h.ID, Offset: 3}
	good := StationHandoverPiece{ID: h.ID, Offset: 3, Size: 10, SHA256: h.SHA256, Data: []byte("1234567")}
	if _, ok := good.Checked(EngineSystem, ask); !ok {
		t.Fatal("refused")
	}
	for name, change := range map[string]func(*StationHandoverPiece){
		"offset": func(p *StationHandoverPiece) { p.Offset = 0 },
		"beyond": func(p *StationHandoverPiece) { p.Data = []byte("12345678") },
		"empty":  func(p *StationHandoverPiece) { p.Data = nil },
		"large":  func(p *StationHandoverPiece) { p.Size, p.Data = 1<<30, make([]byte, HandoverPieceBytes+1) },
		"id":     func(p *StationHandoverPiece) { p.ID = "x" },
		"seal":   func(p *StationHandoverPiece) { p.EndSeal = make([]byte, maxHandoverSealBytes+1) },
	} {
		p := good
		change(&p)
		if _, ok := p.Checked(EngineSystem, ask); ok {
			t.Errorf("%s: passed", name)
		}
	}
}

func TestTheLargestPieceFitsARequestAndAnAnswer(t *testing.T) {
	p := StationHandoverPiece{ID: exampleHandover().ID, Engine: RootlessEngine + strings.Repeat("a", 32), Offset: HandoverMaxBytes - HandoverPieceBytes,
		Size: HandoverMaxBytes, SHA256: exampleHandover().SHA256, Data: make([]byte, HandoverPieceBytes), EndSeal: make([]byte, maxHandoverSealBytes)}
	if !p.Valid() {
		t.Fatal("not valid")
	}
	args, _ := json.Marshal(p)
	frame, _ := json.Marshal(StationRequest{V: Version, Command: StationHandoverWriteCommand, Args: args, Station: strings.Repeat("a", 32)})
	if len(frame) > StationMaxFrame(StationRolePropose) || len(frame) > MaxResponseBytes {
		t.Errorf("%d bytes", len(frame))
	}
	if StationMaxFrame(StationRoleRead) != StationMaxRequest(StationRoleRead) || StationMaxQuestion(StationRolePropose, StationHandoverReadCommand) != StationMaxRequest(StationRolePropose) {
		t.Error("more than the pieces of an archive got the larger limit")
	}
}

func TestEveryHandoverQuestionDecodesItsArgumentsStrictly(t *testing.T) {
	for _, q := range StationHandoverQuestions() {
		if _, ok := DecodeStationHandover(q, []byte(`{"engine":"system"}`)); !ok {
			t.Errorf("%s has no arguments", q)
		}
		if _, ok := DecodeStationHandover(q, []byte(`{"engine":"system","path":"/srv/example"}`)); ok {
			t.Errorf("%s takes another field", q)
		}
		if call, _ := DecodeStationHandover(q, []byte(`{"engine":"system"}`)); call.Valid() {
			t.Errorf("%s takes empty arguments", q)
		}
	}
}

func TestTheEndTakesAProofOfItsForm(t *testing.T) {
	id := exampleHandover().ID
	for proof, want := range map[string]bool{"": true, strings.Repeat("ef", 32): true, "/srv/example": false, strings.Repeat("EF", 32): false} {
		call, ok := DecodeStationHandover(StationHandoverEndCommand, []byte(`{"id":"`+id+`","engine":"system","proof":"`+proof+`"}`))
		if !ok || call.Valid() != want {
			t.Errorf("proof %q: decoded %v, valid %v", proof, ok, call != nil && call.Valid())
		}
	}
}
