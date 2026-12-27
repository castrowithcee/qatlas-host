package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

func newProfileSourceSet(program *cobracli.Program, state *notRunning) *cobra.Command {
	var gate *cobracli.Gate
	var fingerprint string
	cmd := &cobra.Command{
		Use:   "set <ssh-url|folder> [--fingerprint <SHA256:...>]",
		Short: "Set the Git repository that profiles are taken from (needs sudo)",
		Long: "set makes one Git repository the source of profiles and replaces the one that was set. An SSH address is user@host:path or\n" +
			"ssh://[user@]host[:port]/path: the host service makes a deploy key of its own and keeps its private part with its other\n" +
			"credentials, in the vault once there is one. Enter the public part, which set prints, on the Git platform with read\n" +
			"access, then run fetch. The host key of the server is shown with its fingerprint and stored only after you confirm it: at a\n" +
			"terminal by answering the question, otherwise with --fingerprint. A host key that changed needs --fingerprint.\n" +
			"A folder is the absolute path of a repository on this host, with or without a working copy. It is read where it lies, as\n" +
			"the user qhost, and only what is committed on its checked-out branch counts. qhost never changes the folder or its\n" +
			"permissions; when it cannot read it, the message says what to allow.\n" +
			"Without --confirm it shows what happens and changes nothing (exit code 2). Layers keep the profiles they have.",
		Args: exactlyOne("SSH address or folder"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("profile source set"); err != nil {
				return err
			}
			return setProfileSource(c, program, state, args[0], fingerprint, clitext.ConsentOf(program, gate))
		},
	}
	cmd.Flags().StringVar(&fingerprint, "fingerprint", "", "expected SHA256 fingerprint of the server's host key; required without a terminal")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func setProfileSource(c *cobra.Command, program *cobracli.Program, state *notRunning, source, fingerprint string, yes clitext.Consent) error {
	a := control.ProfileSourceSetArgs{Source: source, Fingerprint: fingerprint}
	var probe control.RepoProbeResult
	look := func() (string, error) {
		return fmt.Sprintf("Take profiles from the Git repository %s on this host. The host service reads what is committed on its checked-out branch\n"+
			"once an hour, as the user qhost, and changes nothing in it. No layer gets another profile by this.\n", plainText(source)), nil
	}
	question := func() string { return "Take profiles from the repository " + shortText(source) + " on this host?" }
	if !filepath.IsAbs(source) {
		if err := gitrepo.ValidateURL(source); err != nil {
			return usageFailure(err.Error()+", or the absolute path of a repository on this host", "Pass an SSH address such as user@host:path, or an absolute path.")
		}
		look = func() (string, error) {
			err := profileSourceCall(c, state, control.ProfileSourceProbeCommand, control.RepoProbeArgs{URL: source}, &probe)
			if err != nil {
				return "", err
			}
			var b strings.Builder
			showRemoteSource(&b, source, probe, yes.Asks())
			if yes.Asks() {
				err = refuseSourceHostKey(c, probe, fingerprint)
			}
			return b.String(), err
		}
		question = func() string {
			if probe.Pinned || fingerprint != "" {
				return "Take profiles from the repository " + shortText(source) + "?"
			}
			return "Trust the host key " + probe.Fingerprint + " and take profiles from the repository " + shortText(source) + "?"
		}
		if yes.Given() {
			if _, err := look(); err != nil {
				return err
			}
			if err := trustSourceHostKey(c, probe, fingerprint); err != nil {
				return err
			}
		}
	}
	return yes.ChangeText(c.ErrOrStderr(), question, look, func() error {
		if !filepath.IsAbs(source) {
			a.Fingerprint = probe.Fingerprint
		}
		var res control.ProfileSourceResult
		if err := profileSourceCall(c, state, control.ProfileSourceSetCommand, a, &res); err != nil {
			return err
		}
		return output.Encode(c.OutOrStdout(), program.Format(), profileSourceObject(program.Format(), res))
	})
}

func newProfileSourceProbe(program *cobracli.Program, state *notRunning) *cobra.Command {
	return &cobra.Command{
		Use:   "probe <ssh-url>",
		Short: "Show the host key a Git server presents for the profile source; stores nothing (needs sudo)",
		Long: "probe connects to the server of the SSH address, which leaves the host, and prints the host, port, key_type, public_key and\n" +
			"the SHA256 fingerprint of the key it shows, whether that key is the one confirmed for the profile source, and, when the\n" +
			"server shows another key than the confirmed one, changed and the fingerprint that was confirmed. Nothing is stored. Compare the\n" +
			"fingerprint with the Git platform before you pass it to --fingerprint of 'set'.",
		Args: exactlyOne("SSH address"),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("profile source probe"); err != nil {
				return err
			}
			if err := gitrepo.ValidateURL(args[0]); err != nil {
				return usageFailure(err.Error(), "Pass an SSH address such as user@host:path.")
			}
			var probe control.RepoProbeResult
			if err := profileSourceCall(c, state, control.ProfileSourceProbeCommand, control.RepoProbeArgs{URL: args[0]}, &probe); err != nil {
				return err
			}
			fields := []output.Field{{Name: "host", Value: probe.Host}, {Name: "port", Value: probe.Port}, {Name: "key_type", Value: probe.KeyType},
				{Name: "public_key", Value: probe.PublicKey}, {Name: "fingerprint", Value: probe.Fingerprint}, {Name: "pinned", Value: probe.Pinned}}
			if probe.Changed {
				fields = append(fields, output.Field{Name: "changed", Value: true}, output.Field{Name: "pinned_fingerprint", Value: probe.PinnedFingerprint})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: fields})
		},
	}
}

// showRemoteSource says what a remote source is and whose host key it shows; asked is for a person who answers right below.
func showRemoteSource(w io.Writer, source string, probe control.RepoProbeResult, asked bool) {
	_, _ = fmt.Fprintf(w, "Take profiles from the Git repository %s. The host service reads it once an hour over SSH with a deploy key of its own,\n"+
		"whose private part stays with its other credentials, and never writes to it. No layer gets another profile by this.\n", plainText(source))
	_, _ = fmt.Fprintf(w, "Host key of %s\n  type:        %s\n  fingerprint: %s\n", probeTarget(probe), probe.KeyType, probe.Fingerprint)
	switch {
	case probe.Changed:
		_, _ = fmt.Fprintf(w, "This is NOT the host key you confirmed before (%s). Find out why before you go on.\n", probe.PinnedFingerprint)
	case probe.Pinned:
		_, _ = fmt.Fprintln(w, "You confirmed this host key before.")
	}
	switch {
	case probe.Pinned:
	case asked:
		_, _ = fmt.Fprintln(w, "Compare the fingerprint with the Git platform before you answer.")
	default:
		_, _ = fmt.Fprintf(w, "Compare the fingerprint with the Git platform, then add --fingerprint %s --confirm.\n", probe.Fingerprint)
	}
}

// trustSourceHostKey is trustProbe, where a host key that changed is never confirmed by a plain yes.
func trustSourceHostKey(c *cobra.Command, probe control.RepoProbeResult, fingerprint string) error {
	if err := refuseSourceHostKey(c, probe, fingerprint); err != nil {
		return err
	}
	return trustProbe(c, probe, fingerprint)
}

// refuseSourceHostKey refuses a host key that a yes does not cover: one that changed, unless the person named it, and
// another one than the person named.
func refuseSourceHostKey(c *cobra.Command, probe control.RepoProbeResult, fingerprint string) error {
	if probe.Changed && fingerprint == "" {
		return &cli.Failure{Code: output.CodeAuth, Message: fmt.Sprintf("the host key of %s changed: you confirmed %s, the server now shows %s; nothing was stored",
			probeTarget(probe), probe.PinnedFingerprint, probe.Fingerprint),
			NextStep: "Verify the new host key with the operator of the Git platform, then run the command again with --fingerprint " + probe.Fingerprint + "."}
	}
	if fingerprint != "" {
		return trustProbe(c, probe, fingerprint) // asks nobody when it has a fingerprint
	}
	return nil
}

func newProfileSourceRemove(program *cobracli.Program, state *notRunning) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove the profile source with its key (needs sudo)",
		Long: "remove ends the profile source: its deploy key, the confirmed host key and the copy the host service keeps are deleted. A\n" +
			"folder on this host stays as it is, and so does every profile a layer has. Remove the deploy key on the Git platform\n" +
			"yourself. Without --confirm it shows what happens and changes nothing (exit code 2).",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("profile source remove"); err != nil {
				return err
			}
			w := c.ErrOrStderr()
			show := func() error {
				_, err := fmt.Fprintln(w, "Remove the profile source: its deploy key and the copy of the host service are deleted. The repository and the profiles of the layers stay.")
				return err
			}
			return clitext.ConsentOf(program, gate).Change(w, "Remove the profile source of this host with its deploy key?", show, func() error {
				var res control.ProfileSourceResult
				if err := profileSourceCall(c, state, control.ProfileSourceRemoveCommand, nil, &res); err != nil {
					return err
				}
				return output.Encode(c.OutOrStdout(), program.Format(), profileSourceObject(program.Format(), res))
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newProfileSourceTake(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var commit string
	cmd := &cobra.Command{
		Use:   "take <base|role|deviation> <file> [--commit <commit>]",
		Short: "Give a layer a file of the profile source (needs sudo)",
		Long: "take gives the layer the file exactly as the commit of the last state has it, replaces the profile the layer has, and records\n" +
			"the file and the commit next to it in " + profile.Dir + ". Without --confirm it shows the difference to the profile of the\n" +
			"layer, the sentence and the commands, and changes nothing (exit code 2). --confirm needs --commit with the commit that was\n" +
			"shown, so that a state that came in between is refused instead of taken unseen. 'sudo qhost host undo' puts the old\n" +
			"profile and its record back.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			if err := requireRoot("profile source take"); err != nil {
				return err
			}
			layer, err := profile.ParseLayer(args[0])
			if err != nil {
				return usageFailure(err.Error(), "Use base, role or deviation.")
			}
			yes := clitext.ConsentOf(program, gate)
			if yes.Given() && commit == "" {
				return usageFailure("--confirm needs --commit with the commit you looked at",
					"Run the command without --confirm first; it shows the difference and the commit.")
			}
			file, err := readSourceFile(c, state, args[1], commit)
			if err != nil {
				return err
			}
			if !yes.Given() {
				diff, err := layerDiff(layer, file.Content)
				if err != nil {
					return err
				}
				w := c.ErrOrStderr()
				_, _ = fmt.Fprintf(w, "Difference of the layer %s to %s at commit %s (%d lines):\n", layer, file.Path, file.Commit, len(diff))
				if err := printSourceLines(w, diff); err != nil {
					return err
				}
				if !yes.Asks() {
					_, _ = fmt.Fprintf(w, "To take exactly this state, add --commit %s --confirm.\n", file.Commit)
				}
			}
			return applyChange(c, program, secrets, yes, hostChange{args: []string{hostchange.ActionProfileTake, string(layer), file.Path, file.Commit},
				question: "Give the layer " + string(layer) + " the file " + file.Path + " at commit " + file.Commit + "?", secret: []byte(file.Content)})
		},
	}
	cmd.Flags().StringVar(&commit, "commit", "", "the commit that was shown, at least its first 7 digits; needed with --confirm")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}
