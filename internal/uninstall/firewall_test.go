package uninstall

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

func TestUninstallRemovesTheBlockOfTheFirewallForContainers(t *testing.T) {
	f, _, _ := newHost(t)
	const v4, v6 = "*filter\n:ufw-after-input - [0:0]\nCOMMIT\n", "*filter\n:ufw6-after-input - [0:0]\nCOMMIT\n"
	const user = "### tuple ### allow tcp 8080 0.0.0.0/0 any 0.0.0.0/0 in comment=7075626c697368656420627920446f636b6572\n"
	block := hostfirewall.ContainerBlock([]hostfirewall.UFWRule{{Protocol: "tcp", Low: 8080, High: 8080, Everyone: true}})
	for name, content := range map[string]string{"after.rules": v4 + block + "# demo admin line\n", "after6.rules": v6 + block, "user.rules": user} {
		full := filepath.Join(f.root, "etc/ufw", name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	plan := apply(t, f, false)
	if !plan.ContainerFirewall || !strings.Contains(plan.Sentence(), "the ports opened in ufw stay open") {
		t.Errorf("the sentence must say it: %s", plan.Sentence())
	}
	for name, want := range map[string]string{"after.rules": v4 + "# demo admin line\n", "after6.rules": v6, "user.rules": user} {
		got, err := os.ReadFile(filepath.Join(f.root, "etc/ufw", name))
		if err != nil || string(got) != want {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
		if info, _ := os.Stat(filepath.Join(f.root, "etc/ufw", name)); info.Mode().Perm() != 0o640 {
			t.Errorf("%s: mode %v", name, info.Mode())
		}
	}
	for _, c := range []string{"ufw reload", "iptables -S DOCKER-USER", "iptables -F DOCKER-USER", "ip6tables -F DOCKER-USER"} {
		if !slices.Contains(f.ran, c) {
			t.Errorf("%q did not run: %q", c, f.ran)
		}
	}
}

func TestUninstallWithoutTheBlockLeavesUfwAlone(t *testing.T) {
	f, _, _ := newHost(t)
	full := filepath.Join(f.root, "etc/ufw/after.rules")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("*filter\nCOMMIT\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if plan := apply(t, f, false); plan.ContainerFirewall {
		t.Error("no block, nothing to say")
	}
	for _, c := range f.ran {
		if strings.HasPrefix(c, "ufw") || strings.Contains(c, "DOCKER-USER") {
			t.Errorf("ran %q", c)
		}
	}
}

func TestUninstallRefusesADamagedBlock(t *testing.T) {
	f, _, _ := newHost(t)
	full := filepath.Join(f.root, "etc/ufw/after6.rules")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(hostfirewall.ContainerBlockBegin+"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := f.host().Plan(false, testPages, nil); err == nil {
		t.Fatal("a damaged block must stop the removal before it changes anything")
	}
}

func TestUninstallRemovesTheTableOfTheFirewallForContainers(t *testing.T) {
	f, _, _ := newHost(t)
	plan := apply(t, f, false)
	if !plan.ContainerTable || !strings.Contains(plan.Sentence(), "the ports opened in it stay open") {
		t.Errorf("the sentence must say it: %s", plan.Sentence())
	}
	want := []string{"systemctl disable --now " + hostfirewall.ContainerUnit, "nft list table inet qhost", "nft delete table inet qhost"}
	at := slices.Index(f.ran, want[0])
	if at < 0 || at+len(want) > len(f.ran) || !slices.Equal(f.ran[at:at+len(want)], want) {
		t.Errorf("ran %q, want %q in order", f.ran, want)
	}
	if i := slices.Index(f.ran, "systemctl daemon-reload"); i < at {
		t.Errorf("systemd must read the units again after the unit is gone: %q", f.ran)
	}
	for _, p := range []string{hostfirewall.ContainerUnitPath, hostfirewall.ContainerTableFile} {
		if _, err := os.Stat(filepath.Join(f.root, p)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", p)
		}
	}
}

func TestUninstallWithoutTheTableLeavesNftablesAlone(t *testing.T) {
	f, _, _ := newHost(t)
	for _, p := range []string{hostfirewall.ContainerUnitPath, hostfirewall.ContainerTableFile} {
		if err := os.Remove(filepath.Join(f.root, p)); err != nil {
			t.Fatal(err)
		}
	}
	if plan := apply(t, f, false); plan.ContainerTable || strings.Contains(plan.Sentence(), "firewalld") {
		t.Error("no table, nothing to say")
	}
	for _, c := range f.ran {
		if strings.HasPrefix(c, "nft") || strings.Contains(c, hostfirewall.ContainerUnit) {
			t.Errorf("ran %q", c)
		}
	}
}

func TestUninstallSetsTheFieldOfTheListOfOpenPortsOff(t *testing.T) {
	for name, content := range map[string]string{
		"format 2": string(hostfirewall.PortsFileContent([]hostfirewall.OpenPort{{Port: 8080, Protocol: "tcp", Reason: "demo"}}, true)),
		"format 1": `{"format": 1, "ports": [{"port": 8080, "protocol": "tcp", "reason": "demo"}]}` + "\n",
	} {
		f, _, _ := newHost(t)
		block := hostfirewall.ContainerBlock(nil)
		for _, name := range []string{"after.rules", "after6.rules"} {
			full := filepath.Join(f.root, "etc/ufw", name)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("*filter\nCOMMIT\n"+block), 0o640); err != nil {
				t.Fatal(err)
			}
		}
		list := filepath.Join(f.root, hostfirewall.PortsFile)
		if err := os.MkdirAll(filepath.Dir(list), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(list, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		apply(t, f, false)
		l, err := hostfirewall.ReadPortsList(list)
		if err != nil || l.Containers != hostfirewall.ContainersOff || len(l.Ports) != 1 {
			t.Errorf("%s: %+v %v", name, l, err)
		}
	}
}

func TestUninstallSetsTheFieldOfTheListOfOpenPortsOffWhereItRemovesTheTable(t *testing.T) {
	f, _, _ := newHost(t)
	list := filepath.Join(f.root, hostfirewall.PortsFile)
	if err := os.MkdirAll(filepath.Dir(list), 0o755); err != nil {
		t.Fatal(err)
	}
	content := hostfirewall.PortsFileContent([]hostfirewall.OpenPort{{Port: 8080, Protocol: "tcp", Reason: "demo"}}, true)
	if err := os.WriteFile(list, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if plan := apply(t, f, false); !plan.ContainerTable {
		t.Fatal("the table must be removed")
	}
	l, err := hostfirewall.ReadPortsList(list)
	if err != nil || l.Containers != hostfirewall.ContainersOff || len(l.Ports) != 1 {
		t.Errorf("%+v %v", l, err)
	}
}
