package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// deviceExec stands in for the step of the devices: the demo command prints the configuration that it was given.
type deviceExec struct {
	calls []string
	conf  string
}

func (e *deviceExec) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	e.calls = append(e.calls, strings.Join(c.Argv, " "))
	if c.Argv[0] == "demo-device" {
		return []byte(e.conf), nil
	}
	return nil, nil
}

// useDeviceFixture runs as root on an invented hub with a demo of the device action whose output is a configuration
// with an invented private key made at run time.
func useDeviceFixture(t *testing.T) *deviceExec {
	t.Helper()
	useVPNFixture(t, true, hubState())
	e := &deviceExec{conf: "[Interface]\nAddress = 10.99.0.4/24\nPrivateKey = " + vpnDemoKey("p") + "\n\n[Peer]\nPublicKey = " + vpnDemoKey("h") +
		"\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.99.0.0/24\nPersistentKeepalive = 25\n"}
	reg := hostchange.NewRegistry()
	for _, d := range []hostchange.Definition{
		{ID: hostchange.ActionVPNDeviceAdd, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo device " + strings.Join(args, " ") + ".", NotReversible: "demo", Live: true,
				Commands: []hostchange.Command{{Argv: append([]string{"demo-device"}, args...)}}}, nil
		}},
		{ID: hostchange.ActionVPNMemberRemove, Plan: func(args []string, _ []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo remove.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: append([]string{"demo-remove"}, args...)}}}, nil
		}},
	} {
		if err := reg.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	changeEnv.registry, changeEnv.exec = func() *hostchange.Registry { return reg }, e
	old := deviceFileOwner
	t.Cleanup(func() { deviceFileOwner = old })
	deviceFileOwner = func() (int, int) { return os.Getuid(), os.Getgid() }
	return e
}

func TestVPNDevicesAddShowsTheConfigurationOnceAsAQRCode(t *testing.T) {
	e := useDeviceFixture(t)
	if code, _, errOut := run(t, "vpn", "devices", "add", "phone"); code != 2 || !strings.Contains(errOut, "demo-device phone vpn") || len(e.calls) != 0 {
		t.Fatalf("preview: %d %q", code, errOut)
	}
	code, out, errOut := run(t, "vpn", "devices", "add", "phone", "--internet", "--dns", "192.0.2.53", "--confirm")
	if code != 0 || e.calls[0] != "demo-device phone internet 192.0.2.53" || !strings.Contains(out, "▀") || !strings.HasSuffix(out, "\n"+e.conf) {
		t.Fatalf("code %d, ran %v, out:\n%s", code, e.calls, out)
	}
	if !strings.Contains(errOut, "only time") || strings.Contains(errOut, vpnDemoKey("p")) {
		t.Errorf("stderr %q", errOut)
	}
	code, out, _ = run(t, "vpn", "devices", "add", "phone", "--confirm", "--output", "json")
	if m := decode(t, out); code != 0 || m["config"] != e.conf || m["device"] != "phone" {
		t.Fatalf("json: %d %s", code, out)
	}
	if code, _, errOut := run(t, "vpn", "devices", "add", "phone", "--confirm", "--agent"); code == 0 || !strings.Contains(errOut, "not to an agent") {
		t.Errorf("agent: %d %q", code, errOut)
	}
}

func TestVPNDevicesAddWritesANewFileOfTheAdmin(t *testing.T) {
	e := useDeviceFixture(t)
	path := filepath.Join(t.TempDir(), "phone.conf")
	code, _, errOut := run(t, "vpn", "devices", "add", "phone", "--file", path, "--confirm")
	if code != 0 || !strings.Contains(errOut, "Delete "+path) {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	fi, err := os.Stat(path)
	if b, _ := os.ReadFile(path); err != nil || fi.Mode().Perm() != 0o600 || string(b) != e.conf {
		t.Fatalf("file %v %v %q", fi, err, b)
	}
	calls := len(e.calls)
	if code, _, errOut := run(t, "vpn", "devices", "add", "tablet", "--file", path, "--confirm"); code == 0 || !strings.Contains(errOut, "exists already") || len(e.calls) != calls {
		t.Errorf("over an existing file: %d %q", code, errOut)
	}
	if b, _ := os.ReadFile(path); string(b) != e.conf {
		t.Error("the file changed")
	}
}

func TestVPNDevicesAddWithTheKeyOfTheApp(t *testing.T) {
	e := useDeviceFixture(t)
	e.conf = strings.Replace(e.conf, "PrivateKey = "+vpnDemoKey("p"), "# PrivateKey: the app of this device made its own private key", 1)
	code, out, _ := run(t, "vpn", "devices", "add", "tablet", "--key", vpnDemoKey("t"), "--confirm")
	if code != 0 || e.calls[0] != "demo-device tablet vpn "+vpnDemoKey("t") || strings.Contains(out, "▀") || !strings.HasSuffix(out, "\n"+e.conf) {
		t.Fatalf("code %d, ran %v, out:\n%s", code, e.calls, out)
	}
	for _, bad := range []string{"nokey", vpnDemoKey("t")[:43], vpnDemoKey("t") + "\n[Peer]"} {
		if code, _, errOut := run(t, "vpn", "devices", "add", "tablet", "--key", bad, "--confirm"); code == 0 || !strings.Contains(errOut, "not a public WireGuard key") {
			t.Errorf("key %q: %d %q", bad, code, errOut)
		}
	}
	if code, _, _ := run(t, "vpn", "devices", "add", "Tablet 1", "--confirm"); code == 0 || len(e.calls) != 1 {
		t.Errorf("a bad name ran: %v", e.calls)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--internet"}, "needs --dns"}, {[]string{"--dns", "192.0.2.53"}, "belongs to --internet"},
		{[]string{"--internet", "--dns", "dns.example.org"}, "not the IP address of a DNS server"},
	} {
		args := append([]string{"vpn", "devices", "add", "tablet", "--confirm"}, c.args...)
		if code, _, errOut := run(t, args...); code == 0 || !strings.Contains(errOut, c.want) || len(e.calls) != 1 {
			t.Errorf("%v: %d %q", c.args, code, errOut)
		}
	}
}

func TestVPNDevicesRemoveRunsTheRemovalOfAMember(t *testing.T) {
	e := useDeviceFixture(t)
	if code, _, _ := run(t, "vpn", "devices", "remove", "phone", "--confirm"); code != 0 || strings.Join(e.calls, ",") != "demo-remove phone" {
		t.Fatalf("code %d, ran %v", code, e.calls)
	}
}
