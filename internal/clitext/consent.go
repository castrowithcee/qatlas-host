package clitext

import (
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// ErrShownChanged is what the run of a change answers when it would no longer do what was shown. Nothing of it ran.
var ErrShownChanged = errors.New("the change is not what was shown")

// Terminal is where a person answers; tests replace it.
var Terminal = AskTerminal{
	Attached: func() bool {
		if !cli.Interactive() {
			return false
		}
		f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return false
		}
		_ = f.Close()
		return true
	},
	Ask: func(gate *cobracli.Gate, question string) error {
		forgetTyped()
		return gate.Run(cobracli.Request{Question: question, Changes: true}, nothing)
	},
}

// AskTerminal says whether a person can answer and asks one the question of a change.
type AskTerminal struct {
	Attached func() bool
	Ask      func(gate *cobracli.Gate, question string) error
}

func nothing() error { return nil }

// forgetTyped drops what the terminal holds already, so that the rest of a pasted text never answers a question that was
// not shown yet. A terminal that cannot do it is asked all the same.
func forgetTyped() {
	if f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
		_ = dropInput(int(f.Fd()))
		_ = f.Close()
	}
}

// Consent is the yes that a change needs: --confirm gives it in advance, else the person at the terminal does once the
// plan was shown. An agent and a process without a terminal are never asked.
type Consent struct {
	gate *cobracli.Gate
	// missing is the error of a missing --confirm, nil when it was given.
	missing error
	asks    bool
}

// ConsentOf reads the flags of gate, which must have --confirm. Call it after the command line was parsed.
func ConsentOf(program *cobracli.Program, gate *cobracli.Gate) Consent {
	missing := gate.Run(cobracli.Request{Changes: true}, nothing)
	return Consent{gate: gate, missing: missing, asks: missing != nil && !program.Agent() && Terminal.Attached()}
}

// ShowOnly with planOnly is the consent of a caller that only wants to see the plan, also at a terminal: nobody is asked.
func (c Consent) ShowOnly(planOnly bool) Consent {
	c.asks = c.asks && !planOnly
	return c
}

// Given says that --confirm was given, so the plan is not shown.
func (c Consent) Given() bool { return c.missing == nil }

// Asks says that the person at the terminal is asked once the plan was shown.
func (c Consent) Asks() bool { return c.asks }

// Ask asks the person at the terminal. Where nobody can answer it returns the error of the missing --confirm.
func (c Consent) Ask(question string) error {
	if !c.asks {
		return c.missing
	}
	err := Terminal.Ask(c.gate, question)
	var f *cli.Failure
	if errors.As(err, &f) && f.Code == output.CodeConfirmationRequired {
		return c.missing // the terminal went away meanwhile
	}
	return err
}

// Change shows a change with show, asks question and runs it with run. With --confirm it runs at once; a gate with --yes
// then still asks question unless that is given too. Where nobody can answer it ends after show with the error of the
// missing --confirm. When run answers ErrShownChanged, the change is shown and asked again.
func (c Consent) Change(w io.Writer, question string, show, run func() error) error {
	return c.change(w, func() string { return question }, show, run)
}

func (c Consent) change(w io.Writer, question func() string, show, run func() error) error {
	if c.Given() {
		return c.gate.Run(cobracli.Request{Question: question(), Changes: true}, run)
	}
	for {
		if err := show(); err != nil {
			return err
		}
		if err := c.Ask(question()); err != nil {
			return err
		}
		if err := run(); !errors.Is(err, ErrShownChanged) {
			return err
		}
		_, _ = io.WriteString(w, ShownChangedNote)
	}
}

// ChangeText is Change for a change that look says as it would run now. Right before run look has to say what the person
// saw, else the change is shown and asked again. question is read after look. An error of look ends it after its text. With
// --confirm look is not called.
func (c Consent) ChangeText(w io.Writer, question func() string, look func() (string, error), run func() error) error {
	var shown string
	show := func() (err error) {
		shown, err = look()
		_, _ = io.WriteString(w, shown)
		return err
	}
	return c.change(w, question, show, func() error {
		if !c.Given() {
			switch now, err := look(); {
			case err != nil:
				return err
			case now != shown:
				return ErrShownChanged
			}
		}
		return run()
	})
}

// AddPlanFlag adds the option of a caller that has the terminal and asks for itself, such as the interface; it goes with
// ShowOnly. The option is hidden: a person only answers no.
func AddPlanFlag(cmd *cobra.Command, planOnly *bool) {
	cmd.Flags().BoolVar(planOnly, "plan", false, "show what the command would do and change nothing, without a question")
	_ = cmd.Flags().MarkHidden("plan")
	cmd.MarkFlagsMutuallyExclusive("plan", "confirm")
}

// ShownChangedNote stands before a change that is shown again.
const ShownChangedNote = "\nThe change did not run: it is not what you saw any more, because the host or your input changed it. It is now:\n\n"
