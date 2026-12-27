package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
)

func TestProfileApplyNamesAPortBeforeItClosesIt(t *testing.T) {
	newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	if err := reg.Register(demoStep(hostchange.ActionFirewallClose, 0)); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, profile.LayerBase.File()), []byte("format: 1\nfirewall: {ports: []}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	oldDir, oldEnv := profileDir, profileEnvOf
	t.Cleanup(func() { profileDir, profileEnvOf = oldDir, oldEnv })
	profileDir = func() string { return root }
	need := profile.FirewallNeed{Differences: []string{profile.FirewallExtra + "8080/tcp"}, Notes: []string{profile.FirewallKept + "22/tcp (SSH)"},
		Steps: []profile.Step{{Action: hostchange.ActionFirewallClose, Args: []string{"8080", "tcp"},
			Port: &profile.PortUse{Reason: "demo\x1b[31mshop", Listening: []string{"demo-web"}, Docker: true}}}}
	profileEnvOf = func() profile.Env {
		return profile.Env{Root: true, Firewall: func(context.Context, profile.SSHWant) (profile.FirewallPlanner, error) {
			return func([]profile.FirewallPort) profile.FirewallNeed { return need }, nil
		}}
	}
	want := []string{`Port 8080 (tcp) closes: reason "demo\x1b[31mshop", listening "demo-web".`, "Docker publishes this port for a container", profile.FirewallKept + "22/tcp (SSH)"}
	for code, args := range map[int][]string{2: {"profile", "apply"}, 0: {"profile", "apply", "--confirm"}} {
		got, _, errOut := run(t, args...)
		if got != code {
			t.Fatalf("%q: code %d, err %q", args, got, errOut)
		}
		for _, w := range want {
			if !strings.Contains(errOut, w) {
				t.Errorf("%q does not say %q: %q", args, w, errOut)
			}
		}
	}
	_, out, _ := run(t, "profile", "compare", "--output", "json")
	if out = strings.Join(strings.Fields(out), ""); !strings.Contains(out, `"port":{"docker":true,"listening":["demo-web"],"reason":"demo\u001b[31mshop"}`) {
		t.Errorf("out %q", out)
	}
	need.Differences, need.Steps = nil, nil
	if _, out, _ = run(t, "profile", "compare", "--output", "json"); !strings.Contains(out, `"status":"fits"`) || !strings.Contains(out, profile.FirewallKept) {
		t.Errorf("a firewall that fits: %q", out)
	}
}

func TestTheComparisonOfTheFirewallGetsTheReportOfTheFirewall(t *testing.T) {
	socket := func(addr, uid string) string {
		return "  1: " + addr + " 00000000:0000 0A 00000000:00000000 00:00000000 00000000 " + uid + " 0 4711\n"
	}
	files := fstest.MapFS{"etc/ufw/ufw.conf": {Data: []byte("ENABLED=yes\n")}, "etc/passwd": {Data: []byte("demo-user:x:1000:1000::/:/bin/sh\n")},
		"proc/net/tcp": {Data: []byte("head\n" + socket("00000000:1F90", "1000") + socket("0100007F:1F91", "1000"))}}
	seen := lookAtFirewall(t.Context(), hostfirewall.Env{FS: files, IsRoot: func() bool { return true }, Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name == "systemctl" && args[len(args)-1] == "ufw" {
			return []byte("active\n"), nil
		}
		return nil, errors.New("exit status 1")
	}})
	if seen.Leads != "ufw" || seen.ContainersOn || !slices.Equal(seen.Listening, []profilehost.Listener{{Port: 8080, Protocol: "tcp", Program: "demo-user"}}) {
		t.Fatalf("%+v", seen)
	}
}
