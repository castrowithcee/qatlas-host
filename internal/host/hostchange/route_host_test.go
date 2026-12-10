package hostchange

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// routeUfw plays ufw on an invented host below a temporary root: the commands it receives change user.rules the way ufw
// would, and only those, so no real firewall is touched.
type routeUfw struct {
	root  string
	calls []string
	off   bool
}

func newRouteUfw(t *testing.T, dir string) *routeUfw {
	t.Helper()
	u := &routeUfw{root: filepath.Join(dir, "fw")}
	if err := os.MkdirAll(filepath.Join(u.root, "etc/ufw"), 0o755); err != nil {
		t.Fatal(err)
	}
	u.write(t, "### tuple ### allow tcp 2222 0.0.0.0/0 any 0.0.0.0/0 in comment="+hex.EncodeToString([]byte("demo ssh"))+"\n")
	return u
}

func (u *routeUfw) write(t *testing.T, rules string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(u.root, "etc/ufw/user.rules"), []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (u *routeUfw) rules() string {
	b, _ := os.ReadFile(filepath.Join(u.root, "etc/ufw/user.rules"))
	return string(b)
}

func (u *routeUfw) host() FirewallHost {
	return FirewallHost{Root: u.root, Env: hostfirewall.Env{
		FS:     os.DirFS(u.root),
		IsRoot: func() bool { return true },
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name == "systemctl" && args[1] == "ufw" && !u.off {
				return []byte("active\n"), nil
			}
			return []byte("inactive\n"), errors.New("exit status 3")
		},
	}, SSHPorts: func(context.Context) ([]int, error) { return []int{2222}, nil }}
}

// run reads "ufw [--force delete] allow from <cidr> to any port <p> proto <proto> [comment <c>]".
func (u *routeUfw) run(c Command) error {
	u.calls = append(u.calls, c.Display())
	a := c.Argv[1:]
	del := a[0] == "--force"
	if del {
		a = a[2:]
	}
	if len(a) < 9 || a[0] != "allow" || a[1] != "from" {
		return fmt.Errorf("unexpected ufw call %v", c.Argv)
	}
	prefix := fmt.Sprintf("### tuple ### allow %s %s 0.0.0.0/0 any %s in", a[8], a[6], a[2])
	var keep []string
	for _, l := range strings.Split(u.rules(), "\n") {
		if l != "" && !strings.HasPrefix(l, prefix) {
			keep = append(keep, l)
		}
	}
	if !del {
		line := prefix
		if len(a) == 11 {
			line += " comment=" + hex.EncodeToString([]byte(a[10]))
		}
		keep = append(keep, line)
	}
	return os.WriteFile(filepath.Join(u.root, "etc/ufw/user.rules"), []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

const proxyRule = "### tuple ### allow tcp 3000 0.0.0.0/0 any 10.213.42.0/24 in comment="

func TestRouteToTheHostOpensThePortForTheProxyNetworkOnly(t *testing.T) {
	w := newRouteWorld(t, true)
	SetRouteGateway(routes.ProxyGateway)
	res := w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	want := "ufw allow from 10.213.42.0/24 to any port 3000 proto tcp comment 'reverse proxy route to app.example.org'"
	if len(w.ufw.calls) != 1 || w.ufw.calls[0] != want {
		t.Fatalf("calls %q, want %q", w.ufw.calls, want)
	}
	if !strings.Contains(readRoute(w, appFile), "http://10.213.42.1:3000") {
		t.Errorf("file:\n%s", readRoute(w, appFile))
	}
	if strings.Contains(w.ufw.rules(), "3000 0.0.0.0/0 any 0.0.0.0/0") {
		t.Error("the port was opened for everyone")
	}
	if _, err := os.Stat(w.ufw.root + hostfirewall.PortsFile); err == nil {
		t.Error("the list of ports open for everyone was written")
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.ufw.rules(), "3000") || w.has(appFile) {
		t.Errorf("undo left the rule or the file:\n%s", w.ufw.rules())
	}
}

func TestRouteRemoveClosesThePortWhenTheLastRouteGoes(t *testing.T) {
	w := newRouteWorld(t, true)
	SetRouteGateway(routes.ProxyGateway)
	w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	w.mustApply(ActionRouteAdd, "b.example.org", "internal", "host", "3000")
	if len(w.ufw.calls) != 1 {
		t.Fatalf("a second route to the port opened it again: %q", w.ufw.calls)
	}
	w.mustApply(ActionRouteRemove, appHost)
	if !strings.Contains(w.ufw.rules(), proxyRule) {
		t.Fatal("the rule went while another route used the port")
	}
	res := w.mustApply(ActionRouteRemove, "b.example.org")
	if strings.Contains(w.ufw.rules(), "3000") {
		t.Fatalf("the rule stayed:\n%s", w.ufw.rules())
	}
	if !strings.Contains(w.ufw.rules(), "2222") {
		t.Error("another rule went")
	}
	if _, err := w.runner.Undo(context.Background(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.ufw.rules(), proxyRule) || !w.has("traefik/dynamic/qhost-b.example.org.yml") {
		t.Errorf("undo of the removal did not bring the rule and the route back:\n%s", w.ufw.rules())
	}
}

func TestRouteRemoveLeavesARuleOfAnotherReason(t *testing.T) {
	w := newRouteWorld(t, true)
	SetRouteGateway(routes.ProxyGateway)
	w.ufw.write(t, w.ufw.rules()+proxyRule+hex.EncodeToString([]byte("by hand"))+"\n")
	w.mustApply(ActionRouteAdd, appHost, "internal", "host", "3000")
	w.mustApply(ActionRouteRemove, appHost)
	if len(w.ufw.calls) != 0 || !strings.Contains(w.ufw.rules(), hex.EncodeToString([]byte("by hand"))) {
		t.Errorf("calls %q rules:\n%s", w.ufw.calls, w.ufw.rules())
	}
}

func TestRouteToTheHostRefusesWithoutUfwOrOnAClash(t *testing.T) {
	w := newRouteWorld(t, true)
	SetRouteGateway(routes.ProxyGateway)
	w.ufw.off = true
	if err := w.refused(ActionRouteAdd, appHost, "internal", "host", "3000"); err == nil || !strings.Contains(err.Error(), "ufw is not turned on") {
		t.Fatalf("without ufw: %v", err)
	}
	w.ufw.off = false
	hostAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("10.213.42.77"), Mask: net.CIDRMask(16, 32)}}, nil
	}
	if err := w.refused(ActionRouteAdd, appHost, "internal", "host", "3000"); err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Fatalf("clash: %v", err)
	}
	if w.has(routeListRel) || len(w.ufw.calls) != 0 {
		t.Error("a refused add changed something")
	}
}

func TestProxySubnetClash(t *testing.T) {
	addr := func(ip string, bits int) net.Addr {
		return &net.IPNet{IP: net.ParseIP(ip), Mask: net.CIDRMask(bits, 32)}
	}
	for name, c := range map[string]struct {
		a   net.Addr
		bad bool
	}{
		"the network itself":        {addr("10.213.42.1", 24), false},
		"other network":             {addr("192.0.2.5", 24), false},
		"inside":                    {addr("10.213.42.9", 24), true},
		"wider":                     {addr("10.0.0.5", 8), true},
		"same range, other gateway": {addr("10.213.42.1", 25), true},
	} {
		if err := proxySubnetClash([]net.Addr{c.a}); (err != nil) != c.bad {
			t.Errorf("%s: %v", name, err)
		}
	}
}
