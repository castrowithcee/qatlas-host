package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
)

// previewStep plans a step for the confirmation. One with keys is planned with them, so that the sentence names their
// fingerprints; the password is a placeholder.
func previewStep(s profile.Step) (hostchange.Plan, error) {
	if !s.ByPerson() {
		return changeEnv.registry().Preview(s.Action, s.Args)
	}
	input, err := profilehost.Input(s, []byte(hostchange.DefaultPreviewSecret))
	if err != nil {
		return hostchange.Plan{}, err
	}
	return changeEnv.registry().Describe(s.Action, s.Args, input)
}

// showStepInput names every key of the step and whether a password is asked. The comment of a key is quoted, since it
// comes from the profile.
func showStepInput(w io.Writer, s profile.Step) {
	for _, line := range s.Keys {
		if k, err := hostchange.ParseKey(line); err == nil {
			_, _ = fmt.Fprintf(w, "SSH key of %s: %s %s %q\n", s.Args[0], k.Type, k.Fingerprint, k.Comment)
		}
	}
	if s.Password {
		_, _ = fmt.Fprintf(w, "The initial password of %s is asked when the step runs.\n", s.Args[0])
	}
}

// stepInputs is the standard input of the action of each step; a password is read from the person.
func stepInputs(c *cobra.Command, secrets *redact.Redactor, steps []profile.Step) ([][]byte, error) {
	out := make([][]byte, len(steps))
	for i, s := range steps {
		var password string
		if s.Password {
			var err error
			if password, err = readInitialPassword(c, s.Args[0]); err != nil {
				return nil, err
			}
			secrets.Add(password)
		}
		input, err := profilehost.Input(s, []byte(password))
		if err != nil {
			return nil, changeFailed(fmt.Errorf("profile apply: %w", err))
		}
		if s.Password {
			secrets.Add(string(input))
		}
		out[i] = input
	}
	return out, nil
}

// readInitialPassword asks twice at a terminal and reads one line else.
func readInitialPassword(c *cobra.Command, user string) (string, error) {
	prompts := []string{"Initial password"}
	if f, ok := stdinStream().(*os.File); ok && isTerminal(f) {
		prompts = append(prompts, "Repeat the initial password")
	}
	values, err := readSecrets(c, user, prompts)
	if err != nil {
		return "", err
	}
	if len(values) == 2 && values[0] != values[1] {
		return "", usageFailure("the two passwords differ", "Run the command again and enter the same password twice.")
	}
	return values[0], nil
}
