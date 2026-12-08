// Package selinux keeps the SELinux labels qhost needs where SELinux is active, as on RHEL, Rocky Linux and
// AlmaLinux. A Rule is a permanent file-context rule as 'semanage fcontext' sets it, together with the tree whose
// labels 'restorecon' brings to it. Where SELinux is not active only its mode is read and nothing runs. Every host
// path is read below Root, so tests fake the host; no test needs SELinux.
package selinux

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
)

// Mode is the state of SELinux on the host.
type Mode string

const (
	Disabled   Mode = "disabled"
	Permissive Mode = "permissive"
	Enforcing  Mode = "enforcing"
)

// Active reports whether labels count: enforcing denies what the policy does not allow, permissive only logs it.
func (m Mode) Active() bool { return m == Permissive || m == Enforcing }

const (
	// enforceFile exists only while SELinux runs; it holds 1 for enforcing and 0 for permissive.
	enforceFile = "/sys/fs/selinux/enforce"
	configFile  = "/etc/selinux/config"
	labelAttr   = "security.selinux"
	// defaultPolicy is the policy of RHEL and its rebuilds when the configuration names none.
	defaultPolicy = "targeted"
	maxLabel      = 64 << 10
)

var policyName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Host is the host the rules apply to. The zero value is the real one; tests set Root, Run and Label.
type Host struct {
	// Root is prepended to every host path; empty in production.
	Root string
	// Run starts a program with an argument list and no shell; nil starts the real one. Only the exit status counts.
	Run func(ctx context.Context, name string, args ...string) error
	// Label returns the SELinux context of the path below Root without following a link, empty for none; nil reads
	// the extended attribute.
	Label func(path string) (string, error)
}

func (h Host) path(p string) string {
	if h.Root == "" {
		return p
	}
	return filepath.Join(h.Root, filepath.FromSlash(p))
}

// hostPath turns a path below Root back into the path on the host.
func (h Host) hostPath(p string) string {
	if h.Root == "" {
		return p
	}
	rel, err := filepath.Rel(h.Root, p)
	if err != nil {
		return p
	}
	return "/" + filepath.ToSlash(rel)
}

func (h Host) run(ctx context.Context, name string, args ...string) error {
	if h.Run != nil {
		return h.Run(ctx, name, args...)
	}
	return exec.CommandContext(ctx, name, args...).Run()
}

func (h Host) label(p string) (string, error) {
	if h.Label != nil {
		return h.Label(p)
	}
	return readLabel(p)
}

// Mode reads whether SELinux runs and in which mode.
func (h Host) Mode() (Mode, error) {
	data, err := os.ReadFile(h.path(enforceFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Disabled, nil
	case err != nil:
		return "", err
	}
	switch strings.TrimSpace(string(data)) {
	case "1":
		return Enforcing, nil
	case "0":
		return Permissive, nil
	}
	return "", fmt.Errorf("%s holds neither 0 nor 1", enforceFile)
}

// policy is the name of the loaded policy, as /etc/selinux/config names it.
func (h Host) policy() (string, error) {
	data, err := os.ReadFile(h.path(configFile))
	if errors.Is(err, fs.ErrNotExist) {
		return defaultPolicy, nil
	} else if err != nil {
		return "", err
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "SELINUXTYPE=")
		if !ok {
			continue
		}
		if v = strings.Trim(strings.TrimSpace(v), `"'`); !policyName.MatchString(v) {
			return "", fmt.Errorf("%s names the policy %q, which is no plain name", configFile, v)
		}
		return v, nil
	}
	return defaultPolicy, sc.Err()
}

// localTypes returns the type of every local file-context rule by its pattern, as semanage writes them to
// file_contexts.local of the policy; that file is readable without root.
func (h Host) localTypes() (map[string]string, error) {
	policy, err := h.policy()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(h.path("/etc/selinux/" + policy + "/contexts/files/file_contexts.local"))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	} else if err != nil {
		return nil, err
	}
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		out[f[0]] = contextType(f[len(f)-1])
	}
	return out, sc.Err()
}

// contextType is the type of a context user:role:type:level; empty for none, such as <<none>>.
func contextType(c string) string {
	parts := strings.SplitN(c, ":", 4)
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

func readLabel(p string) (string, error) {
	for size := 256; size <= maxLabel; size *= 4 {
		buf := make([]byte, size)
		n, err := unix.Lgetxattr(p, labelAttr, buf)
		switch {
		case errors.Is(err, unix.ERANGE):
			continue
		case errors.Is(err, unix.ENODATA):
			return "", nil
		case err != nil:
			return "", &fs.PathError{Op: "lgetxattr", Path: p, Err: err}
		}
		return string(bytes.TrimRight(buf[:n], "\x00")), nil
	}
	return "", fmt.Errorf("the label of %s is longer than %d bytes", p, maxLabel)
}
