package controlcli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
)

// Facts are what the choice between the host service and the own station reads of the machine.
type Facts struct {
	// Euid is the effective user of the process; nil is os.Geteuid.
	Euid func() int
	// HasService says the host service of qhost is installed here: its folder exists.
	HasService func() bool
	// ControlOn says whether the purpose area control is on there. An error that is fs.ErrPermission means the caller may
	// not read the file of the areas.
	ControlOn func() (bool, error)
}

// HostFacts reads the machine with the file of the purpose areas at areaFile, empty for the production one.
func HostFacts(areaFile string) Facts {
	if areaFile == "" {
		areaFile = areas.FilePath
	}
	return Facts{
		HasService: func() bool { _, err := os.Stat(filepath.Dir(areaFile)); return !errors.Is(err, fs.ErrNotExist) },
		ControlOn: func() (bool, error) {
			on, _, err := areas.Enabled(areaFile, areas.Control, func() bool { return false })
			return on, err
		},
	}
}

func (e Env) euid() int {
	if e.Facts.Euid != nil {
		return e.Facts.Euid()
	}
	return os.Geteuid()
}

func (e Env) dir() (string, error) {
	if e.Dir != "" {
		return e.Dir, nil
	}
	return ownstation.DefaultDir()
}

func ownAsRoot() error {
	return &cli.Failure{Code: output.CodePermission, Message: "the control station of a person does not run as root",
		NextStep: "Run the command as your own user, without sudo."}
}

// choose returns who answers the command called name. Root always works with the host service. Without a host service on
// the machine, or where the caller may not use it, the own station of the person answers, and on a host whose service is
// not the control station of the host, once it exists or for the first coupling. Everything else keeps the host service.
func (e Env) choose(c *cobra.Command, name string) (Backend, error) {
	if e.euid() == 0 {
		if e.Service == nil {
			return nil, ownAsRoot()
		}
		return e.Service, nil
	}
	dir, err := e.dir()
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Message: "the home folder is not known: " + err.Error(), NextStep: "Set HOME and run the command again.", Cause: err}
	}
	exists, err := ownstation.Exists(dir)
	if err != nil {
		return nil, &cli.Failure{Code: output.CodeRuntime, Cause: err, Message: "the folder of the own control station cannot be read: " + err.Error(),
			NextStep: "Check " + dir + " and its rights, then run the command again."}
	}
	if !e.ownAnswers(name, exists) {
		if exists {
			fmt.Fprintf(c.ErrOrStderr(), "The control station of the host service answers. Your own control station in %s stays unused.\n", dir)
		}
		return e.Service, nil
	}
	fmt.Fprintf(c.ErrOrStderr(), "Your own control station answers, with its state in %s.\n", dir)
	return &own{env: e, dir: dir}, nil
}

func (e Env) hasService() bool {
	return e.Service != nil && e.Facts.HasService != nil && e.Facts.HasService()
}

// ownAnswers says the own station answers for the command called name.
func (e Env) ownAnswers(name string, exists bool) bool {
	if !e.hasService() {
		return true
	}
	on, err := e.Facts.ControlOn()
	switch {
	case err == nil && on:
		return false
	case errors.Is(err, fs.ErrPermission):
		return true
	case err != nil:
		return false
	}
	return exists || name == "redeem" || name == "device request"
}
