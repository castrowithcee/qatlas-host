package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const profileSourceLong = "The profile source is one Git repository that profiles are taken from: a repository with a remote, reached over SSH with\n" +
	"a deploy key of its own, or a folder on this host without one. The host service reads it once an hour and on 'fetch',\n" +
	"and only ever reads. Every .yaml or .yml file in it can be a profile. A new state never has an effect by itself: status\n" +
	"shows it as a deviation of the layers whose profile came from there, show prints a file or its difference to a layer, and\n" +
	"take gives a layer the file exactly as shown, with sudo and --confirm. set, remove, fetch, probe and take need sudo; status, key\n" +
	"and show run without it for an administrator in the group qhost. See 'qhost help profiles'."

func newProfileSourceCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{Use: "source", Short: "Take profiles from a Git repository, with or without a remote", Long: profileSourceLong}
	group.AddCommand(newProfileSourceSet(program, state), newProfileSourceRemove(program, state), newProfileSourceKey(program, state),
		newProfileSourceStatus(program, state), newProfileSourceFetch(program, state), newProfileSourceShow(program, state),
		newProfileSourceTake(program, state, secrets), newProfileSourceProbe(program, state))
	return group
}

// profileSourceNext are the next steps after a refusal of the profile source by its code.
var profileSourceNext = map[string]string{
	control.CodeNoProfileSource: "Set one with 'sudo qhost profile source set <ssh-url or folder> --confirm'.",
	control.CodeHeadMoved:       "Run 'qhost profile source show <file> --layer <layer>' for the state of now, then take that one.",
	control.CodeHostKey:         "Do not continue unless the difference is explained and verified with the operator of the Git platform.",
	control.CodeVaultLocked:     "Open the vault with 'sudo qhost vault unlock', then run the command again.",
	control.CodeNotFound:        "Run 'qhost profile source status' for the files of the last state.",
	control.CodeRemote:          "Check the address and the connection, then run the command again.",
	control.CodeInvalid:         "Correct what the message names and run the command again.",
	control.CodeInternal:        "Follow the message; the log is in 'journalctl -u qhost'.",
}

// profileSourceCall asks the host service about the profile source; it waits for a Git server where one is asked.
func profileSourceCall(c *cobra.Command, state *notRunning, command string, args, result any) error {
	err := callFor(c.Context(), remoteCallLimit, hostEndpoint(), command, args, result)
	if err == nil {
		return nil
	}
	if errors.Is(err, client.ErrNotRunning) {
		state.seen = true
	}
	var remote *control.Error
	if errors.As(err, &remote) {
		if next, ok := profileSourceNext[remote.Code]; ok {
			return &cli.Failure{Code: output.Code(remote.Code), Message: plainText(remote.Message), NextStep: next, Cause: err}
		}
	}
	return hostFailure(err)
}

func newProfileSourceStatus(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the profile source, its last state and the layers that differ from it",
		Long: "status prints the source, the commit of the last state with the time it was read, the last attempt with its error when it\n" +
			"failed, and each profile file with whether it fits as a stored profile. For each layer whose profile was taken from the\n" +
			"source it names the file and the commit and the state: unchanged, new-state-available, removed-in-source or unknown.\n" +
			"It reads what the host service knows; 'sudo qhost profile source fetch' looks at the repository now.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.ProfileSourceResult
			if err := profileSourceCall(c, state, control.ProfileSourceCommand, nil, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), profileSourceObject(program.Format(), res))
		},
	}
}

func newProfileSourceFetch(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "fetch",
		Short: "Read the profile source now (needs sudo)",
		Long: "fetch reads the repository now instead of at the next hour and prints the status. It only reads: nothing is pushed or\n" +
			"committed and no profile of a layer changes. When the repository cannot be read, the last state stays, the status names\n" +
			"the error, and the exit code is 1.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.ProfileSourceResult
			if err := profileSourceCall(c, state, control.ProfileSourceFetchCommand, nil, &res); err != nil {
				return err
			}
			if err := output.Encode(c.OutOrStdout(), program.Format(), profileSourceObject(program.Format(), res)); err != nil {
				return err
			}
			if res.Error != "" {
				return &cli.Failure{Code: output.CodeRuntime, Message: "the profile source cannot be read: " + plainText(res.Error),
					NextStep: "Follow the message, then run 'sudo qhost profile source fetch' again. The last state stays until then."}
			}
			return nil
		},
	}
}

func newProfileSourceKey(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "key",
		Short: "Show the public key to enter on the Git platform",
		Long: "key prints the public part of the deploy key of the profile source. Enter it on the Git platform as a deploy key of the\n" +
			"repository with read access only. The host service made the key when the source was set and never shows the private part.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			var res control.ProfileSourceResult
			if err := profileSourceCall(c, state, control.ProfileSourceCommand, nil, &res); err != nil {
				return err
			}
			if res.PublicKey == "" {
				return &cli.Failure{Code: output.CodeRuntime, Message: "there is no key: this host has no profile source with a remote",
					NextStep: "Set one with 'sudo qhost profile source set <ssh-url> --confirm'; a folder on this host needs no key."}
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "public_key", Value: res.PublicKey}}})
		},
	}
}

// profileSourceObject is the status: lists for JSON and TOON, one line per file and layer for a person.
func profileSourceObject(format output.Format, res control.ProfileSourceResult) output.Object {
	f := []output.Field{{Name: "set", Value: res.Set}}
	add := func(name, value string) {
		if value != "" {
			f = append(f, output.Field{Name: name, Value: plainText(value)})
		}
	}
	at := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	add("source", res.Source)
	add("commit", res.Commit)
	add("fetched_at", at(res.FetchedAt))
	add("checked_at", at(res.CheckedAt))
	add("error", res.Error)
	add("public_key", res.PublicKey)
	add("host_key", res.HostKey)
	if structuredFormat(format) {
		f = append(f, output.Field{Name: "files", Value: sourceFileRows(res.Files)}, output.Field{Name: "layers", Value: sourceLayerRows(res.Layers)})
	} else {
		for _, x := range res.Files {
			add("file "+x.Path, sourceFileText(x))
		}
		for _, l := range res.Layers {
			add("layer "+l.Layer, sourceLayerText(l))
		}
	}
	if res.Skipped > 0 {
		f = append(f, output.Field{Name: "skipped_files", Value: res.Skipped})
	}
	add("next_step", profileSourceStep(res))
	return output.Object{Fields: f}
}

func sourceFileRows(files []control.ProfileSourceFile) []map[string]any {
	rows := []map[string]any{}
	for _, x := range files {
		row := map[string]any{"path": x.Path, "fits": x.Fits}
		if x.Problem != "" {
			row["problem"] = plainText(x.Problem)
		}
		rows = append(rows, row)
	}
	return rows
}

func sourceLayerRows(layers []control.ProfileSourceLayer) []map[string]any {
	rows := []map[string]any{}
	for _, l := range layers {
		row := map[string]any{"layer": l.Layer, "state": l.State}
		for name, value := range map[string]string{"path": l.Path, "commit": l.Commit, "problem": l.Problem} {
			if value != "" {
				row[name] = plainText(value)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func sourceFileText(x control.ProfileSourceFile) string {
	if x.Fits {
		return "fits"
	}
	return "does not fit: " + x.Problem
}

func sourceLayerText(l control.ProfileSourceLayer) string {
	text := l.State
	if l.Path != "" {
		text += fmt.Sprintf(" (%s at %s)", l.Path, l.Commit)
	}
	if l.Problem != "" {
		text += ": " + l.Problem
	}
	return text
}

func profileSourceStep(res control.ProfileSourceResult) string {
	switch {
	case !res.Set:
		return "Set a Git repository with 'sudo qhost profile source set <ssh-url or folder> --confirm'."
	case res.CheckedAt == nil:
		return "Enter the public key on the Git platform as a deploy key with read access, then run 'sudo qhost profile source fetch'."
	}
	for _, l := range res.Layers {
		if l.State == control.ProfileLayerNewer {
			return fmt.Sprintf("See what is new with 'qhost profile source show %s --layer %s'.", l.Path, l.Layer)
		}
	}
	return ""
}

func newProfileSourceShow(program *cobracli.Program, state *notRunning) *cobra.Command {
	var layer, commit string
	cmd := &cobra.Command{
		Use:   "show <file> [--layer <base|role|deviation>]",
		Short: "Show a file of the profile source, or its difference to the profile of a layer",
		Long: "show prints the file exactly as the commit of the last state has it. With --layer it prints the difference to the profile\n" +
			"the layer has now: lines with - go away, lines with + are new. --commit names the commit you expect and refuses another\n" +
			"one. A file that does not fit as a stored profile is not printed, because it can hold a password.",
		Args: exactlyOne("file"),
		RunE: func(c *cobra.Command, args []string) error {
			file, err := readSourceFile(c, state, args[0], commit)
			if err != nil {
				return err
			}
			fields := []output.Field{{Name: "path", Value: file.Path}, {Name: "commit", Value: file.Commit}}
			name, lines := "content", sourceLines(file.Content)
			if layer != "" {
				l, err := profile.ParseLayer(layer)
				if err != nil {
					return usageFailure(err.Error(), "Use base, role or deviation.")
				}
				diff, err := layerDiff(l, file.Content)
				if err != nil {
					return err
				}
				name, lines = "difference", diff
				fields = append(fields, output.Field{Name: "layer", Value: layer}, output.Field{Name: "changed", Value: len(diff) > 0})
			}
			if structuredFormat(program.Format()) {
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: append(fields, output.Field{Name: name, Value: lines})})
			}
			if layer != "" && len(lines) == 0 {
				lines = []string{"The profile of the layer " + layer + " is this file; there is no difference."}
			}
			return printSourceLines(c.OutOrStdout(), lines)
		},
	}
	cmd.Flags().StringVar(&layer, "layer", "", "show the difference to the profile of this layer: base, role or deviation")
	cmd.Flags().StringVar(&commit, "commit", "", "the commit you expect, at least its first 7 digits")
	return cmd
}

// readSourceFile reads a file that fits as a stored profile at the commit of the last state.
func readSourceFile(c *cobra.Command, state *notRunning, path, commit string) (control.ProfileSourceFileResult, error) {
	var res control.ProfileSourceFileResult
	if err := profileSourceCall(c, state, control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: path, Commit: commit}, &res); err != nil {
		return res, err
	}
	if !res.Fits {
		return res, &cli.Failure{Code: output.CodeInvalidRequest, Message: res.Path + " does not fit as a stored profile: " + plainText(res.Problem),
			NextStep: "Fix the file in the repository, commit it, and fetch again with 'sudo qhost profile source fetch'."}
	}
	return res, nil
}

// layerDiff compares the profile of the layer with text; nil means they are the same.
func layerDiff(l profile.Layer, text string) ([]string, error) {
	now, err := os.ReadFile(filepath.Join(profileDir(), l.File()))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "the profile of the layer cannot be read: " + err.Error(),
			NextStep: "Run the command as an administrator in the group qhost or with sudo.", Cause: err}
	}
	lines := profile.Diff(now, []byte(text))
	for i := range lines {
		lines[i] = plainText(lines[i])
	}
	return lines, nil
}

// sourceLines are the lines of a foreign file, safe for a terminal.
func sourceLines(text string) []string {
	var out []string
	for _, l := range profile.Diff(nil, []byte(text)) {
		out = append(out, plainText(l[1:]))
	}
	return out
}

func printSourceLines(w io.Writer, lines []string) error {
	for _, l := range lines {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	return nil
}
