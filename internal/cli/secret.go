package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func newSecretCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "secret",
		Short: "Set, list and delete the secrets of a stack",
		Long: "The secrets of a stack live in its secrets.env, which exists on this host only and is never versioned.\n" +
			"A key should stand in secrets.env or in .env, not in both: secrets.env wins at deploy. A change does not redeploy the stack: it applies\n" +
			"at the next deployment, so run 'qhost stack deploy <stack>' afterwards. Values are never shown or\n" +
			"logged. list reads and needs no sudo for an administrator in the group qhost; set and delete need sudo.",
	}
	var setEngine, listEngine string
	set := &cobra.Command{
		Use:   "set <stack> <KEY>",
		Short: "Write a secret read from the terminal or stdin to secrets.env",
		Long: "set reads the value without echo when standard input is a terminal, and otherwise from standard\n" +
			"input up to the end of input, dropping one trailing line end. The value is never an argument: it\n" +
			"would show in the process list and the shell history. A key has 1 to 128 characters: letters, digits,\n" +
			"'_', '.' or '-', starting with a letter or '_'. A value has 4 to 8192 bytes of text without control\n" +
			"characters; a value with a single quote must not contain '$'. The file is created with mode 0600 if it\n" +
			"does not exist, and an existing key is replaced. A key that also stands in .env is set with a warning:\n" +
			"secrets.env wins at deploy, and the value in .env stays in Git until you remove it there. The version\n" +
			"variable of an image is refused, because updates write .env. The command waits for a run of the stack\n" +
			"to end. Replacing an existing secrets.env keeps its group and its mode without rights for others.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usageFailure("secret set takes exactly two arguments, the stack and the key; the value is never accepted as an argument",
					"Run 'qhost stack secret set <stack> <KEY>' and enter the value at the prompt or pipe it on standard input.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			stack, key := args[0], args[1]
			if !stacks.ValidSecretKey(key) {
				return usageFailure(stacks.ErrInvalidSecretKey.Error(), "Choose another key and run the command again.")
			}
			if err := routeStacks(c, state, setEngine, stack); err != nil {
				return err
			}
			value, err := readValue(c, key)
			if err != nil {
				return err
			}
			secrets.Add(value)
			var res control.SecretResult
			if err := secretCall(c, state, control.SecretSetCommand,
				control.SecretSetArgs{Stack: stack, Key: key, Value: value}, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), secretSetObject(program.Format(), res))
		},
	}
	list := &cobra.Command{
		Use:   "list <stack>",
		Short: "List the secret keys of a stack",
		Long:  "list shows the keys in the stack's secrets.env, never their values.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeStacks(c, state, listEngine, args[0]); err != nil {
				return err
			}
			var res control.SecretListResult
			if err := secretCall(c, state, control.SecretListCommand, control.SecretListArgs{Stack: args[0]}, &res); err != nil {
				return err
			}
			rows := make([]output.Row, 0, len(res.Keys))
			for _, k := range res.Keys {
				rows = append(rows, output.Row{"key": k})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"key"}, Rows: rows})
		},
	}
	del := newSecretDeleteCommand(program, state)
	addEngineFlag(set, &setEngine, stackEngineUsage, stackEngineNote)
	addEngineFlag(list, &listEngine, stackEngineUsage, stackEngineNote)
	group.AddCommand(set, list, del)
	return group
}

func newSecretDeleteCommand(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	var gate *cobracli.Gate
	del := &cobra.Command{
		Use:   "delete <stack> <KEY> [--yes]",
		Short: "Remove a secret from secrets.env",
		Long: "delete removes the key from the stack's secrets.env and keeps the rest of the file. The stack is not\n" +
			"redeployed; a deployment without a key the Compose files need fails. The value is lost: at a terminal the\n" +
			"command asks first (default no); without a terminal it refuses unless --yes is given (with --agent, --yes\n" +
			"is always needed).",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if !stacks.ValidSecretKey(args[1]) {
				return usageFailure(stacks.ErrInvalidSecretKey.Error(), "Check the keys with 'qhost stack secret list "+args[0]+"'.")
			}
			if err := routeStacks(c, state, engine, args[0]); err != nil {
				return err
			}
			question := fmt.Sprintf("Delete the secret %s of the stack %s? Its value is lost and cannot be brought back.", args[1], args[0])
			return gate.Run(cobracli.Request{Question: question}, func() error {
				var res control.SecretResult
				if err := secretCall(c, state, control.SecretDeleteCommand,
					control.SecretKeyArgs{Stack: args[0], Key: args[1]}, &res); err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
					{Name: "stack", Value: res.Stack}, {Name: "key", Value: res.Key}, {Name: "deleted", Value: true},
				}})
			})
		},
	}
	gate = program.AddGate(del, cobracli.Gates{Question: true})
	addEngineFlag(del, &engine, stackEngineUsage, stackEngineNote)
	return del
}

// secretSetObject is the answer of set; warnings are a list in a structured format and one text otherwise.
func secretSetObject(format output.Format, res control.SecretResult) output.Object {
	fields := []output.Field{
		{Name: "stack", Value: res.Stack}, {Name: "key", Value: res.Key}, {Name: "stored", Value: true},
		{Name: "replaced", Value: res.Replaced},
	}
	if len(res.Warnings) > 0 {
		var w any = res.Warnings
		if !structuredFormat(format) {
			w = strings.Join(res.Warnings, " ")
		}
		fields = append(fields, output.Field{Name: "warnings", Value: w})
	}
	return output.Object{Fields: fields}
}

// secretCall answers a key that is the version variable of an image: the generic mapping of key-exists belongs
// to the service key.
func secretCall(c *cobra.Command, state *notRunning, command string, args, result any) error {
	err := credentialCall(c, state, command, args, result)
	var f *cli.Failure
	if errors.As(err, &f) && f.Code == output.CodeConfirmationRequired && f.Usage {
		var remote *control.Error
		if errors.As(f.Cause, &remote) && remote.Code == control.CodeKeyExists {
			return &cli.Failure{Code: output.CodeInvalidRequest, Message: remote.Message, Usage: true,
				NextStep: "Keep the key in .env, where updates write the version, and choose another key for the secret.", Cause: f.Cause}
		}
	}
	return err
}
