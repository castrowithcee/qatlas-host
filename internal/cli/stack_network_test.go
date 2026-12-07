package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// network runs 'qhost stack network' with the arguments and wants success; the output has to hold every text.
func network(t *testing.T, want []string, args ...string) string {
	t.Helper()
	code, out, stderr := run(t, append([]string{"stack", "network"}, args...)...)
	if code != 0 {
		t.Fatalf("%v: %d %q %q", args, code, out, stderr)
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Fatalf("%v: %q lacks %q", args, out, w)
		}
	}
	return out
}

func TestStackNetworkJoinShowLeave(t *testing.T) {
	startBound(t, okDeployer{})
	settle(t)
	network(t, []string{"none", "qhost-proxy-plain-stack"}, "show", "plain-stack")
	out := network(t, []string{"qhost file", "next rollout", "qhost stack deploy plain-stack"}, "join", "plain-stack", "app")
	if strings.Contains(out, `\n`) {
		t.Fatalf("a line break is shown as text: %q", out)
	}
	network(t, []string{"merge these lines", "\n  app:\n", "external: true"}, "show", "plain-stack")
	var res map[string]any
	if err := json.Unmarshal([]byte(network(t, nil, "show", "plain-stack", "--output", "json")), &res); err != nil {
		t.Fatal(err)
	}
	if res["state"] != "file" || res["network"] != "qhost-proxy-plain-stack" || res["file"] == "" || res["lines"] == "" {
		t.Fatalf("show json = %v", res)
	}
	network(t, []string{"external: true", "docker network rm"}, "leave", "plain-stack")
	network(t, []string{"none"}, "show", "plain-stack")
}

func TestStackNetworkNeedsTheServiceToJoin(t *testing.T) {
	startBound(t, okDeployer{})
	code, _, stderr := run(t, "stack", "network", "join", "plain-stack")
	if code == 0 || !strings.Contains(stderr, "qhost stack network join <stack> <service>") {
		t.Fatalf("join without a service: %d %q", code, stderr)
	}
}

func TestStackNetworkRefusesNetworkModeAndAdoptsFromTheComposeFile(t *testing.T) {
	e := startBound(t, okDeployer{})
	settle(t)
	compose := filepath.Join(e.dir, "plain-stack", "compose.yaml")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(compose, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("services:\n  app:\n    image: registry.example.test/demo/app:1\n    network_mode: host\n")
	code, _, stderr := run(t, "stack", "network", "join", "plain-stack", "app")
	if code == 0 || !strings.Contains(stderr, "network_mode: host") || !strings.Contains(stderr, "127.0.0.1") {
		t.Fatalf("join with network_mode: %d %q", code, stderr)
	}
	write("services:\n  app:\n    image: registry.example.test/demo/app:1\n    networks:\n      - qhost-proxy-plain-stack\nnetworks:\n  qhost-proxy-plain-stack:\n    external: true\n")
	network(t, []string{"in the compose file"}, "show", "plain-stack")
	network(t, []string{"remove them yourself"}, "adopt", "plain-stack")
}
