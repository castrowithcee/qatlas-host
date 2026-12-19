package controlcli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The waits between two questions of a command that follows a handover: short after something changed, then longer, since
// each question is a login on both hosts.
const (
	handoverPauseMin = 2 * time.Second
	handoverPauseMax = 30 * time.Second
)

// handoverPause waits for d or the end of ctx; tests replace it.
var handoverPause = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// followHandover goes on from st for at most wait until a person has to act or the handover is over. Without wait it only
// stays with a transfer of the own station, which ends with this process.
func followHandover(c *cobra.Command, b Backend, a control.ControlHandoverArgs, st control.ControlHandover, wait time.Duration) (control.ControlHandover, error) {
	end, pause := time.Now().Add(wait), handoverPauseMin
	if st.Transferring && b.Own() {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "The archive passes through this command, so let it run. When it ends early, the same command goes on where it stopped.")
	}
	for told := ""; goesOn(b, st, wait > 0); {
		if now := clitext.Plain(waitingFor(st)); now != told {
			_, _ = fmt.Fprintln(c.ErrOrStderr(), now)
			told = now
		}
		if wait > 0 && !time.Now().Before(end) {
			return st, &cli.Failure{Code: output.CodeTimeout, Message: "the time of --wait is up; the handover is not over: " + clitext.Plain(waitingFor(st)),
				NextStep: "Go on with '" + handoverLine("continue", a) + "'."}
		}
		if err := handoverPause(c.Context(), pause); err != nil {
			return st, b.Failure(err)
		}
		now, err := askAgain(c, b, a, st)
		if err != nil {
			return st, err
		}
		if now.Next != st.Next || now.Source.State != st.Source.State || now.Target.State != st.Target.State || now.Received != st.Received {
			pause = handoverPauseMin
		}
		pause, st = min(2*pause, handoverPauseMax), now
	}
	return st, nil
}

// askAgain asks how the handover stands after st and lets it do its next step, which a running transfer has none of.
func askAgain(c *cobra.Command, b Backend, a control.ControlHandoverArgs, st control.ControlHandover) (control.ControlHandover, error) {
	command := control.ControlHandoverContinueCommand
	if st.Transferring {
		command = control.ControlHandoverShowCommand
	}
	var now control.ControlHandover
	if err := b.Run(c.Context(), control.ControlHandoverTimeout, command, a, &now); err != nil {
		return now, handoverFailure(b, err, a.Source)
	}
	if gaveUp := st.Source.State == control.HandoverReturning && now.Source.State == control.HandoverNeedsAdmin; gaveUp {
		return now, &cli.Failure{Code: output.CodeRuntime, Message: "the stack did not start again on " + clitext.Plain(now.Source.Host),
			NextStep: "Look at it there with 'qhost stack handover list' and start it with 'sudo qhost stack start <stack>'."}
	}
	return now, nil
}

// goesOn reports whether st moves without a person.
func goesOn(b Backend, st control.ControlHandover, wait bool) bool {
	if st.Transferring {
		return wait || b.Own()
	}
	if !wait || st.Code != "" {
		return false
	}
	switch st.Next {
	case control.HandoverNextWait, control.HandoverNextTransfer, control.HandoverNextProposeImport, control.HandoverNextProposeRemove, control.HandoverNextEnd:
		return true
	case control.HandoverNextRetry:
		passing := []string{"", control.CodeCoupledUnreachable, control.CodeCoupledTimeout, control.CodeCoupledInvalid, control.CodeRelayUnreachable}
		return slices.Contains(passing, st.Source.Code) && slices.Contains(passing, st.Target.Code)
	}
	return false
}

// waitingFor says what st waits for.
func waitingFor(st control.ControlHandover) string {
	const mib = 1 << 20
	switch {
	case st.Transferring:
		text := fmt.Sprintf("transfer: %d of %d MiB are on %s", st.Received/mib, (st.Size+mib-1)/mib, st.Target.Host)
		if st.Size > 0 {
			text += fmt.Sprintf(" (%d %%)", st.Received*100/st.Size)
		}
		if st.Waiting {
			text += "; a connection broke off, it goes on in a moment"
		}
		return text
	case st.Next == control.HandoverNextWait && st.On == control.HandoverTarget:
		return st.Target.Host + " imports the stack"
	case st.Next == control.HandoverNextWait:
		switch st.Source.State {
		case control.HandoverExporting:
			return st.Source.Host + " exports the stack"
		case control.HandoverRemoving:
			return st.Source.Host + " removes the stack"
		}
		return st.Source.Host + " starts the stack again"
	case st.Next == control.HandoverNextRetry:
		return "a host does not answer, it is asked again"
	}
	return "next step: " + st.Next
}

// handoverAdvice says what a person does next, empty when nothing is left to do.
func handoverAdvice(a control.ControlHandoverArgs, st control.ControlHandover) string {
	goOn := "'" + handoverLine("continue", a) + "'"
	from, to := clitext.Plain(st.Source.Host), clitext.Plain(st.Target.Host)
	const approve = "'sudo qhost proposal approve <id>' there, 'qhost proposal list' there shows the id. "
	switch st.Next {
	case control.HandoverNextApprove:
		switch {
		case st.On == control.HandoverTarget:
			return "An administrator of " + to + " decides on the import: " + approve + "Before that, compare the SHA-256 checksum of the archive with 'qhost stack handover list' on " +
				from + "; it must be " + st.SHA256 + ".\nThen go on with " + goOn + "."
		case st.Source.State == control.HandoverRemoveProposed:
			return "The stack runs on " + to + ". An administrator of " + from + " decides on its removal there: " + approve + "Without it the stack stays there, stopped."
		}
		return "An administrator of " + from + " decides on the export: " + approve + "Before that, compare the fingerprint of the key with 'qhost stack handover list' on " +
			to + "; it must be " + st.Fingerprint + ".\nFrom the approval on the stack stands still until the handover ends. Then go on with " + goOn + "."
	case control.HandoverNextWait:
		if st.Transferring {
			return "The host service transfers the archive in the background. See how far it is with '" + handoverLine("show", a) + "', then go on with " + goOn + "."
		}
		return "It works: " + clitext.Plain(waitingFor(st)) + ". Go on later with " + goOn + "."
	case control.HandoverNextDone:
		return ""
	case control.HandoverNextDecide:
		return decideStep(st)
	case control.HandoverNextCancel:
		return "It cannot go on. Make sure that the deploy services of both hosts run; if it stays so, end it with '" + handoverLine("cancel", a) + "'."
	}
	return "Go on with " + goOn + "."
}

// decideStep is what an administrator does when nobody else knows where the stack runs.
func decideStep(st control.ControlHandover) string {
	from, to := clitext.Plain(st.Source.Host), clitext.Plain(st.Target.Host)
	switch {
	case st.Target.State == control.HandoverNeedsAdmin:
		return "An administrator of " + to + " looks at the stack there and says what became of it with 'sudo qhost stack handover resolve " + st.ID +
			" --outcome imported' or '--outcome failed'. The stack on " + from + " must stay stopped until then."
	case st.Source.State == control.HandoverUnknownToHost:
		return "An administrator of " + from + " makes sure that the stack is stopped there and removes it with 'sudo qhost stack remove <stack>'."
	}
	return "Find out whether the stack runs on " + to + ". Only when it does not, an administrator of " + from + " starts it there with 'sudo qhost stack start <stack>'; it must never run on both hosts."
}

// handoverOutcome is the failure of command, nil when it did its part. Reading a handover fails only when a host gave no
// answer.
func handoverOutcome(b Backend, command string, a control.ControlHandoverArgs, st control.ControlHandover) error {
	reads := command == control.ControlHandoverShowCommand
	if st.Code != "" && command == control.ControlHandoverStartCommand {
		return &cli.Failure{Code: output.CodeRuntime, Message: clitext.Plain(st.Message),
			NextStep: "See with '" + handoverLine("show", a) + "' whether it arrived. If it did not, end it with '" + handoverLine("cancel", a) + "' and begin again."}
	}
	if st.Code != "" && !reads {
		return handoverFailure(b, control.NewError(st.Code, st.Message), a.Source)
	}
	switch {
	case st.Next == control.HandoverNextRetry:
		side := st.Source
		if side.Code == "" {
			side = st.Target
		}
		return handoverFailure(b, control.NewError(side.Code, side.Message), side.Host)
	case reads || command == control.ControlHandoverStartCommand:
		return nil
	case st.Next == control.HandoverNextDecide, st.Next == control.HandoverNextCancel:
		return &cli.Failure{Code: output.CodeRuntime, Message: "the handover cannot go on: " + clitext.Plain(st.Reason), NextStep: handoverAdvice(a, st)}
	case st.Next == control.HandoverNextDone && !st.Moved() && command == control.ControlHandoverContinueCommand:
		return &cli.Failure{Code: output.CodeRuntime, Message: "the handover ended without moving the stack: " + clitext.Plain(st.Reason),
			NextStep: "The stack stays on " + clitext.Plain(st.Source.Host) + " and runs again there when it ran before. Correct the cause, then begin again with 'qhost control handover start'."}
	}
	return nil
}

// handoverFailure is coupledFailure with the next steps of a handover.
func handoverFailure(b Backend, err error, host string) error {
	var remote *control.Error
	if !errors.As(err, &remote) {
		return b.Failure(err)
	}
	r, ok := map[string]refusal{
		control.CodeCoupledRefused: {code: output.CodeInvalidRequest, next: "Correct what the message names, then run the command again."},
		control.CodeCoupledUnclear: {code: output.CodeRuntime, next: "Run the command again. A handover that only one of the hosts knows changes nothing and ends by itself after 48 hours."},
		control.CodeCoupledInvalid: {code: output.CodeRuntime, next: "Check the state of qhost on that host with 'qhost doctor' there. Run the command again, or end the handover with 'qhost control handover cancel'."},
		control.CodeHandoverState:  {code: output.CodeRuntime, next: "Run it again when the other host answers. An administrator can look there where the stack runs: 'qhost stack handover list'."},
		control.CodeNotFound:       {code: output.CodeNotFound, next: "Check --id, --from, --to and the engines. 'qhost stack handover list' on each host shows its handovers."},
	}[remote.Code]
	if !ok {
		return coupledFailure(b, err, host)
	}
	return &cli.Failure{Code: r.code, Message: clitext.Plain(remote.Message), NextStep: onThisHost(b, r.next), Cause: err}
}
