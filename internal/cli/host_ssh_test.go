package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func TestHostSSHShowsTheEffectiveValues(t *testing.T) {
	useHostFixture(t, 0)
	old := sshEffective
	t.Cleanup(func() { sshEffective = old })
	sshEffective = func(context.Context) (hostadmin.SSHEffective, error) {
		return hostadmin.SSHEffective{PasswordAuthentication: "no", KbdInteractiveAuthentication: "no",
			PermitRootLogin: "no", PubkeyAuthentication: "yes"}, nil
	}
	code, out, errOut := run(t, "host", "ssh", "--output", "json")
	if code != 0 || errOut != "" || !strings.Contains(out, `"hardened":true`) && !strings.Contains(out, `"hardened": true`) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestHostSSHNeedsRoot(t *testing.T) {
	useHostFixture(t, 1000)
	if code, _, errOut := run(t, "host", "ssh"); code == 0 || !strings.Contains(errOut, "must run as root") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}
