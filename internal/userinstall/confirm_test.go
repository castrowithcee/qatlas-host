package userinstall

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/clitext/asktest"
)

func TestMain(m *testing.M) {
	asktest.Nobody()
	os.Exit(m.Run())
}

func TestEveryCommandWithConfirmAsksAtATerminal(t *testing.T) {
	root := &cobra.Command{Use: "qhost"}
	program, err := cobracli.New(root, cobracli.Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	root.AddCommand(Commands(program, Env{})...)
	want := map[string]string{"update": "new program", "uninstall": "no program"}
	if paths := asktest.Paths(root); !slices.Equal(paths, []string{"uninstall", "update"}) {
		t.Fatalf("give every command with --confirm a case here: %q", paths)
	}
	for command, effect := range want {
		t.Run(command, func(t *testing.T) {
			_, i := installed(t)
			signer := releasetest.NewSigner(t)
			env := envFor(i, fakeReleases(t, signer, "v1.1.0", false), signer)
			asktest.Check(t, func() (int, string) {
				code, _, stderr := run(t, env, command)
				return code, stderr
			}, func() string {
				switch body, err := os.ReadFile(i.Program()); {
				case err != nil:
					return "no program"
				case string(body) == newProgram:
					return "new program"
				}
				return ""
			}, effect)
		})
	}
}

// The release that is installed is the one of the question, and never over a program that another update put there.
func TestAnUpdateAfterAYesInstallsOnlyWhatWasShown(t *testing.T) {
	_, i := installed(t)
	signer := releasetest.NewSigner(t)
	env := envFor(i, fakeReleases(t, signer, "v1.1.0", false), signer)
	asked := asktest.Answers(t, map[int]func(){0: func() {
		if err := os.Remove(i.Program()); err != nil {
			t.Fatal(err)
		}
		write(t, i.Program(), "newer program")
	}}, true)
	code, stdout, stderr := run(t, env, "update")
	if code == 0 || stdout != "" || len(*asked) != 1 || !strings.Contains((*asked)[0], "from v1.0.0 to v1.1.0") || !strings.Contains(stderr, "is updated to v1.1.0") ||
		!strings.Contains(stderr, "changed while you were asked") || read(t, i.Program()) != "newer program" {
		t.Fatalf("code %d, stdout %q, stderr %q, asked %q, program %q", code, stdout, stderr, *asked, read(t, i.Program()))
	}
}

func TestUninstallAsksOnceAlsoForTheVaultAndAgainWhenItChanged(t *testing.T) {
	home, i := installed(t)
	vault := filepath.Join(home, ".qatlas", "qhost", "control")
	profile := filepath.Join(home, ".profile")
	path := "\n" + pathMarker + "\nexport PATH=\"$HOME/.local/bin:$PATH\"\n"
	env := envFor(i, "", releasetest.NewSigner(t))

	// The vault and the PATH line are made while the question is open.
	made := map[int]func(){0: func() {
		write(t, filepath.Join(vault, "document"), "kept")
		write(t, profile, "a=1\n"+path)
	}}
	asked := asktest.Answers(t, made, true)
	code, _, stderr := run(t, env, "uninstall", "--delete-vault")
	if code != 2 || len(*asked) != 2 || (*asked)[0] != removeQuestion || !strings.Contains((*asked)[1], "delete the vault of your own control station in "+vault) ||
		!strings.Contains(stderr, "It is now:") || read(t, i.Program()) != "old program" || read(t, filepath.Join(vault, "document")) != "kept" {
		t.Fatalf("no to the change: code %d, asked %q, stderr %q", code, *asked, stderr)
	}
	// What changes a login profile without changing the plan is kept.
	asked = asktest.Answers(t, map[int]func(){0: func() { write(t, profile, "a=1\nb=2\n"+path) }}, true)
	if code, _, stderr := run(t, env, "uninstall", "--delete-vault"); code != 0 || len(*asked) != 1 || read(t, profile) != "a=1\nb=2\n" {
		t.Fatalf("yes: code %d, asked %q, stderr %q, profile %q", code, *asked, stderr, read(t, profile))
	}
	for _, gone := range []string{vault, i.Program()} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", gone, err)
		}
	}
}
