package controlcli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// scriptedMove answers the commands about moves with one answer after the other.
type scriptedMove struct {
	fakeBackend
	answers []control.ControlMove
}

func (s *scriptedMove) Run(ctx context.Context, limit time.Duration, command string, args, result any) error {
	if err := s.fakeBackend.Run(ctx, limit, command, args, result); err != nil || !strings.HasPrefix(command, "control.move.") {
		return err
	}
	raw, _ := json.Marshal(s.answers[0])
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	return json.Unmarshal(raw, result)
}

func (s *scriptedMove) Open(*cobra.Command, bool) error { return nil }

const exampleMoveID = "mv-0123456789abcdef"

func moveOf(state string, stacks ...control.ControlMoveProgress) control.ControlMove {
	m := control.ControlMove{ID: exampleMoveID, State: state, Source: fromHost, Target: toHost, Stacks: stacks}
	for i := range m.Stacks {
		m.Stacks[i].Stack, m.Stacks[i].SourceEngine = []string{"shop", "blog"}[i], "system"
	}
	return m
}

func runMoves(t *testing.T, own bool, answers []control.ControlMove, args ...string) (b *scriptedMove, code int, stdout, stderr string) {
	t.Helper()
	noPause(t)
	b = &scriptedMove{fakeBackend: newFake(own, map[string]any{control.HostsCommand: control.HostsResult{AreaOn: true}}), answers: answers}
	code, stdout, stderr = runControl(t, b, terminalOf(), append([]string{"move"}, args...)...)
	return b, code, stdout, stderr
}

var (
	waitsForExport = control.ControlMoveProgress{Step: control.MoveStepApproveExport, On: control.HandoverSource, Handover: exampleMove, Fingerprint: "SHA256:invented"}
	waitsForTurn   = control.ControlMoveProgress{Step: control.MoveStepWaiting}
	hasMoved       = control.ControlMoveProgress{Step: control.MoveStepOver, Result: control.MoveResultMoved, Todo: []control.MoveTodo{{Code: control.MoveTodoDNS, Values: []string{toHost}}}}
	hasStayed      = control.ControlMoveProgress{Step: control.MoveStepOver, Result: control.MoveResultStays, Reason: control.MoveReasonRejected, ReasonOn: control.HandoverTarget}
)

func TestMoveStartLeavesTheMoveToTheServiceAndSaysWhoApproves(t *testing.T) {
	b, code, out, errOut := runMoves(t, false, []control.ControlMove{moveOf(control.MoveRunning, waitsForExport, waitsForTurn)},
		"start", "shop", "blog", "--from", fromHost, "--to", toHost, "--output", "json")
	var got struct {
		ID     string           `json:"id"`
		Stacks []map[string]any `json:"stacks"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || got.ID != exampleMoveID || len(got.Stacks) != 2 || got.Stacks[0]["step"] != "approve-export" || got.Stacks[0]["on"] != fromHost {
		t.Fatalf("code %d, %v, %s, %s", code, err, out, errOut)
	}
	if want := control.ControlMoveStartCommand + ` {"source":"` + fromHost + `","target":"` + toHost + `","stacks":[{"stack":"shop","source_engine":"system","target_engine":"system"},`; !strings.HasPrefix(b.last(), want) {
		t.Errorf("asked %s", b.last())
	}
	for _, want := range []string{"an administrator of " + fromHost, "SHA256:invented", "goes on by itself, also after a restart", exampleMoveID} {
		if !strings.Contains(errOut, want) {
			t.Errorf("missing %q in %s", want, errOut)
		}
	}
}

func TestAMoveOfTheOwnStationGoesOnWhileTheCommandRuns(t *testing.T) {
	answers := []control.ControlMove{moveOf(control.MoveRunning, waitsForExport, waitsForTurn), moveOf(control.MoveRunning, hasMoved, waitsForExport), moveOf(control.MoveOver, hasMoved, hasStayed)}
	b, code, _, errOut := runMoves(t, true, answers, "start", "shop", "blog", "--from", fromHost, "--to", toHost)
	if code != 1 || !strings.HasPrefix(b.last(), control.ControlMoveContinueCommand+" ") || strings.Contains(errOut, "sudo qhost control") {
		t.Fatalf("code %d, asked %v, %s", code, *b.asked, errOut)
	}
	for _, want := range []string{"goes on only while this command runs", "continue " + exampleMoveID, "point the DNS records", "stays on " + fromHost + ": an administrator of " + toHost + " rejected", "did not move: blog"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("missing %q in %s", want, errOut)
		}
	}
	b, code, _, _ = runMoves(t, false, answers, "continue", exampleMoveID, "--wait", "1h")
	if code != 1 || !strings.HasPrefix(b.last(), control.ControlMoveShowCommand+" ") {
		t.Errorf("host service: code %d, asked %v", code, *b.asked)
	}
	if _, code, _, errOut = runMoves(t, true, answers[:1], "continue", exampleMoveID, "--wait", "1ns"); code != 1 || !strings.Contains(errOut, "--wait is up") {
		t.Errorf("time up: code %d, %s", code, errOut)
	}
}

func TestMoveCommandsNameWhatIsMissing(t *testing.T) {
	lost := hasStayed
	lost.Result, lost.Reason, lost.Handover = control.MoveResultDecide, control.MoveReasonImportBroke, exampleMove
	over := []control.ControlMove{moveOf(control.MoveOver, hasMoved, lost)}
	for name, tc := range map[string]struct {
		args   []string
		code   int
		stderr string
	}{
		"show never fails":   {[]string{"show", exampleMoveID}, 0, "find out where the stack runs"},
		"cancel of one over": {[]string{"cancel", exampleMoveID}, 0, "only when it does not run on"},
		"another id":         {[]string{"show", exampleMove}, 2, "move list"},
		"no target":          {[]string{"start", "shop", "--from", fromHost}, 2, "--from and --to"},
		"a negative wait":    {[]string{"continue", exampleMoveID, "--wait", "-1s"}, 2, "--wait"},
	} {
		if _, code, out, errOut := runMoves(t, false, over, tc.args...); code != tc.code || !strings.Contains(errOut, tc.stderr) {
			t.Errorf("%s: code %d, %s, %s", name, code, out, errOut)
		}
	}
}

// TestEveryCodeOfAMoveHasItsWords walks the codes in the order of their declaration.
func TestEveryCodeOfAMoveHasItsWords(t *testing.T) {
	m := moveOf(control.MoveRunning)
	for step := range moveSteps {
		if got := moveStackText(m, control.ControlMoveProgress{Step: step}); got == "" || strings.Contains(got, "%!") {
			t.Errorf("%s: %q", step, got)
		}
	}
	for result := range moveResults {
		for reason := range moveReasons {
			if got := moveStackText(m, control.ControlMoveProgress{Step: control.MoveStepOver, Result: result, Reason: reason}); got == "" || strings.Contains(got, "%!") {
				t.Errorf("%s %s: %q", result, reason, got)
			}
		}
	}
	for _, code := range []string{control.MoveTodoDNS, control.MoveTodoPorts, control.MoveTodoOldCopy} {
		if got := moveTodoText(m, control.MoveTodo{Code: code, Values: []string{"x"}}); strings.HasPrefix(got, code) {
			t.Errorf("%s has no words: %s", code, got)
		}
	}
	if len(moveSteps) != 12 || len(moveResults) != 4 || len(moveReasons) != 16 {
		t.Error(fmt.Sprint(len(moveSteps), len(moveResults), len(moveReasons), " codes have words; another one needs its own"))
	}
}
