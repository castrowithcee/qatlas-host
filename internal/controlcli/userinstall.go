package controlcli

import (
	"slices"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/userinstall"
)

// addUserCommands adds 'update' and 'uninstall', which this program has for its installation of one user, and returns
// the commands of a host that it lacks.
func addUserCommands(root *cobra.Command, program *cobracli.Program, version string) []string {
	added := userinstall.Commands(program, userinstall.Default(version))
	root.AddCommand(added...)
	return slices.DeleteFunc(slices.Clone(HostCommands), func(name string) bool {
		return slices.ContainsFunc(added, func(c *cobra.Command) bool { return c.Name() == name })
	})
}
