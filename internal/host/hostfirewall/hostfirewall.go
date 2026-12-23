// Package hostfirewall is what the host changes and the firewall report share about the firewall of the host: how
// the host is read (Env), whether ufw or firewalld leads the firewall, the rules of ufw with their comments, the ports
// of firewalld (firewalld.go), the list of open ports that the deploy instances read and the block of the firewall for
// containers. It only reads and builds text; the host change actions of hostchange change the firewall.
// Everything it reads from the system goes through Env, so tests run from test data.
package hostfirewall

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Env is everything the firewall is read from.
type Env struct {
	// FS is the root file system; paths carry no leading slash.
	FS fs.FS
	// Run runs a program and returns its standard output. A program that fails may still return its output
	// together with the error.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// IsRoot reports whether the process has root. Nil means no.
	IsRoot func() bool
}

// SystemEnv reads the real host.
func SystemEnv() Env {
	return Env{FS: os.DirFS("/"), Run: runSystem, IsRoot: func() bool { return os.Geteuid() == 0 }}
}

func runSystem(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	return cmd.Output()
}

// Root reports whether the process has root.
func (e Env) Root() bool { return e.IsRoot != nil && e.IsRoot() }

// PleskLeads reports whether the firewall module of Plesk leads the firewall, whatever it sets up.
func PleskLeads(fsys fs.FS) bool {
	if !exists(fsys, "usr/local/psa") {
		return false
	}
	return exists(fsys, "opt/psa/var/modules/firewall") || exists(fsys, "usr/local/psa/var/modules/firewall")
}

func exists(fsys fs.FS, name string) bool {
	_, err := fs.Stat(fsys, name)
	return err == nil
}

// UFWEnabled reads /etc/ufw/ufw.conf, which anyone can read, and falls back on the service. "ufw enable" loads the
// rules without starting the unit, so ufw is on too while its unit is enabled and has not run since the boot.
func UFWEnabled(ctx context.Context, env Env) bool {
	if data, err := fs.ReadFile(env.FS, "etc/ufw/ufw.conf"); err == nil {
		sc := bufio.NewScanner(bytes.NewReader(data))
		for sc.Scan() {
			if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok && k == "ENABLED" {
				return strings.EqualFold(strings.Trim(v, `"' `), "yes") &&
					(ServiceActive(ctx, env, "ufw") || waitsForFirstStart(ctx, env, "ufw"))
			}
		}
	}
	return ServiceActive(ctx, env, "ufw")
}

// ServiceActive asks systemd, which tells the state of a unit to anyone.
func ServiceActive(ctx context.Context, env Env, unit string) bool {
	if env.Run == nil {
		return false
	}
	out, _ := env.Run(ctx, "systemctl", "is-active", unit)
	return strings.TrimSpace(string(out)) == "active"
}

// waitsForFirstStart reports a unit that starts at boot and has not run since the last one. A unit that was stopped or
// failed has a time at which it became inactive.
func waitsForFirstStart(ctx context.Context, env Env, unit string) bool {
	if env.Run == nil {
		return false
	}
	out, err := env.Run(ctx, "systemctl", "show", "--property=ActiveState,UnitFileState,InactiveEnterTimestampMonotonic", unit)
	if err != nil {
		return false
	}
	lines := strings.Fields(string(out))
	return slices.Contains(lines, "ActiveState=inactive") && slices.Contains(lines, "UnitFileState=enabled") &&
		slices.Contains(lines, "InactiveEnterTimestampMonotonic=0")
}
