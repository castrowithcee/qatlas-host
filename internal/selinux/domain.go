package selinux

import (
	"bytes"
	"os"
	"slices"
)

// attrCurrent holds the context of the process that reads it.
const attrCurrent = "/proc/self/attr/current"

// KeepDomain is the command that runs name with args in the domain of this process. The policy moves rpm and dnf into a
// domain of their own, which SELinux refuses a process with NoNewPrivileges and logs as a denial; the command then runs
// in the domain of the caller anyway, and naming that domain up front leaves no denial. It returns name and args
// unchanged for other programs, where SELinux is not active and where the context cannot be read.
func (h Host) KeepDomain(name string, args []string) (string, []string) {
	if name != "rpm" && name != "dnf" {
		return name, args
	}
	if active, err := h.Active(); err != nil || !active {
		return name, args
	}
	data, err := os.ReadFile(h.path(attrCurrent))
	context := string(bytes.TrimRight(data, "\x00\n"))
	if err != nil || context == "" {
		return name, args
	}
	return "runcon", slices.Concat([]string{context, name}, args)
}
