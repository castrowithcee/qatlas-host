package cli

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

// useFirewallEnv replaces the host the firewall is read from with a host with ufw, sshd on 22 and one container
// that publishes 8080. root says whether the rules can be read.
func useFirewallEnv(t *testing.T, root bool) {
	t.Helper()
	oldEnv, oldContainers := firewallEnv, firewallContainers
	t.Cleanup(func() { firewallEnv, firewallContainers = oldEnv, oldContainers })
	files := fstest.MapFS{
		"proc/net/tcp": {Data: []byte("  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
			"   0: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1 1 0000000000000000 100 0 0 10 0\n")},
		"etc/ufw/ufw.conf": {Data: []byte("ENABLED=yes\n")},
		"etc/ufw/user.rules": {Data: []byte("### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in comment=" +
			hex.EncodeToString([]byte("demo remote login")) + "\n")},
		"etc/passwd": {Data: []byte("root:x:0:0::/root:/bin/sh\n")},
	}
	firewallEnv = func() firewall.Env {
		return firewall.Env{FS: files, IsRoot: func() bool { return root },
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				switch strings.Join(append([]string{name}, args...), " ") {
				case "systemctl is-active ufw":
					return []byte("active\n"), nil
				case "ufw status verbose":
					return []byte("Status: active\nDefault: deny (incoming), allow (outgoing), disabled (routed)\n\nTo  Action  From\n--  ------  ----\n22/tcp                     ALLOW IN    Anywhere\n"), nil
				}
				return nil, context.DeadlineExceeded
			}}
	}
	firewallContainers = func(context.Context) ([]firewall.Container, []firewall.Note) {
		return []firewall.Container{{Engine: control.EngineSystem, Name: "demo-web",
			Ports: []control.ContainerPort{{PrivatePort: 80, PublicPort: 8080, Protocol: "tcp", HostIP: "0.0.0.0"}}}}, nil
	}
}

func TestHostFirewallPrintsTheReportAsJSON(t *testing.T) {
	useHostFixture(t, 0)
	useFirewallEnv(t, true)
	code, out, errOut := run(t, "host", "firewall", "--output", "json")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	var got struct {
		Kind, Control, Rules string
		Ports                []firewall.Port
		NoteItems            []firewall.Note `json:"note_items"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Kind != "ufw" || got.Control != "can-lead" || got.Rules != "read" || len(got.Ports) != 2 {
		t.Fatalf("report %s", out)
	}
	if len(got.NoteItems) != 0 {
		t.Fatalf("note items %v, want none for a ufw host with deploy services", got.NoteItems)
	}
	if p := got.Ports[0]; p.Port != 22 || p.Reach != firewall.ReachOpen || p.Origin != firewall.OriginHost {
		t.Errorf("ssh %+v", p)
	}
	if p := got.Ports[1]; p.Port != 8080 || p.Origin != firewall.OriginContainer || p.Container != "demo-web" {
		t.Errorf("container %+v", p)
	}
}

func TestHostFirewallShowsTheReasonOfAPort(t *testing.T) {
	useHostFixture(t, 0)
	useFirewallEnv(t, true)
	_, out, _ := run(t, "host", "firewall")
	if !strings.Contains(out, "reason: demo remote login") {
		t.Errorf("output lacks the reason:\n%s", out)
	}
	_, out, _ = run(t, "host", "firewall", "--output", "json")
	if !strings.Contains(out, `"reason":"demo remote login"`) {
		t.Errorf("JSON lacks the reason:\n%s", out)
	}
}

func TestHostFirewallWithoutRootSaysTheRulesNeedRoot(t *testing.T) {
	useHostFixture(t, 1000)
	useFirewallEnv(t, false)
	code, out, errOut := run(t, "host", "firewall")
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"sudo qhost host firewall", "22/tcp 0.0.0.0", "container demo-web (system)", "unknown"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestHostFirewallIsForAdministrators(t *testing.T) {
	useHostFixture(t, 1001)
	useFirewallEnv(t, false)
	if code, _, _ := run(t, "host", "firewall"); code == 0 {
		t.Fatal("a plain user read the firewall")
	}
}
