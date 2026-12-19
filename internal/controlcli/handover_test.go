package controlcli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// scripted answers the commands about handovers with one answer after the other.
type scripted struct {
	fakeBackend
	answers []control.ControlHandover
	failure error
}

func (s *scripted) Run(ctx context.Context, limit time.Duration, command string, args, result any) error {
	if err := s.fakeBackend.Run(ctx, limit, command, args, result); err != nil || !strings.HasPrefix(command, "control.handover.") {
		return err
	}
	if s.failure != nil {
		return s.failure
	}
	raw, _ := json.Marshal(s.answers[0])
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	return json.Unmarshal(raw, result)
}

func (s *scripted) Open(*cobra.Command, bool) error { return nil }

const (
	fromHost, toHost = "198.51.100.7", "tower (Ada)"
	exampleSum       = "0a0b0c0d"
)

var exampleMove = "m-" + strings.Repeat("0a", 16)

// stand is a handover that needs next on, with the states of both sides.
func stand(next, on, source, target string) control.ControlHandover {
	return control.ControlHandover{ID: exampleMove, Next: next, On: on, Fingerprint: "SHA256:invented", SHA256: exampleSum, Size: 4 << 20,
		Source: control.ControlHandoverSide{Host: fromHost, Engine: "system", State: source}, Target: control.ControlHandoverSide{Host: toHost, Engine: "system", State: target}}
}

func sending(received int64) control.ControlHandover {
	st := stand(control.HandoverNextWait, "", control.HandoverReady, control.HandoverOpen)
	st.Transferring, st.Received = true, received
	return st
}

// noPause takes the waits out of the commands that follow a handover.
func noPause(t *testing.T) {
	t.Helper()
	old := handoverPause
	handoverPause = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	t.Cleanup(func() { handoverPause = old })
}

func runMove(t *testing.T, own bool, answers []control.ControlHandover, args ...string) (b *scripted, code int, stdout, stderr string) {
	t.Helper()
	b = &scripted{fakeBackend: newFake(own, map[string]any{control.HostsCommand: control.HostsResult{AreaOn: true}}), answers: answers}
	code, stdout, stderr = runControl(t, b, terminalOf(), append([]string{"handover"}, args...)...)
	return b, code, stdout, stderr
}

func ofMove(name string, more ...string) []string {
	return append([]string{name, "--id", exampleMove, "--from", fromHost, "--to", toHost}, more...)
}

func TestHandoverStartSaysWhoApprovesWhatAndHowToGoOn(t *testing.T) {
	answer := []control.ControlHandover{stand(control.HandoverNextApprove, control.HandoverSource, control.HandoverExportProposed, control.HandoverOpen)}
	b, code, out, errOut := runMove(t, false, answer, "start", "shop", "--from", fromHost, "--to", toHost, "--output", "json")
	if code != 0 || !strings.Contains(out, `"id":"`+exampleMove+`"`) || !strings.Contains(out, `"next":"approve"`) || !strings.Contains(out, `"on":"`+fromHost+`"`) {
		t.Fatalf("code %d, %s, %s", code, out, errOut)
	}
	if want := control.ControlHandoverStartCommand + ` {"stack":"shop","source":"` + fromHost + `","source_engine":"system","target":"` + toHost + `","target_engine":"system"}`; b.last() != want {
		t.Errorf("asked %s", b.last())
	}
	for _, want := range []string{"An administrator of " + fromHost, "sudo qhost proposal approve", "SHA256:invented", "qhost stack handover list", "--id " + exampleMove + " --from " + fromHost + " --to 'tower (Ada)'"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("missing %q in %s", want, errOut)
		}
	}
	b, _, _, errOut = runMove(t, false, answer, "start", "shop", "--from", fromHost, "--to", toHost, "--engine", "rootless:alice", "--to-engine", "rootless:bob")
	if !strings.Contains(b.last(), `"source_engine":"rootless:alice"`) || !strings.Contains(errOut, "--engine rootless:alice --to-engine rootless:bob") {
		t.Errorf("asked %s, said %s", b.last(), errOut)
	}
}

func TestHandoverContinueDoesOneStepAndEnds(t *testing.T) {
	noPause(t)
	answers := []control.ControlHandover{sending(1 << 20), stand(control.HandoverNextProposeImport, control.HandoverTarget, control.HandoverDelivered, control.HandoverComplete)}
	b, code, _, errOut := runMove(t, false, answers, ofMove("continue")...)
	if code != 0 || len(*b.asked) != 1 || !strings.Contains(errOut, "in the background") {
		t.Errorf("host service: code %d, asked %v, %s", code, *b.asked, errOut)
	}
	// The own station has no service, so the command stays with the transfer and then ends.
	b, code, _, errOut = runMove(t, true, answers, ofMove("continue")...)
	if code != 0 || len(*b.asked) != 2 || !strings.HasPrefix(b.last(), control.ControlHandoverShowCommand) || !strings.Contains(errOut, "passes through this command") || !strings.Contains(errOut, "1 of 4 MiB") {
		t.Errorf("own station: code %d, asked %v, %s", code, *b.asked, errOut)
	}
}

func TestHandoverWaitGoesOnToTheNextApproval(t *testing.T) {
	noPause(t)
	b, code, out, errOut := runMove(t, false, []control.ControlHandover{
		stand(control.HandoverNextWait, control.HandoverSource, control.HandoverExporting, control.HandoverOpen), sending(0), sending(3 << 20),
		stand(control.HandoverNextProposeImport, control.HandoverTarget, control.HandoverDelivered, control.HandoverComplete),
		stand(control.HandoverNextApprove, control.HandoverTarget, control.HandoverDelivered, control.HandoverImportProposed),
	}, ofMove("continue", "--wait", "1h", "--output", "json")...)
	if code != 0 || len(*b.asked) != 5 || !strings.Contains(out, `"next":"approve"`) {
		t.Fatalf("code %d, asked %v, %s", code, *b.asked, out)
	}
	for _, want := range []string{fromHost + " exports the stack", "3 of 4 MiB", "(75 %)", "An administrator of " + toHost, exampleSum} {
		if !strings.Contains(errOut, want) {
			t.Errorf("missing %q in %s", want, errOut)
		}
	}
	_, code, out, errOut = runMove(t, false, []control.ControlHandover{sending(0)}, ofMove("continue", "--wait", "1ns")...)
	if code != 1 || !strings.Contains(errOut, "--wait is up") || !strings.Contains(out, exampleMove) {
		t.Errorf("time up: code %d, %s", code, errOut)
	}
}

func TestHandoverCommandsFailWhenTheyDidNotDoTheirPart(t *testing.T) {
	noPause(t)
	gone := stand(control.HandoverNextRetry, "", control.HandoverDelivered, "")
	gone.Target.Code, gone.Target.Message = control.CodeCoupledUnreachable, "no connection to "+toHost+"; nothing was sent"
	refused := stand(control.HandoverNextTransfer, "", control.HandoverDelivered, control.HandoverOpen)
	refused.Code, refused.Message = control.CodeCoupledRefused, toHost+" refused a piece of the archive"
	ended := stand(control.HandoverNextDone, "", control.HandoverEnded, control.HandoverRejected)
	ended.Reason = "an administrator of " + toHost + " rejected the proposal"
	moved := stand(control.HandoverNextDone, "", control.HandoverRemoved, control.HandoverImported)
	decide := stand(control.HandoverNextDecide, control.HandoverTarget, control.HandoverDelivered, control.HandoverNeedsAdmin)
	for name, tc := range map[string]struct {
		st     control.ControlHandover
		args   []string
		code   int
		stderr string
	}{
		"show without an answer":  {gone, ofMove("show"), 1, "no connection"},
		"cancel without one":      {gone, ofMove("cancel"), 1, "no connection"},
		"refused step":            {refused, ofMove("continue", "--wait", "1h"), 1, "refused a piece"},
		"show of a failed one":    {refused, ofMove("show"), 0, ""},
		"ended without a move":    {ended, ofMove("continue"), 1, "rejected the proposal"},
		"show of an ended one":    {ended, ofMove("show"), 0, ""},
		"cancelled":               {ended, ofMove("cancel"), 0, ""},
		"moved":                   {moved, ofMove("continue"), 0, ""},
		"a person has to look":    {decide, ofMove("continue"), 1, "handover resolve " + exampleMove},
		"no id":                   {moved, []string{"show", "--from", fromHost, "--to", toHost}, 2, "--id is required"},
		"no target":               {moved, []string{"cancel", "--from", fromHost, "--id", exampleMove}, 2, "--from and --to"},
		"a wait without a length": {moved, ofMove("continue", "--wait", "-1s"), 2, "--wait"},
	} {
		_, code, out, errOut := runMove(t, false, []control.ControlHandover{tc.st}, tc.args...)
		if code != tc.code || !strings.Contains(errOut, tc.stderr) {
			t.Errorf("%s: code %d, %s", name, code, errOut)
		}
		if code != 2 && !strings.Contains(out, exampleMove) {
			t.Errorf("%s: the stand is missing: %s", name, out)
		}
	}
}

func TestHandoverRefusalsNameTheNextStep(t *testing.T) {
	for code, want := range map[string]string{control.CodeCoupledReadOnly: "invite --role propose", control.CodeCoupledUnsupported: "Update qhost", control.CodeControlAreaOff: "area on control",
		control.CodeCoupledUnclear: "ends by itself", control.CodeNotFound: "qhost stack handover list", control.CodeInvalid: "Fix the argument"} {
		b := &scripted{fakeBackend: newFake(false, nil), failure: control.NewError(code, "x")}
		if exit, _, errOut := runControl(t, b, terminalOf(), append([]string{"handover"}, ofMove("continue")...)...); exit == 0 || !strings.Contains(errOut, want) {
			t.Errorf("%s: code %d, %s", code, exit, errOut)
		}
	}
}

// TestNoNextStepIsWithoutAdvice keeps the words complete for every next step a person reads.
func TestNoNextStepIsWithoutAdvice(t *testing.T) {
	a := control.ControlHandoverArgs{ID: exampleMove, Source: fromHost, Target: toHost}
	for _, next := range []string{control.HandoverNextApprove, control.HandoverNextWait, control.HandoverNextTransfer, control.HandoverNextProposeImport,
		control.HandoverNextProposeRemove, control.HandoverNextEnd, control.HandoverNextCancel, control.HandoverNextDecide} {
		if got := handoverAdvice(a, stand(next, control.HandoverSource, control.HandoverDelivered, control.HandoverComplete)); got == "" {
			t.Errorf("%s has none", next)
		}
	}
}
