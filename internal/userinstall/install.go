// Package userinstall holds what a qhost installed for one user does with its own installation: it updates itself
// from a signed release and removes itself, without root and without a service. The installation is the layout of the
// installer of the kit: <prefix>/bin/qhost, <prefix>/share/man/man1 and <prefix>/share/doc/qhost. It builds for every
// system.
package userinstall

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/release"
)

const (
	// ReleaseAPI is the GitHub API base of the public repository the releases come from.
	ReleaseAPI = "https://api.github.com/repos/castrowithcee/qatlas-host"
	// MinimumVersion is the oldest release that can be installed.
	MinimumVersion = "v0.1.0"

	name = "qhost"
)

// Install is an installation for one user.
type Install struct{ Prefix string }

// Program is the path of the installed program.
func (i Install) Program() string { return filepath.Join(i.Prefix, "bin", name) }

func (i Install) manDir() string { return filepath.Join(i.Prefix, "share", "man", "man1") }

func (i Install) docDir() string { return filepath.Join(i.Prefix, "share", "doc", name) }

// At returns the user installation that the program at exe belongs to. The installer always makes the folder of the
// documents, so a program copied elsewhere by hand is not one.
func At(exe string) (Install, bool) {
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil || filepath.Base(exe) != name || filepath.Base(filepath.Dir(exe)) != "bin" {
		return Install{}, false
	}
	i := Install{Prefix: filepath.Dir(filepath.Dir(exe))}
	info, err := os.Lstat(i.docDir())
	return i, err == nil && info.IsDir()
}

// Env is what the commands take from the program that holds them.
type Env struct {
	Version    string
	APIURL     string
	Keys       func() []ssh.PublicKey
	Executable func() (string, error)
}

// Default is the environment of the released program of version.
func Default(version string) Env {
	return Env{Version: version, APIURL: ReleaseAPI, Keys: release.TrustedKeys, Executable: os.Executable}
}

// Commands are the commands 'update' and 'uninstall' of a user installation.
func Commands(program *cobracli.Program, env Env) []*cobra.Command {
	return []*cobra.Command{newUpdateCommand(program, env), newUninstallCommand(program, env)}
}

// installation is the user installation of the running program.
func (e Env) installation() (Install, error) {
	exe, err := e.Executable()
	if err != nil {
		return Install{}, &cli.Failure{Code: output.CodeRuntime, Message: "cannot find the running program: " + err.Error(),
			NextStep: "Run the command again.", Cause: err}
	}
	i, ok := At(exe)
	if !ok {
		return Install{}, &cli.Failure{Code: output.CodeRuntime,
			Message:  "the program " + exe + " is not installed for a user: that is bin/qhost with a folder share/doc/qhost below one prefix",
			NextStep: "Replace or remove it the way it was put there."}
	}
	return i, nil
}
