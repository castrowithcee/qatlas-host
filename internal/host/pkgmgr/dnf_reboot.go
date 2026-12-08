package pkgmgr

import (
	"context"
	"errors"
	"strings"
)

// exitCoder is what an error of a program that ended with a status offers, for example *exec.ExitError.
type exitCoder interface{ ExitCode() int }

// Reboot asks "dnf needs-restarting -r": status 1 means a restart is needed, 0 that it is not. dnf5 accepts -r
// and ignores it. The command is a plugin (dnf-plugins-core, dnf5-plugins) that a minimal host may lack, and
// both dnf versions then also end with status 1 and say they know no such command. In that case a kernel in
// /boot that is newer than the running one stands for the restart, which misses a restart for a library only.
func (dnf) Reboot(env Env) (Reboot, error) {
	_, err := env.Run(context.Background(), "dnf", "needs-restarting", "-r")
	var ec exitCoder
	switch {
	case err == nil:
		return Reboot{}, nil
	case !errors.As(err, &ec) || ec.ExitCode() != 1 || missingPlugin(err.Error()):
		if kernelNewer(env, sameKernelKind) {
			return Reboot{Required: true, Reason: "kernel"}, nil
		}
		if missingPlugin(err.Error()) {
			return Reboot{}, nil
		}
		return Reboot{}, err
	}
	return Reboot{Required: true, Reason: "file"}, nil
}

// missingPlugin recognizes the answer of dnf4 ("No such command") and dnf5 ("Unknown argument") to a plugin
// that is not installed.
func missingPlugin(msg string) bool {
	return strings.Contains(msg, "No such command") || strings.Contains(msg, "Unknown argument")
}

// sameKernelKind compares the variant after "+" of release names such as "5.14.0-427.el9.x86_64+debug".
func sameKernelKind(a, b string) bool {
	_, ka, _ := strings.Cut(a, "+")
	_, kb, _ := strings.Cut(b, "+")
	return ka == kb
}
