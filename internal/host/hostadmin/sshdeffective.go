package hostadmin

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

// SSHEffective is the part of the SSH server configuration that decides how one may log in, as 'sshd -T' reports it.
// A value the output does not name stays empty.
type SSHEffective struct {
	PasswordAuthentication       string
	KbdInteractiveAuthentication string
	PermitRootLogin              string
	PubkeyAuthentication         string
	// Ports are the ports the server listens on, one line "port N" each.
	Ports []int
}

// Hardened reports whether only keys log in and root does not.
func (e SSHEffective) Hardened() bool {
	return e.PasswordAuthentication == "no" && e.KbdInteractiveAuthentication == "no" &&
		e.PermitRootLogin == "no" && e.PubkeyAuthentication == "yes"
}

// PortChanged reports whether SSH listens elsewhere than on port 22 alone, as after a change of its port.
func (e SSHEffective) PortChanged() bool {
	return len(e.Ports) > 0 && !(len(e.Ports) == 1 && e.Ports[0] == 22)
}

// ParseSSHEffective reads the output of 'sshd -T'; sshd prints each setting once, in lower case.
func ParseSSHEffective(out []byte) SSHEffective {
	var e SSHEffective
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		key, value, _ := strings.Cut(sc.Text(), " ")
		switch key {
		case "passwordauthentication":
			e.PasswordAuthentication = value
		case "kbdinteractiveauthentication":
			e.KbdInteractiveAuthentication = value
		case "permitrootlogin":
			e.PermitRootLogin = value
		case "pubkeyauthentication":
			e.PubkeyAuthentication = value
		case "port":
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
				e.Ports = append(e.Ports, n)
			}
		}
	}
	return e
}

// ReadSSHEffective runs 'sshd -T', which needs root, and returns the settings.
func ReadSSHEffective(ctx context.Context) (SSHEffective, error) {
	path, err := exec.LookPath("sshd")
	if err != nil {
		path = "/usr/sbin/sshd"
	}
	out, err := exec.CommandContext(ctx, path, "-T").Output()
	if err != nil {
		return SSHEffective{}, errors.New("the SSH server configuration cannot be read with 'sshd -T'")
	}
	return ParseSSHEffective(out), nil
}
