package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-host/internal/userinstall"
)

// userInstallation reports whether the running program is installed for a user and is not the program of a host.
// In doubt it is not: the program at the system path or below a system prefix is that of a host, and so is one
// outside the home folder where the unit of the host service exists.
func userInstallation() bool {
	if selfUpdate.executable == nil { // a test host without a program
		return false
	}
	exe, err := selfUpdate.executable()
	if err != nil {
		return false
	}
	i, ok := userinstall.At(exe)
	paths := sysservice.InstallPaths(programName)
	if !ok || i.Program() == filepath.Join("/", selfUpdate.root, paths.Program) || i.Prefix == "/usr" || i.Prefix == "/usr/local" {
		return false
	}
	if _, err := os.Lstat(filepath.Join("/", selfUpdate.root, paths.Unit)); errors.Is(err, fs.ErrNotExist) {
		return true
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	home, err = filepath.EvalSymlinks(home)
	return err == nil && home != "/" && strings.HasPrefix(i.Prefix, home+string(filepath.Separator))
}

// useUserInstallation replaces 'update' and 'uninstall' of a host by those of a user installation, if the program is one.
func useUserInstallation(program *cobracli.Program, root *cobra.Command) {
	if !userInstallation() {
		return
	}
	for _, c := range root.Commands() {
		if c.Name() == "update" || c.Name() == "uninstall" {
			root.RemoveCommand(c)
		}
	}
	root.AddCommand(userinstall.Commands(program, userinstall.Env{Version: version, APIURL: selfUpdate.apiURL,
		Keys: selfUpdate.keys, Executable: selfUpdate.executable})...)
}
