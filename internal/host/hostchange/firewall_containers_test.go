package hostchange

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// containerWorld plays the parts of iptables and Docker that the firewall for containers reads and changes.
type containerWorld struct {
	// chains is DOCKER-USER as 'iptables -S' or 'ip6tables -S' prints it; a missing program has no such chain.
	chains map[string]string
	// nat is the nat chain DOCKER of Docker for each program.
	nat          map[string]string
	reloadBroken bool
}

func (c containerWorld) read(name string, args []string) ([]byte, bool) {
	var out string
	var ok bool
	switch strings.Join(args, " ") {
	case "-S DOCKER-USER":
		out, ok = c.chains[name]
	case "-t nat -S DOCKER":
		out, ok = c.nat[name]
	}
	return []byte(out), ok
}

var demoFileOps = fileOps{chown: func(int, int, int) error { return nil }, chownLink: func(int, string, int, int) error { return nil }}

// runContainers runs the block step and plays ufw reload, which loads the block of the files into the chains, and
// iptables -F. done is false for every other command.
func (w *fwWorld) runContainers(c Command) ([]byte, bool, error) {
	switch {
	case c.Builtin && c.Argv[0] == stepContainerBlock:
		return nil, true, runContainerBlockStep(c, demoFileOps)
	case len(c.Argv) == 3 && c.Argv[1] == "-F" && c.Argv[2] == dockerUserChain:
		if _, ok := w.containers.chains[c.Argv[0]]; !ok {
			return nil, true, errors.New("iptables: No chain/target/match by that name")
		}
		w.containers.chains[c.Argv[0]] = "-N DOCKER-USER\n"
		return nil, true, nil
	case len(c.Argv) == 2 && c.Argv[0] == "ufw" && c.Argv[1] == "reload":
		return nil, true, w.reload()
	}
	return nil, false, nil
}

func (w *fwWorld) reload() error {
	if w.containers.reloadBroken {
		return errors.New("ERROR: problem running ufw-init")
	}
	for i, program := range []string{"iptables", "ip6tables"} {
		data, err := os.ReadFile(w.root + hostfirewall.AfterRules[i])
		if err != nil {
			return err
		}
		if _, err := hostfirewall.SetContainerBlock(data, ""); err != nil {
			return err
		}
		if !hostfirewall.HasContainerBlock(data) {
			continue // ufw leaves a chain alone that its files do not name
		}
		chain := "-N DOCKER-USER\n"
		for _, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(l, "-A DOCKER-USER ") {
				chain += l + "\n"
			}
		}
		w.containers.chains[program] = chain
	}
	return nil
}

const (
	demoAfter  = "# demo after.rules of ufw\n*filter\n:ufw-after-input - [0:0]\nCOMMIT\n"
	demoAfter6 = "# demo after6.rules of ufw\n*filter\n:ufw6-after-input - [0:0]\nCOMMIT\n"
	// demoNat publishes 8080/tcp and 51820/udp for everyone, 15432/tcp on loopback only and 9443/tcp, which ufw opens.
	demoNat = "-N DOCKER\n-A DOCKER -i docker0 -j RETURN\n" +
		"-A DOCKER ! -i docker0 -p tcp -m tcp --dport 8080 -j DNAT --to-destination 172.17.0.2:80\n" +
		"-A DOCKER -d 127.0.0.1/32 ! -i docker0 -p tcp -m tcp --dport 15432 -j DNAT --to-destination 172.17.0.3:5432\n" +
		"-A DOCKER ! -i br-0a1b2c3d4e5f -p udp -m udp --dport 51820 -j DNAT --to-destination 172.18.0.2:51820\n" +
		"-A DOCKER ! -i docker0 -p tcp -m tcp --dport 9443 -j DNAT --to-destination 172.17.0.5:443\n"
)

func newContainerFixture(t *testing.T) (*fwWorld, *Runner) {
	t.Helper()
	w, r := newFirewallFixture(t, "ufw")
	if err := os.MkdirAll(w.path("etc/docker"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"etc/ufw/after.rules":    demoAfter,
		"etc/ufw/after6.rules":   demoAfter6,
		"etc/docker/daemon.json": "{}\n",
	} {
		if err := os.WriteFile(w.path(name), []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	w.containers = containerWorld{
		chains: map[string]string{"iptables": "-N DOCKER-USER\n-A DOCKER-USER -j RETURN\n", "ip6tables": "-N DOCKER-USER\n"},
		nat:    map[string]string{"iptables": demoNat, "ip6tables": "-N DOCKER\n"},
	}
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9443", "tcp", "demo admin panel"}, nil); err != nil {
		t.Fatal(err)
	}
	w.calls = nil
	return w, r
}

func (w *fwWorld) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(w.path(name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func dockerPort(port int, proto string) hostfirewall.OpenPort {
	return hostfirewall.OpenPort{Port: port, Protocol: proto, Reason: hostfirewall.DockerPortReason}
}

func TestFirewallContainersOpensPublishedPortsAndWritesTheBlock(t *testing.T) {
	w, r := newContainerFixture(t)
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	want := []string{
		"ufw allow 8080/tcp comment 'published by Docker'",
		"ufw allow 51820/udp comment 'published by Docker'",
		"[builtin] file-write " + w.path(hostfirewall.PortsFile) + " < <content>",
		"[builtin] ufw-container-block write " + w.path("etc/ufw/after.rules"),
		"[builtin] ufw-container-block write " + w.path("etc/ufw/after6.rules"),
		"ufw reload",
	}
	if !slices.Equal(w.calls, want) {
		t.Fatalf("calls\n %q\nwant\n %q", w.calls, want)
	}
	w.assertBlockOn(t)
	list := w.list(t)
	if !slices.Contains(list, dockerPort(8080, "tcp")) || !slices.Contains(list, dockerPort(51820, "udp")) || len(list) != 4 {
		t.Errorf("list %+v", list)
	}
}

// assertBlockOn checks both files and both chains after the setup of newContainerFixture.
func (w *fwWorld) assertBlockOn(t *testing.T) {
	t.Helper()
	rules, err := hostfirewall.ReadUFWRules(os.DirFS(w.root))
	if err != nil {
		t.Fatal(err)
	}
	block := hostfirewall.ContainerBlock(rules)
	for _, p := range []string{"2222", "8080", "9443", "51820"} {
		if !strings.Contains(block, "--ctorigdstport "+p+" ") {
			t.Errorf("the block does not let %s through:\n%s", p, block)
		}
	}
	if got := w.read(t, "etc/ufw/after.rules"); got != demoAfter+block {
		t.Errorf("after.rules:\n%s", got)
	}
	if got := w.read(t, "etc/ufw/after6.rules"); got != demoAfter6+block {
		t.Errorf("after6.rules:\n%s", got)
	}
	for _, program := range []string{"iptables", "ip6tables"} {
		if c := hostfirewall.ParseDockerUser(w.containers.chains[program]); !c.QHost || !c.Allows("tcp", 8080) || c.Allows("tcp", 15432) {
			t.Errorf("%s: %+v", program, c)
		}
	}
}

// assertBlockOff checks that both files are back as they were and both chains are empty again.
func (w *fwWorld) assertBlockOff(t *testing.T) {
	t.Helper()
	if got := w.read(t, "etc/ufw/after.rules"); got != demoAfter {
		t.Errorf("after.rules:\n%s", got)
	}
	if got := w.read(t, "etc/ufw/after6.rules"); got != demoAfter6 {
		t.Errorf("after6.rules:\n%s", got)
	}
	for _, program := range []string{"iptables", "ip6tables"} {
		if c := hostfirewall.ParseDockerUser(w.containers.chains[program]); c.QHost {
			t.Errorf("%s still holds the block: %+v", program, c)
		}
	}
}

func TestFirewallOpenAndItsUndoSyncTheBlock(t *testing.T) {
	w, r := newContainerFixture(t)
	setup, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || setup.Entry.Result != ResultApplied {
		t.Fatalf("%v %+v", err, setup.Entry)
	}
	w.calls = nil
	open, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo metrics"}, nil)
	if err != nil || open.Entry.Result != ResultApplied || open.Entry.Check != CheckPassed {
		t.Fatalf("%v %+v", err, open.Entry)
	}
	if !slices.Contains(w.calls, "ufw reload") || !hostfirewall.ParseDockerUser(w.containers.chains["iptables"]).Allows("tcp", 9090) {
		t.Fatalf("the block must follow the opened port: %q\n%s", w.calls, w.containers.chains["iptables"])
	}
	if _, err := r.Undo(t.Context(), open.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if hostfirewall.ParseDockerUser(w.containers.chains["ip6tables"]).Allows("tcp", 9090) {
		t.Error("the undo of the opening must close the port for containers too")
	}
}

func TestFirewallContainersUndoTurnsItOffAndClosesOnlyItsPorts(t *testing.T) {
	w, r := newContainerFixture(t)
	setup, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo metrics"}, nil); err != nil {
		t.Fatal(err)
	}
	u, err := r.Undo(t.Context(), setup.Entry.ID)
	if err != nil || u.Entry.Result != ResultApplied || u.Entry.Check != CheckPassed {
		t.Fatalf("undo: %v %+v", err, u.Entry)
	}
	w.assertBlockOff(t)
	list := w.list(t)
	var ports []int
	for _, p := range list {
		ports = append(ports, p.Port)
	}
	if !slices.Equal(ports, []int{2222, 9090, 9443}) {
		t.Errorf("the undo closes only the ports it opened: %+v", list)
	}
}

func TestFirewallOpenWithoutTheBlockIsUnchanged(t *testing.T) {
	w, r := newContainerFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo metrics"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(w.calls) != 2 || slices.Contains(w.calls, "ufw reload") {
		t.Errorf("calls %q", w.calls)
	}
	if got := w.read(t, "etc/ufw/after.rules"); got != demoAfter {
		t.Errorf("after.rules:\n%s", got)
	}
}

func TestFirewallContainersFailedReloadRestoresEverything(t *testing.T) {
	w, r := newContainerFixture(t)
	listBefore := w.read(t, strings.TrimPrefix(hostfirewall.PortsFile, "/"))
	// ufw cannot load the files once; the restore after it reloads them as they were.
	r.Exec = failOnce{w: w, argv: "ufw reload", failed: new(bool)}
	res, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got := w.read(t, "etc/ufw/after.rules"); got != demoAfter {
		t.Errorf("after.rules not restored:\n%s", got)
	}
	if got := w.read(t, "etc/ufw/after6.rules"); got != demoAfter6 {
		t.Errorf("after6.rules not restored:\n%s", got)
	}
	if got := w.read(t, strings.TrimPrefix(hostfirewall.PortsFile, "/")); got != listBefore {
		t.Errorf("list not restored:\n%s", got)
	}
	for _, c := range []string{"ufw --force delete allow 8080/tcp", "ufw --force delete allow 51820/udp", "iptables -F DOCKER-USER"} {
		if !slices.Contains(w.calls, c) {
			t.Errorf("the restore must run %q: %q", c, w.calls)
		}
	}
	if c := hostfirewall.ParseDockerUser(w.containers.chains["iptables"]); c.QHost {
		t.Errorf("the chain still holds the block: %+v", c)
	}
}

// failOnce fails the first command whose display is argv and runs everything else in the world.
type failOnce struct {
	w      *fwWorld
	argv   string
	failed *bool
}

func (f failOnce) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Display() == f.argv && !*f.failed {
		*f.failed = true
		f.w.calls = append(f.w.calls, c.Display())
		return []byte("ERROR: problem running ufw-init"), errors.New("exit status 1")
	}
	return f.w.Run(ctx, c)
}

func TestFirewallOpenWithTheBlockRestoresTheFilesWhenTheReloadFails(t *testing.T) {
	w, r := newContainerFixture(t)
	if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil {
		t.Fatal(err)
	}
	before := w.read(t, "etc/ufw/after.rules")
	r.Exec = failOnce{w: w, argv: "ufw reload", failed: new(bool)}
	res, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo metrics"}, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v %+v", err, res.Entry)
	}
	if got := w.read(t, "etc/ufw/after.rules"); got != before {
		t.Errorf("after.rules not restored:\n%s", got)
	}
	if slices.ContainsFunc(w.list(t), func(p hostfirewall.OpenPort) bool { return p.Port == 9090 }) {
		t.Error("the port must be closed again")
	}
}

func TestFirewallContainersRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(w *fwWorld)
		want   string
	}{
		"nftables":         {func(w *fwWorld) { w.write("etc/docker/daemon.json", `{"firewall-backend": "nftables"}`) }, "nftables"},
		"iptables off":     {func(w *fwWorld) { w.write("etc/docker/daemon.json", `{"iptables": false}`) }, "iptables false"},
		"no docker":        {func(w *fwWorld) { _ = os.RemoveAll(w.path("etc/docker")) }, "rootless"},
		"docker stopped":   {func(w *fwWorld) { delete(w.containers.chains, "iptables") }, "start Docker"},
		"nat unreadable":   {func(w *fwWorld) { delete(w.containers.nat, "iptables") }, "start Docker"},
		"foreign rule":     {func(w *fwWorld) { w.containers.chains["iptables"] += "-A DOCKER-USER -s 192.0.2.0/24 -j DROP\n" }, "did not write"},
		"foreign rule v6":  {func(w *fwWorld) { w.containers.chains["ip6tables"] += "-A DOCKER-USER -j demo-chain\n" }, "did not write"},
		"ufw-docker":       {func(w *fwWorld) { w.write("etc/ufw/after.rules", demoAfter+"*filter\n:DOCKER-USER - [0:0]\nCOMMIT\n") }, "another tool"},
		"already on":       {func(w *fwWorld) { w.write("etc/ufw/after6.rules", demoAfter6+hostfirewall.ContainerBlock(nil)) }, "on already"},
		"damaged block":    {func(w *fwWorld) { w.write("etc/ufw/after.rules", demoAfter+hostfirewall.ContainerBlockBegin+"\n") }, "damaged"},
		"after6 missing":   {func(w *fwWorld) { _ = os.Remove(w.path("etc/ufw/after6.rules")) }, "does not exist"},
		"ufw off":          {func(w *fwWorld) { w.kind = "none" }, "ufw is not turned on"},
		"no deploy folder": {func(w *fwWorld) { _ = os.RemoveAll(w.path("etc/qhost-deploy")) }, "does not exist"},
	} {
		t.Run(name, func(t *testing.T) {
			w, r := newContainerFixture(t)
			tc.change(w)
			var ref *RefusedError
			if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); !errors.As(err, &ref) || !strings.Contains(ref.Msg, tc.want) {
				t.Fatalf("got %v, want a refusal with %q", err, tc.want)
			}
			if len(w.calls) != 0 {
				t.Errorf("nothing may run: %v", w.calls)
			}
		})
	}
}

func TestFirewallOpenRefusesADamagedBlock(t *testing.T) {
	w, r := newContainerFixture(t)
	w.write("etc/ufw/after.rules", demoAfter+hostfirewall.ContainerBlockEnd+"\n")
	var ref *RefusedError
	if _, err := r.Apply(t.Context(), ActionFirewallOpen, []string{"9090", "tcp", "demo"}, nil); !errors.As(err, &ref) {
		t.Fatalf("got %v", err)
	}
}

func TestFirewallContainersTakesNoArgumentAndShowsWhatHappens(t *testing.T) {
	_, r := newContainerFixture(t)
	var ae *ArgumentError
	if _, err := r.Registry.Preview(ActionFirewallContainers, []string{"on"}); !errors.As(err, &ae) {
		t.Errorf("got %v", err)
	}
	plan, err := r.Registry.Preview(ActionFirewallContainers, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"published by Docker", "/etc/ufw/after.rules", "/etc/ufw/after6.rules", "DOCKER-USER", "reloads ufw", "Undo"} {
		if !strings.Contains(plan.Sentence, s) {
			t.Errorf("the sentence does not say %q: %s", s, plan.Sentence)
		}
	}
	if got := plan.Commands[0].Display(); got != "ufw allow '<port>/<protocol>' comment 'published by Docker'" {
		t.Errorf("preview %q", got)
	}
}

func TestPublishedPortsSkipLoopbackAndOtherProtocols(t *testing.T) {
	got := publishedPorts(demoNat + "-A DOCKER ! -i docker0 -p sctp -m sctp --dport 3868 -j DNAT --to-destination 172.17.0.9:3868\n" +
		"-A DOCKER -d ::1/128 ! -i docker0 -p tcp -m tcp --dport 7000 -j DNAT --to-destination [fd00::2]:80\n" +
		"-A DOCKER ! -i docker0 -p tcp -m tcp --dport 8080 -j DNAT --to-destination 172.17.0.7:80\n")
	want := []hostfirewall.OpenPort{dockerPort(8080, "tcp"), dockerPort(51820, "udp"), dockerPort(9443, "tcp")}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}

func (w *fwWorld) write(name, content string) {
	_ = os.WriteFile(w.path(name), []byte(content), 0o640)
}

func TestFirewallOpenPreviewNamesTheBlockOnlyWhileItIsOn(t *testing.T) {
	_, r := newContainerFixture(t)
	args := []string{"9090", "tcp", "demo metrics"}
	off, err := r.Registry.Preview(ActionFirewallOpen, args)
	if err != nil || len(off.Commands) != 2 || strings.Contains(off.Sentence, "DOCKER-USER") {
		t.Fatalf("%v %q %s", err, off.Commands, off.Sentence)
	}
	if _, err := r.Apply(t.Context(), ActionFirewallContainers, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{ActionFirewallOpen, ActionFirewallClose} {
		a := args
		if id == ActionFirewallClose {
			a = []string{"9443", "tcp"}
		}
		on, err := r.Registry.Preview(id, a)
		if err != nil || len(on.Commands) != 5 || on.Commands[4].Display() != "ufw reload" || !strings.Contains(on.Sentence, "DOCKER-USER") {
			t.Fatalf("%s: %v %q %s", id, err, on.Commands, on.Sentence)
		}
	}
}
