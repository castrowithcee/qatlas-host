package recipes

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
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
	checked[recipe.HostRHELMajor] = "9"
	files, err := rec.Files(backend, checked)
	if backend == "dnf" && len(files) == 5 {
		files = append(files[3:4:4], files[4]) // after the source of EPEL, its key and the own action
	}
	if err != nil || len(files) != 2 || files[0].Path != "/etc/fail2ban/jail.d/qhost.local" || files[1].Path != "/etc/fail2ban/fail2ban.d/qhost.local" {
		t.Fatalf("%v %v", files, err)
	}
	return string(files[1].Content) + string(files[0].Content)
}

// The RHEL family differs in the ban action only: its own one, without grep -P, which SELinux denies fail2ban.
func TestFail2banUsesAnOwnActionOnTheRHELFamilyOnly(t *testing.T) {
	for backend, action := range map[string]string{"apt": "nftables-multiport", "dnf": "qhost-nftables"} {
		want := "[sshd]\nenabled = true\nbanaction = " + action + "\nbackend = systemd\n" +
			"bantime = 10m\nbantime.increment = true\nbantime.factor = 1\nbantime.maxtime = 1w\nfindtime = 10m\nmaxretry = 5\nignoreip = 127.0.0.1/8 ::1\n"
		if got := fail2banFiles(t, backend, nil); !strings.HasSuffix(got, want) || !strings.Contains(got, "\n[Definition]\ndbpurgeage = 2w\n") {
			t.Errorf("%s: %q", backend, got)
		}
	}
	rec := Fail2ban()
	values, err := rec.Check(nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := rec.Files("apt", values)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.Contains(f.Path, "action.d") || strings.Contains(f.Path, "yum") {
			t.Errorf("apt writes %s", f.Path)
		}
	}
}

func TestFail2banRendersTheSettings(t *testing.T) {
	got := fail2banFiles(t, "apt", map[string]string{
		"sshd": "off", "bantime": "1d", "findtime": "300", "maxretry": "3", "ignoreip": "192.0.2.10, 198.51.100.0/24 2001:db8::/32",
		"increment": "off", "factor": "3", "maxtime": "2d", "memory": "30d",
	})
	for _, want := range []string{"enabled = false\n", "bantime = 1d\n", "findtime = 300\n", "maxretry = 3\n",
		"bantime.increment = false\n", "bantime.factor = 3\n", "bantime.maxtime = 2d\n", "dbpurgeage = 30d\n",
		"ignoreip = 127.0.0.1/8 ::1 192.0.2.10, 198.51.100.0/24 2001:db8::/32\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestFail2banInstallsItsPackagesAndService(t *testing.T) {
	rec := Fail2ban()
	// The package fail2ban of EPEL would make firewalld the ban action of every other jail.
	for backend, want := range map[string]string{"apt": "fail2ban python3-systemd nftables", "dnf": "fail2ban-server python3-systemd nftables"} {
		if got := strings.Join(rec.For(backend).Packages(), " "); got != want || !rec.InstallableOn(backend) {
			t.Fatalf("%s: %s", backend, got)
		}
	}
	if got := strings.Join(rec.Units(), " "); got != "fail2ban.service" {
		t.Fatal(got)
	}
}

func TestFail2banRefusesValuesThatCouldInjectOptions(t *testing.T) {
	rec := Fail2ban()
	for key, bad := range map[string][]string{
		"bantime":  {"91d", "13w", "10m\nbanaction = x", "-1", "0", "10 m", "10x", "1d2h", "", "9999999999", "10m;", "abc"},
		"findtime": {"10m\n[sshd]", "-5", "m", "1.5h"},
		"maxretry": {"0", "-1", "5\nenabled = false", "five", "10000", "1e3"},
		"ignoreip": {"192.0.2.1\nignoreip = ", "example.com", "192.0.2.0/33", "fe80::1%eth0", "192.0.2.1;x", "192.0.2.1 # c",
			"192.0.2.256", "/24", ",", "192.0.2.1\tx", strings.Repeat("192.0.2.1 ", 65)},
		"factor": {"0", "11", "1.5", "2\nx", "__import__('os')"}, "maxtime": {"91d", "-1", "999999999w"}, "memory": {"181d", "0"},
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
		"bantime": {"10m", "3600", "1w", "30s"}, "factor": {"1", "10"}, "maxtime": {"1h", "2w"}, "memory": {"1w", "180d"}, "findtime": {"1h"}, "maxretry": {"1", "9999"},
		"ignoreip": {"192.0.2.1", "192.0.2.0/24", "2001:db8::1", "2001:db8::/32", "192.0.2.1,198.51.100.7 2001:db8::/48"},
	} {
		for _, v := range good {
			if _, err := rec.Check(map[string]string{key: v}); err != nil {
				t.Errorf("%s=%q: %v", key, v, err)
			}
		}
	}
}
