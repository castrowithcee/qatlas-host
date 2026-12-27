package clitext

import (
	"errors"
	"io"
	"os"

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
		return gate.Run(cobracli.Request{Question: question, Changes: true}, nothing)
	},
}

// AskTerminal says whether a person can answer and asks one the question of a change.
type AskTerminal struct {
	Attached func() bool
	Ask      func(gate *cobracli.Gate, question string) error
}

func nothing() error { return nil }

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

// ShowOnly is the consent of a caller that only wants to see the plan, also at a terminal: nobody is asked.
func (c Consent) ShowOnly() Consent {
	c.asks = false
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
	if c.Given() {
		return c.gate.Run(cobracli.Request{Question: question, Changes: true}, run)
	}
	for {
		if err := show(); err != nil {
			return err
		}
		if err := c.Ask(question); err != nil {
			return err
		}
		if err := run(); !errors.Is(err, ErrShownChanged) {
			return err
		}
		_, _ = io.WriteString(w, ShownChangedNote)
	}
}

// ShownChangedNote stands before a change that is shown again.
const ShownChangedNote = "\nThe change did not run: it is not what you saw any more, because the host or your input changed it. It is now:\n\n"
