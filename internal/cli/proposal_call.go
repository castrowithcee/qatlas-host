package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Reading the content of a proposal and calling the services for it.

// readProposalContent reads the content as the calling user from a file or standard input. It reads a little
// more than the limit, so the size check stays with the service while the client never reads without bound.
func readProposalContent(file string) (json.RawMessage, error) {
	var in io.Reader
	if file == "" || file == "-" {
		in = stdinStream()
	} else {
		f, err := os.Open(file)
		if err != nil {
			return nil, usageFailure("cannot read the content file: "+plainText(err.Error()), "Pass a readable file, or '-' for standard input.")
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	raw, err := io.ReadAll(io.LimitReader(in, control.ProposalMaxBytes+1))
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "cannot read the content: " + plainText(err.Error()),
			NextStep: "Run the command again.", Cause: err}
	}
	if len(raw) == 0 {
		return nil, usageFailure("the content is empty", "Pass the content as a JSON object.")
	}
	// A cut-off oversize content is not valid JSON; it is refused here with the same reason as the service gives.
	if !json.Valid(raw) {
		if len(raw) > control.ProposalMaxBytes {
			return nil, proposalTooLarge(nil)
		}
		return nil, usageFailure("the content is not valid JSON", "Pass the content as a JSON object.")
	}
	return json.RawMessage(raw), nil
}

func proposalTooLarge(cause error) error {
	return &cli.Failure{Code: output.CodeInvalidRequest, Message: "a proposal may hold at most 64 KiB", Usage: true,
		NextStep: "Shorten the content.", Cause: cause}
}

// proposalCall asks the deploy service; see proposalCallTo.
func proposalCall(c *cobra.Command, state *notRunning, command string, args, result any) error {
	return proposalCallTo(c, state, false, command, args, result)
}

// proposalCallTo asks the host service when host is set and the deploy service otherwise, and maps the codes of
// the proposal commands; any other failure stays as the shared mapping made it.
func proposalCallTo(c *cobra.Command, state *notRunning, host bool, command string, args, result any) error {
	var err error
	if host {
		err = hostCall(c, state, command, args, result)
	} else {
		err = credentialCall(c, state, command, args, result)
	}
	if err == nil {
		return nil
	}
	return proposalFailure(err)
}

// proposalFailure maps the codes of the proposal commands in a failure of the shared mapping.
func proposalFailure(err error) error {
	var f *cli.Failure
	if !errors.As(err, &f) {
		return err
	}
	if errors.Is(f.Cause, control.ErrTooLarge) {
		return proposalTooLarge(f.Cause)
	}
	var remote *control.Error
	if errors.As(f.Cause, &remote) {
		switch remote.Code {
		case control.CodeTooLarge:
			return proposalTooLarge(remote)
		case control.CodeProposalLimit:
			return &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message, Usage: true,
				NextStep: "Withdraw a proposal with 'qhost proposal withdraw <id>', then submit again.", Cause: remote}
		case control.CodeNotSubmitter:
			return &cli.Failure{Code: output.CodePermission, Message: remote.Message,
				NextStep: "Run 'sudo qhost proposal withdraw <id>', or close it with 'sudo qhost proposal reject <id>'.", Cause: remote}
		case control.CodeProposalChanged:
			return &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message + "; nothing was applied", Usage: true,
				NextStep: "Show the proposal with 'qhost proposal show <id>' and review it again.", Cause: remote}
		case control.CodeCommandsDisabled:
			return commandProposalFailure(remote)
		case control.CodeNotFound:
			return &cli.Failure{Code: output.CodeNotFound, Message: remote.Message,
				NextStep: "List the proposals with 'qhost proposal list'.", Cause: remote}
		}
	}
	return err
}
