package cli

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
)

// errNothingToDo ends the look at a change that finds everything as it is wanted.
var errNothingToDo = errors.New("nothing to do")

// changeBySteps gets the yes for the steps that look says, which are shown also with --confirm, and runs them with apply.
// Where look finds nothing to do, nobody is asked and none reports it.
func changeBySteps(c *cobra.Command, yes clitext.Consent, question func() string, look func() (string, error), apply, none func() error) error {
	w := c.ErrOrStderr()
	var err error
	if yes.Given() {
		var steps string
		steps, err = look()
		_, _ = io.WriteString(w, steps)
	}
	if err == nil {
		err = yes.ChangeText(w, question, look, apply)
	}
	if errors.Is(err, errNothingToDo) {
		return none()
	}
	return err
}
