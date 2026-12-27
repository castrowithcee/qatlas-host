package userinstall

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
)

// pathMarker is the line the installer of the kit puts before its PATH line in a login profile.
const pathMarker = "# added by the Qatlas Host installer"

var profiles = []string{".zprofile", ".bash_profile", ".profile"}

const uninstallLong = "uninstall removes this user installation: the program, its manpages and documents below the same prefix and the\n" +
	"PATH line that the installer added to your login profile. A folder added for fish with fish_add_path stays.\n" +
	"The vault of your own control station stays, and the command names its folder. --delete-vault also deletes it, with\n" +
	"its keys, the coupled hosts and the kept backup keys; that cannot be undone.\n" +
	"It first shows what it will do; without --confirm it stops there with exit code 2 and changes nothing. With --confirm\n" +
	"it asks for confirmation on a terminal, a second time for the vault, and --yes answers the questions."

// removal is what an uninstall changes.
type removal struct {
	install Install
	// profiles maps each login profile that holds the PATH line of this installation to its content without it.
	profiles map[string]string
	// vault is the folder of the own control station, empty when there is none.
	vault       string
	deleteVault bool
}

func newUninstallCommand(program *cobracli.Program, env Env) *cobra.Command {
	var deleteVault bool
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove qhost from this user account",
		Long:  uninstallLong,
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			i, err := env.installation()
			if err != nil {
				return err
			}
			return uninstall(c, program, gate, i, deleteVault)
		},
	}
	cmd.Flags().BoolVar(&deleteVault, "delete-vault", false, "also delete the vault of your own control station")
	gate = program.AddGate(cmd, cobracli.Gates{Question: true, Change: true})
	return cmd
}

func uninstall(c *cobra.Command, program *cobracli.Program, gate *cobracli.Gate, i Install, deleteVault bool) error {
	var r removal
	look := func() (_ string, err error) {
		if r, err = planRemoval(i, deleteVault); err != nil {
			return "", uninstallFailure(err)
		}
		if r.deleteVault && program.Agent() {
			return "", &cli.Failure{Code: output.CodePermission, Message: "the control station of a person is not for an agent",
				NextStep: "Ask the person who owns this computer to delete the vault."}
		}
		return r.text(), nil
	}
	apply := func() error {
		if err := r.apply(); err != nil {
			return uninstallFailure(err)
		}
		return r.emit(c, program)
	}
	yes := clitext.ConsentOf(program, gate)
	if !yes.Given() {
		return yes.ChangeText(c.ErrOrStderr(), func() string { return r.question() }, look, apply)
	}
	text, err := look()
	if err != nil {
		return err
	}
	_, _ = fmt.Fprint(c.ErrOrStderr(), text)
	return gate.Run(cobracli.Request{Question: removeQuestion, Changes: true}, func() error {
		if !r.deleteVault {
			return apply()
		}
		question := "Delete the vault of your own control station in " + r.vault + " as well? This cannot be undone."
		return gate.Run(cobracli.Request{Question: question, Changes: true}, apply)
	})
}

const removeQuestion = "Remove qhost from this user account?"

// question is the one question to a person who did not give --confirm.
func (r removal) question() string {
	if r.deleteVault {
		return "Remove qhost from this user account and delete the vault of your own control station in " + r.vault + "? This cannot be undone."
	}
	return removeQuestion
}

func uninstallFailure(err error) error {
	return &cli.Failure{Code: output.CodeRuntime, Message: "uninstall: " + err.Error(), Cause: err,
		NextStep: "Fix the cause named in the message, then run the command again."}
}

func planRemoval(i Install, deleteVault bool) (removal, error) {
	r := removal{install: i, profiles: map[string]string{}}
	home, err := os.UserHomeDir()
	if err != nil {
		return r, err
	}
	for _, p := range profiles {
		file := filepath.Join(home, p)
		body, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return r, err
		}
		if rest, found := withoutPathLine(string(body), home, filepath.Dir(i.Program())); found {
			r.profiles[file] = rest
		}
	}
	dir, err := ownstation.DefaultDir()
	if err != nil {
		return r, err
	}
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return r, nil
	case err != nil:
		return r, err
	case deleteVault && !info.IsDir():
		return r, fmt.Errorf("%s is not a folder; delete the vault where it really lies", dir)
	}
	r.vault, r.deleteVault = dir, deleteVault
	return r, nil
}

// withoutPathLine drops the marker of the installer and the PATH line after it that names bin, with the empty line the
// installer put before them.
func withoutPathLine(body, home, bin string) (string, bool) {
	lines := strings.SplitAfter(body, "\n")
	found := false
	for n := 0; n+1 < len(lines); n++ {
		if strings.TrimRight(lines[n], "\n") != pathMarker {
			continue
		}
		dir, ok := strings.CutPrefix(strings.TrimRight(lines[n+1], "\n"), `export PATH="`)
		dir, tail := strings.CutSuffix(dir, `:$PATH"`)
		if !ok || !tail {
			continue
		}
		if rest, under := strings.CutPrefix(dir, "$HOME/"); under {
			dir = filepath.Join(home, rest)
		}
		if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != bin {
			continue
		}
		from := n
		if from > 0 && lines[from-1] == "\n" {
			from--
		}
		lines = slices.Delete(lines, from, n+2)
		n, found = from-1, true
	}
	return strings.Join(lines, ""), found
}

// pages are the installed manpages of qhost.
func (r removal) pages() []string {
	entries, _ := os.ReadDir(r.install.manDir())
	var out []string
	for _, e := range entries {
		if pagePattern.MatchString(e.Name()) {
			out = append(out, filepath.Join(r.install.manDir(), e.Name()))
		}
	}
	return out
}

func (r removal) text() string {
	var b strings.Builder
	b.WriteString("qhost is removed from this user account:\n  " + r.install.Program() + "\n")
	fmt.Fprintf(&b, "  %d manpages in %s\n  %s\n", len(r.pages()), r.install.manDir(), r.install.docDir())
	for _, file := range slices.Sorted(maps.Keys(r.profiles)) {
		b.WriteString("  the PATH line in " + file + "\n")
	}
	switch {
	case r.deleteVault:
		b.WriteString("The vault of your own control station in " + r.vault + " is deleted as well.\n")
	case r.vault != "":
		b.WriteString("The vault of your own control station stays in " + r.vault + ". --delete-vault deletes it too.\n")
	}
	return b.String()
}

// apply makes the changes. The program and then the documents go last: as long as both are there, the command can be
// run again.
func (r removal) apply() error {
	if r.deleteVault {
		if err := os.RemoveAll(r.vault); err != nil {
			return err
		}
	}
	for file, rest := range r.profiles {
		// A profile may be a link into a folder of dotfiles, which stays one.
		target, err := filepath.EvalSymlinks(file)
		if err != nil {
			return err
		}
		info, err := os.Stat(target)
		if err != nil {
			return err
		}
		if err := writeFile(target, []byte(rest), info.Mode().Perm()); err != nil {
			return err
		}
	}
	for _, file := range append(r.pages(), r.install.Program()) {
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	return os.RemoveAll(r.install.docDir())
}

func (r removal) emit(c *cobra.Command, program *cobracli.Program) error {
	return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
		{Name: "uninstalled", Value: true},
		{Name: "vault", Value: r.vault},
		{Name: "vault_deleted", Value: r.deleteVault},
	}})
}
