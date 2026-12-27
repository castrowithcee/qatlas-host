package clitext

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
)

// consentRun runs a command with gates whose change ends as ends say, one after the other. answers are those of the
// person at the terminal, nil for no terminal.
func consentRun(t *testing.T, gates cobracli.Gates, answers []bool, ends []error, args ...string) (trace string, err error) {
	t.Helper()
	old := Terminal
	t.Cleanup(func() { Terminal = old })
	var did []string
	Terminal = AskTerminal{Attached: func() bool { return answers != nil }, Ask: func(_ *cobracli.Gate, q string) error {
		did = append(did, "ask "+q)
		yes := answers[0]
		answers = answers[1:]
		if yes {
			return nil
		}
		return &cli.Failure{Code: output.CodeConfirmationDeclined, Message: "declined", NextStep: "none"}
	}}
	var gate *cobracli.Gate
	var program *cobracli.Program
	root := &cobra.Command{Use: "demo", RunE: func(c *cobra.Command, _ []string) error {
		err = ConsentOf(program, gate).Change(c.ErrOrStderr(), "Do it?",
			func() error { did = append(did, "show"); return nil },
			func() error {
				did = append(did, "run")
				end := ends[0]
				ends = ends[1:]
				return end
			})
		return nil
	}}
	if program, err = cobracli.New(root, cobracli.Options{Version: "1"}); err != nil {
		t.Fatal(err)
	}
	gate = program.AddGate(root, gates)
	var out bytes.Buffer
	program.Execute(args, &out, &out)
	if strings.Contains(out.String(), "It is now") {
		did = append(did, "noted")
	}
	return strings.Join(did, ", "), err
}

func TestConsentGetsOneYesForWhatWasShown(t *testing.T) {
	change := cobracli.Gates{Change: true}
	both := cobracli.Gates{Change: true, Question: true}
	broken := errors.New("broken")
	for name, c := range map[string]struct {
		gates   cobracli.Gates
		answers []bool
		ends    []error
		args    []string
		want    string
		code    output.Code
	}{
		"yes":                         {change, []bool{true}, []error{nil}, nil, "show, ask Do it?, run", ""},
		"no":                          {change, []bool{false}, nil, nil, "show, ask Do it?", output.CodeConfirmationDeclined},
		"no terminal":                 {change, nil, nil, nil, "show", output.CodeConfirmationRequired},
		"agent":                       {change, []bool{true}, nil, []string{"--agent"}, "show", output.CodeConfirmationRequired},
		"--confirm":                   {change, []bool{true}, []error{nil}, []string{"--confirm"}, "run", ""},
		"--confirm, agent":            {change, nil, []error{nil}, []string{"--confirm", "--agent"}, "run", ""},
		"changed, yes":                {change, []bool{true, true}, []error{ErrShownChanged, nil}, nil, "show, ask Do it?, run, show, ask Do it?, run, noted", ""},
		"changed, no":                 {change, []bool{true, false}, []error{ErrShownChanged}, nil, "show, ask Do it?, run, show, ask Do it?, noted", output.CodeConfirmationDeclined},
		"both flags at a terminal":    {both, []bool{true}, []error{nil}, nil, "show, ask Do it?, run", ""},
		"both flags given":            {both, nil, []error{nil}, []string{"--confirm", "--yes"}, "run", ""},
		"--yes alone is no --confirm": {both, nil, nil, []string{"--yes"}, "show", output.CodeConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := consentRun(t, c.gates, c.answers, c.ends, c.args...)
			var f *cli.Failure
			if errors.As(err, &f); got != c.want || (f != nil) != (c.code != "") || f != nil && f.Code != c.code {
				t.Errorf("did %q, want %q, error %v", got, c.want, err)
			}
		})
	}
	if _, err := consentRun(t, change, []bool{true}, []error{broken}); !errors.Is(err, broken) {
		t.Errorf("the error of the run is %v", err)
	}
}

func TestConsentOnlyShowsForACallerThatAsksItself(t *testing.T) {
	c := Consent{missing: errors.New("missing"), asks: true}.ShowOnly(true)
	if c.Asks() || c.Given() || c.Ask("Do it?") == nil {
		t.Errorf("%+v", c)
	}
}
