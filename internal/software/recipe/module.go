package recipe

import (
	"fmt"
	"regexp"
	"slices"
)

// KernelModule has the host load a kernel module for a container recipe, now and at every boot through a file below
// modules-load.d, on the releases of the RHEL family it names; elsewhere it does nothing. It serves a release whose
// SELinux policy refuses a confined container to load the module itself. qhost never unloads it: something else may
// use it.
type KernelModule struct {
	Name string
	// RHELMajors are the major versions of RHEL, Rocky Linux and AlmaLinux that need it.
	RHELMajors []string
}

var moduleName = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,55}$`)

// ModulePath is the file that has the host load the module at every boot.
func ModulePath(module string) string { return WriteRoot + "modules-load.d/qhost-" + module + ".conf" }

func (m KernelModule) validate() error {
	if !moduleName.MatchString(m.Name) || len(m.RHELMajors) == 0 {
		return fmt.Errorf("the kernel module %q needs a module name and the releases that need it", m.Name)
	}
	for _, major := range m.RHELMajors {
		if !majorKey.MatchString(major) {
			return fmt.Errorf("%q is not a major version", major)
		}
	}
	return nil
}

func (m KernelModule) files() []string { return []string{ModulePath(m.Name)} }

func (m KernelModule) render(_ Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	if backend != "dnf" || !slices.Contains(m.RHELMajors, values[HostRHELMajor]) {
		return nil, nil
	}
	return []RenderedFile{{ModulePath(m.Name), []byte(Head + m.Name + "\n")}}, nil
}
