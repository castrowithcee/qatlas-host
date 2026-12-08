package recipes

import (
	"strings"
	"testing"
)

func fail2banFiles(t *testing.T, backend string, values map[string]string) string {
	t.Helper()
	reg, err := NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := reg.Get(Fail2banRecipeName)
	if !ok {
		t.Fatal("the fail2ban recipe is not registered")
	}
	checked, err := rec.Check(values)
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files(backend, checked)
	if err != nil || len(files) != 1 || files[0].Path != "/etc/fail2ban/jail.d/qhost.local" {
		t.Fatalf("%v %v", files, err)
	}
	return string(files[0].Content)
}

// The template does not depend on the system: apt (Debian 12, Ubuntu) and dnf (RHEL family) get the same file.
func TestFail2banRendersTheSameFileOnEverySystem(t *testing.T) {
	want := "[sshd]\nenabled = true\nbanaction = nftables-multiport\nbackend = systemd\n" +
		"bantime = 10m\nfindtime = 10m\nmaxretry = 5\nignoreip = 127.0.0.1/8 ::1\n"
	for _, backend := range []string{"apt", "dnf"} {
		if got := fail2banFiles(t, backend, nil); !strings.HasSuffix(got, want) {
			t.Errorf("%s: %q", backend, got)
		}
	}
}

func TestFail2banRendersTheSettings(t *testing.T) {
	got := fail2banFiles(t, "apt", map[string]string{
		"sshd": "off", "bantime": "1d", "findtime": "300", "maxretry": "3", "ignoreip": "192.0.2.10, 198.51.100.0/24 2001:db8::/32",
	})
	for _, want := range []string{"enabled = false\n", "bantime = 1d\n", "findtime = 300\n", "maxretry = 3\n",
		"ignoreip = 127.0.0.1/8 ::1 192.0.2.10, 198.51.100.0/24 2001:db8::/32\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestFail2banInstallsItsPackagesAndService(t *testing.T) {
	rec := Fail2ban()
	if got := strings.Join(rec.Packages(), " "); got != "fail2ban python3-systemd nftables" {
		t.Fatal(got)
	}
	if got := strings.Join(rec.Units(), " "); got != "fail2ban.service" {
		t.Fatal(got)
	}
}

func TestFail2banRefusesValuesThatCouldInjectOptions(t *testing.T) {
	rec := Fail2ban()
	for key, bad := range map[string][]string{
		"bantime":  {"10m\nbanaction = x", "-1", "0", "10 m", "10x", "1d2h", "", "9999999999", "10m;", "abc"},
		"findtime": {"10m\n[sshd]", "-5", "m", "1.5h"},
		"maxretry": {"0", "-1", "5\nenabled = false", "five", "10000", "1e3"},
		"ignoreip": {"192.0.2.1\nignoreip = ", "example.com", "192.0.2.0/33", "fe80::1%eth0", "192.0.2.1;x", "192.0.2.1 # c",
			"192.0.2.256", "/24", ",", "192.0.2.1\tx", strings.Repeat("192.0.2.1 ", 65)},
		"sshd": {"true", "on\nx", "ON"},
	} {
		for _, v := range bad {
			if v == "" {
				continue // an empty value means the default
			}
			if _, err := rec.Check(map[string]string{key: v}); err == nil {
				t.Errorf("%s=%q was accepted", key, v)
			}
		}
	}
	for key, good := range map[string][]string{
		"bantime": {"10m", "3600", "1w", "30s"}, "findtime": {"1h"}, "maxretry": {"1", "9999"},
		"ignoreip": {"192.0.2.1", "192.0.2.0/24", "2001:db8::1", "2001:db8::/32", "192.0.2.1,198.51.100.7 2001:db8::/48"},
	} {
		for _, v := range good {
			if _, err := rec.Check(map[string]string{key: v}); err != nil {
				t.Errorf("%s=%q: %v", key, v, err)
			}
		}
	}
}
