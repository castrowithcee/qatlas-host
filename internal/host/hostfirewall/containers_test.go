package hostfirewall

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// afterRules is the shape of the file ufw ships, shortened.
const afterRules = "# rules.input-after\n*filter\n:ufw-after-input - [0:0]\n-A ufw-after-input -p udp --dport 137 -j ufw-skip-to-policy-input\nCOMMIT\n"

func TestContainerBlockDropsOnlyNewConnectionsToPublishedPortsUfwDoesNotAllow(t *testing.T) {
	rules := []UFWRule{
		{Protocol: "tcp", Low: 8080, High: 8080, Everyone: true, Reason: "demo shop"},
		{Protocol: "", Low: 53, High: 53, Everyone: true},
		{Protocol: "udp", Low: 9000, High: 9010, Everyone: true},
		{Protocol: "tcp", Low: 5432, High: 5432, Everyone: false},
		{Protocol: "tcp", Low: 8080, High: 8080, Everyone: true},
	}
	want := ContainerBlockBegin + "\n" +
		"# Written by qhost from the rules of ufw and written again after every change of a port; do not edit.\n" +
		"*filter\n:DOCKER-USER - [0:0]\n" +
		"-A DOCKER-USER -m conntrack --ctstate RELATED,ESTABLISHED -m comment --comment qhost -j RETURN\n" +
		"-A DOCKER-USER -p tcp -m conntrack --ctstate DNAT --ctorigdstport 53 -m comment --comment qhost -j RETURN\n" +
		"-A DOCKER-USER -p udp -m conntrack --ctstate DNAT --ctorigdstport 53 -m comment --comment qhost -j RETURN\n" +
		"-A DOCKER-USER -p tcp -m conntrack --ctstate DNAT --ctorigdstport 8080 -m comment --comment qhost -j RETURN\n" +
		"-A DOCKER-USER -p udp -m conntrack --ctstate DNAT --ctorigdstport 9000:9010 -m comment --comment qhost -j RETURN\n" +
		"-A DOCKER-USER -p tcp -m conntrack --ctstate DNAT -m comment --comment qhost -j DROP\n" +
		"-A DOCKER-USER -p udp -m conntrack --ctstate DNAT -m comment --comment qhost -j DROP\n" +
		"COMMIT\n" + ContainerBlockEnd + "\n"
	got := ContainerBlock(rules)
	if got != want {
		t.Fatalf("block:\n%s\nwant:\n%s", got, want)
	}
	// Only connections Docker redirected to a published port can be dropped: what the containers send out or to each
	// other is never redirected, so no DROP matches it.
	for _, line := range strings.Split(got, "\n") {
		if strings.HasSuffix(line, "-j DROP") && !strings.Contains(line, "--ctstate DNAT") {
			t.Errorf("a drop that can hit other traffic: %s", line)
		}
		if strings.Contains(line, "--ctorigdstport") && !strings.Contains(line, "--ctstate DNAT") {
			t.Errorf("an allowed port that is not limited to published ports: %s", line)
		}
	}
	if ContainerBlock(nil) == "" || !strings.Contains(ContainerBlock(nil), "-j DROP") {
		t.Error("without allowed ports every new connection to a published port is dropped")
	}
}

func TestSetContainerBlockChangesOnlyTheBlock(t *testing.T) {
	block := ContainerBlock(nil)
	on, err := SetContainerBlock([]byte(afterRules), block)
	if err != nil || string(on) != afterRules+block {
		t.Fatalf("add: %v\n%s", err, on)
	}
	if !HasContainerBlock(on) || HasContainerBlock([]byte(afterRules)) {
		t.Error("HasContainerBlock")
	}
	// Text after the block, as an admin may add later, stays where it is when the block is written again.
	edited := string(on) + "# demo admin line\n"
	again, err := SetContainerBlock([]byte(edited), ContainerBlock([]UFWRule{{Protocol: "tcp", Low: 80, High: 80, Everyone: true}}))
	if err != nil || !strings.HasPrefix(string(again), afterRules) || !strings.HasSuffix(string(again), ContainerBlockEnd+"\n# demo admin line\n") ||
		!strings.Contains(string(again), "--ctorigdstport 80 ") {
		t.Fatalf("replace: %v\n%s", err, again)
	}
	off, err := SetContainerBlock(again, "")
	if err != nil || string(off) != afterRules+"# demo admin line\n" {
		t.Fatalf("remove: %v\n%s", err, off)
	}
	if same, err := SetContainerBlock([]byte(afterRules), ""); err != nil || string(same) != afterRules {
		t.Fatalf("remove without block: %v", err)
	}
	if got, _ := SetContainerBlock([]byte("COMMIT"), block); string(got) != "COMMIT\n"+block {
		t.Errorf("a file without a last line break: %q", got)
	}
}

func TestDamagedBlockIsRefused(t *testing.T) {
	for name, content := range map[string]string{
		"begin only":   afterRules + ContainerBlockBegin + "\n*filter\n",
		"end only":     afterRules + ContainerBlockEnd + "\n",
		"end first":    ContainerBlockEnd + "\n" + ContainerBlockBegin + "\n",
		"begin repeat": ContainerBlockBegin + "\n" + ContainerBlockBegin + "\n" + ContainerBlockEnd + "\n",
	} {
		if _, err := SetContainerBlock([]byte(content), ""); !errors.Is(err, ErrDamagedBlock) {
			t.Errorf("%s: %v", name, err)
		}
		if !HasContainerBlock([]byte(content)) || !OtherDockerUser([]byte(content)) {
			t.Errorf("%s: a damaged block must count as there and as not ours to change", name)
		}
	}
}

func TestOtherDockerUser(t *testing.T) {
	ours, _ := SetContainerBlock([]byte(afterRules), ContainerBlock(nil))
	if OtherDockerUser(ours) || OtherDockerUser([]byte(afterRules)) {
		t.Error("the block of qhost is not another tool")
	}
	if !OtherDockerUser([]byte(afterRules + "# BEGIN UFW AND DOCKER\n*filter\n:DOCKER-USER - [0:0]\nCOMMIT\n")) {
		t.Error("ufw-docker not found")
	}
}

func TestParseDockerUser(t *testing.T) {
	var live []string
	for _, l := range strings.Split(ContainerBlock([]UFWRule{{Protocol: "tcp", Low: 8080, High: 8080, Everyone: true},
		{Protocol: "udp", Low: 9000, High: 9010, Everyone: true}}), "\n") {
		if strings.HasPrefix(l, "-A ") {
			live = append(live, l)
		}
	}
	c := ParseDockerUser("-N DOCKER-USER\n" + strings.Join(live, "\n") + "\n-A DOCKER-USER -j RETURN\n")
	if !c.QHost || len(c.Foreign) != 0 || !c.Allows("tcp", 8080) || !c.Allows("udp", 9005) || c.Allows("udp", 8080) || c.Allows("tcp", 9005) {
		t.Errorf("%+v", c)
	}
	plain := ParseDockerUser("-N DOCKER-USER\n-A DOCKER-USER -j RETURN\n-A DOCKER-USER -s 10.0.0.0/8 -j RETURN\n")
	if plain.QHost || len(plain.Foreign) != 0 {
		t.Errorf("RETURN filters nothing: %+v", plain)
	}
	other := ParseDockerUser("-N DOCKER-USER\n-A DOCKER-USER -s 192.0.2.0/24 -j DROP\n")
	if other.QHost || len(other.Foreign) != 1 {
		t.Errorf("%+v", other)
	}
}

func TestDockerBackendFollowsItsConfiguration(t *testing.T) {
	cases := map[string]string{
		`{"firewall-backend": "nftables"}`: DockerNftables,
		`{"iptables": false}`:              DockerOff,
		`{"firewall-backend": "iptables"}`: DockerIptables,
		`{`:                                DockerIptables,
	}
	for cfg, want := range cases {
		files := fstest.MapFS{"etc/docker/daemon.json": {Data: []byte(cfg)}}
		if got := DockerBackend(files); got != want {
			t.Errorf("%s: %q, want %q", cfg, got, want)
		}
	}
	if got := DockerBackend(fstest.MapFS{}); got != "" {
		t.Errorf("without Docker: %q", got)
	}
	if got := DockerBackend(fstest.MapFS{"var/lib/dpkg/status": {Data: []byte("Package: docker-ce\nStatus: install ok installed\n")}}); got != DockerIptables {
		t.Errorf("by package: %q", got)
	}
}
