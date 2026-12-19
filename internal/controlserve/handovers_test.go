package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var exampleHandoverID = "m-" + strings.Repeat("0a", 16)

func exampleHandover() control.StationHandover {
	return control.StationHandover{ID: exampleHandoverID, State: control.HandoverReady, Recipient: "age1" + strings.Repeat("q", 58),
		Size: 3, SHA256: strings.Repeat("ab", 32), Expires: time.Date(2030, 1, 10, 12, 0, 0, 0, time.UTC)}
}

// handoverCalls are valid arguments for every question, for the engine.
func handoverCalls(engine string) map[string]any {
	h, args := exampleHandover(), control.StationHandoverArgs{ID: exampleHandoverID, Engine: engine}
	return map[string]any{
		control.StationHandoverOpenCommand:   control.StationHandoverOpenArgs{Stack: "web", Engine: engine, SourceName: "old"},
		control.StationHandoverExportCommand: control.StationHandoverExportArgs{ID: h.ID, Stack: "web", Engine: engine, Recipient: h.Recipient, TargetName: "new"},
		control.StationHandoverReadCommand:   control.StationHandoverReadArgs{ID: h.ID, Engine: engine},
		control.StationHandoverWriteCommand:  control.StationHandoverPiece{ID: h.ID, Engine: engine, Size: 3, SHA256: h.SHA256, Data: []byte("abc")},
		control.StationHandoverRemoveCommand: control.StationHandoverRemoveArgs{ID: h.ID, Engine: engine, Receipt: h.SHA256},
		control.StationHandoverStatusCommand: args, control.StationHandoverImportCommand: args, control.StationHandoverEndCommand: args,
	}
}

func TestAHandoverQuestionGoesToTheServiceOfItsEngineAlone(t *testing.T) {
	var asked []string
	sources := []StackSource{proposalSource("system", false, exampleHandover(), nil, &asked), proposalSource("rootless:alice", true, exampleHandover(), nil, &asked)}
	calls := handoverCalls("rootless:alice")
	for _, q := range control.StationHandoverQuestions() {
		if q == control.StationHandoverReadCommand {
			continue
		}
		asked = nil
		raw, err := Handovers(context.Background(), q, calls[q], sources)
		var h control.StationHandover
		if err != nil || json.Unmarshal(raw, &h) != nil || h.Engine != "rootless:alice" || len(asked) != 1 || asked[0] != "rootless:alice "+q {
			t.Errorf("%s: %s, %v, asked %v", q, raw, err, asked)
		}
	}
}

func TestAnUnknownAndASwitchedOffEngineAnswerAHandoverAlike(t *testing.T) {
	calls := handoverCalls("rootless:bob")
	for _, q := range control.StationHandoverQuestions() {
		var texts []string
		for _, sources := range [][]StackSource{nil, {proposalSource("rootless:bob", true, nil, control.ErrStationsOff(), nil)},
			{proposalSource("rootless:bob", true, nil, errors.Join(ErrNotConnected, errors.New("closed")), nil)}} {
			_, err := Handovers(context.Background(), q, calls[q], sources)
			var e *control.Error
			if !errors.As(err, &e) {
				t.Fatalf("%s: %v", q, err)
			}
			raw, _ := json.Marshal(refusal(q, e))
			texts = append(texts, string(raw))
		}
		if texts[0] != texts[1] || texts[0] != texts[2] {
			t.Errorf("%s: %v", q, texts)
		}
	}
}

func TestAnAnswerOfAHandoverThatIsNoneDoesNotPass(t *testing.T) {
	calls := handoverCalls("system")
	bad := exampleHandover()
	bad.State = "cannot read /srv/example"
	for _, q := range control.StationHandoverQuestions() {
		raw, err := Handovers(context.Background(), q, calls[q], []StackSource{proposalSource("system", false, bad, nil, nil)})
		var e *control.Error
		if err == nil || errors.As(err, &e) {
			t.Errorf("%s: %s, %v", q, raw, err)
		}
	}
	piece := control.StationHandoverPiece{ID: exampleHandoverID, Size: 3, SHA256: exampleHandover().SHA256, Data: []byte("abc")}
	raw, err := Handovers(context.Background(), control.StationHandoverReadCommand, calls[control.StationHandoverReadCommand], []StackSource{proposalSource("system", false, piece, nil, nil)})
	if err != nil || !strings.Contains(string(raw), `"data":"YWJj"`) {
		t.Errorf("%s, %v", raw, err)
	}
}

func TestARefusalOfAHandoverTellsItsCodeAlone(t *testing.T) {
	for code, want := range map[string]string{
		control.CodeHandoverState: control.CodeHandoverState, control.CodeHandoverSpace: control.CodeHandoverSpace, control.CodeOtherEngine: control.CodeOtherEngine,
		control.CodeInternal: control.CodeInternal, "srv-example": control.CodeInternal, "/srv/example": control.CodeInternal,
	} {
		got := refusal(control.StationHandoverStatusCommand, control.NewError(code, "open /srv/example: no such file")).Error
		if got.Code != want || strings.Contains(got.Message, "/srv") || got.Message == "" {
			t.Errorf("%s: %+v", code, got)
		}
	}
}

func handoverLine(question string, args any) string {
	raw, _ := json.Marshal(args)
	return asked(question, string(raw))
}

func TestOnlyPiecesOfAnArchiveAreFreeOfTheLimits(t *testing.T) {
	piece := handoverCalls("system")[control.StationHandoverWriteCommand].(control.StationHandoverPiece)
	piece.Size, piece.Data = control.HandoverPieceBytes, make([]byte, control.HandoverPieceBytes)
	large := handoverLine(control.StationHandoverWriteCommand, piece)
	h := &fakeHost{}
	if a := serveRole(t, h, control.StationRolePropose, strings.Repeat(large, MaxQuestions+1)+strings.Repeat(question(control.StatusCommand), MaxQuestions+1)); len(a) != 2*MaxQuestions+1 {
		t.Errorf("%d answers", len(a))
	}
	// A refused piece counts.
	h = &fakeHost{err: control.ErrHandover(control.CodeHandoverOffset)}
	if a := serveRole(t, h, control.StationRolePropose, strings.Repeat(large, MaxQuestions+1)); len(a) != MaxQuestions {
		t.Errorf("%d answers to refused pieces", len(a))
	}
	for role, line := range map[string]string{control.StationRoleRead: large,
		control.StationRolePropose: strings.Replace(large, control.StationHandoverWriteCommand, control.StationHandoverRemoveCommand, 1)} {
		h := &fakeHost{}
		if a := serveRole(t, h, role, line+question(control.StatusCommand)); len(a) != 1 || a[0].Error == nil || a[0].Error.Code != control.CodeTooLarge || len(h.asked) != 0 {
			t.Errorf("%s: %+v", role, a)
		}
	}
}

func TestTheRoleReadLearnsNothingOfHandovers(t *testing.T) {
	for q, args := range handoverCalls("rootless:bob") {
		h := &fakeHost{}
		a := serve(t, h, handoverLine(q, args))
		if len(a) != 1 || a[0].Error == nil || a[0].Error.Code != control.CodeNotAllowed || len(h.asked) != 0 {
			t.Errorf("%s: %+v, asked %v", q, a, h.asked)
		}
	}
}
