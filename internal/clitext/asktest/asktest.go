// Package asktest is a person at the terminal for the tests of the commands that ask before they change something.
package asktest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
)

// Nobody is for the TestMain of a package: nobody is asked, also where the tests run in a terminal.
func Nobody() { clitext.Terminal.Attached = func() bool { return false } }

// Answers puts a person at the terminal who gives the answers in turn and no once they are used up. An answer runs first
// what before holds under its index. The questions are returned.
func Answers(t testing.TB, before map[int]func(), answers ...bool) *[]string {
	t.Helper()
	old := clitext.Terminal
	t.Cleanup(func() { clitext.Terminal = old })
	asked := &[]string{}
	clitext.Terminal = clitext.AskTerminal{Attached: func() bool { return true }, Ask: func(_ *cobracli.Gate, question string) error {
		i := len(*asked)
		*asked = append(*asked, question)
		if f := before[i]; f != nil {
			f()
		}
		if i < len(answers) && answers[i] {
			return nil
		}
		return &cli.Failure{Code: output.CodeConfirmationDeclined, Usage: true, Message: "confirmation was declined",
			NextStep: "No change was made."}
	}}
	return asked
}

// Paths are the commands below root that take --confirm, without the name of root.
func Paths(root *cobra.Command) []string {
	var out []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Flags().Lookup("confirm") != nil {
			out = append(out, strings.TrimPrefix(c.CommandPath(), root.Name()+" "))
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
	slices.Sort(out)
	return out
}

// Check runs a command line that takes --confirm three times without it: where nobody can answer it ends as unconfirmed,
// at a terminal the answer no changes nothing, and one yes has the effect want, which effect reads.
func Check(t *testing.T, run func() (code int, stderr string), effect func() string, want string) {
	t.Helper()
	try := func(asked *[]string, code int, errText, want string) {
		t.Helper()
		got, stderr := run()
		if got != code || !strings.Contains(stderr, errText) {
			t.Fatalf("code %d, want %d with %q, stderr %q", got, code, errText, stderr)
		}
		if got := fmt.Sprintf("%d asked, did %s", len(*asked), effect()); got != want {
			t.Fatalf("%s, want %s, questions %q", got, want, *asked)
		}
	}
	try(&[]string{}, cli.ExitUsage, string(output.CodeConfirmationRequired), "0 asked, did ")
	asked := Answers(t, nil)
	try(asked, cli.ExitUsage, string(output.CodeConfirmationDeclined), "1 asked, did ")
	if q := (*asked)[0]; len(strings.Fields(q)) < 4 || !strings.HasSuffix(q, "?") {
		t.Errorf("the question names no effect: %q", q)
	}
	try(Answers(t, nil, true), 0, "", "1 asked, did "+want)
}
