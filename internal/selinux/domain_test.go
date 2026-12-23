package selinux

import (
	"slices"
	"testing"
)

func TestKeepDomainNamesTheOwnContextForThePackageTools(t *testing.T) {
	h := Host{Root: t.TempDir()}
	run := func(name string) []string {
		n, args := h.KeepDomain(name, []string{"-q"})
		return append([]string{n}, args...)
	}
	write(t, h.Root, "/proc/self/attr/current", "system_u:system_r:unconfined_service_t:s0\x00")
	if got := run("rpm"); !slices.Equal(got, []string{"rpm", "-q"}) {
		t.Errorf("without SELinux: %v", got)
	}
	write(t, h.Root, "/sys/fs/selinux/enforce", "1")
	for _, name := range []string{"rpm", "dnf"} {
		want := []string{"runcon", "system_u:system_r:unconfined_service_t:s0", name, "-q"}
		if got := run(name); !slices.Equal(got, want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := run("sshd"); !slices.Equal(got, []string{"sshd", "-q"}) {
		t.Errorf("another program: %v", got)
	}
}
