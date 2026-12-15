package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/doctor"
)

// fakeRisks makes the user the calling account of the risks, on a host where demo-docker is in the group docker and
// sudo answers rules; it never runs a real sudo.
func fakeRisks(t *testing.T, rules, user string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc/group"), []byte("docker:x:998:demo-docker\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := mcpRiskEnv
	t.Cleanup(func() { mcpRiskEnv = old })
	mcpRiskEnv = func() doctor.Env {
		return doctor.Env{Root: root, CurrentUser: func() string { return user },
			Sudo: func(context.Context, ...string) ([]byte, error) { return []byte(rules), nil }}
	}
}

const noPassword = "User demo may run the following commands on h:\n    (ALL) NOPASSWD: ALL\n"

type checkResult struct {
	HostService   string `json:"host_service"`
	DeployService string `json:"deploy_service"`
	Risks         []mcpRisk
}

func TestMCPCheckReportsEachRiskOnItsOwn(t *testing.T) {
	startMCPServices(t, fakeHandlers{}, fakeHandlers{})
	for _, tc := range []struct{ name, rules, user, want string }{
		{"none", "", "demo", ""},
		{"sudo", noPassword, "demo", riskSudo},
		{"docker", "", "demo-docker", riskDocker},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeRisks(t, tc.rules, tc.user)
			code, out, stderr := run(t, "mcp", "check", "--output", "json")
			var r checkResult
			if err := json.Unmarshal([]byte(out), &r); code != 0 || err != nil || r.HostService != "ok" || r.DeployService != "ok" {
				t.Fatalf("%d %s %s %v", code, out, stderr, err)
			}
			_, table, _ := run(t, "mcp", "check")
			if tc.want == "" {
				if len(r.Risks) != 0 || !strings.Contains(table, "none") || strings.Contains(table, "practically root") {
					t.Errorf("a risk without reason: %s\n%s", out, table)
				}
				return
			}
			if len(r.Risks) != 1 || r.Risks[0].Code != tc.want || !strings.Contains(r.Risks[0].Message, "practically root") ||
				strings.Count(strings.Join(strings.Fields(table), " "), "practically root") != 1 {
				t.Errorf("want only %s: %s\n%s", tc.want, out, table)
			}
		})
	}
}

func TestMCPCheckShowsMissingAccess(t *testing.T) {
	fakeRisks(t, "", "demo")
	startService(t, func(net.Conn) (uint32, error) { return 0, control.ErrNoAccess() })
	code, out, _ := run(t, "mcp", "check", "--output", "json")
	var r checkResult
	if err := json.Unmarshal([]byte(out), &r); err != nil || code != 0 || !strings.HasPrefix(r.DeployService, "no-access: ") {
		t.Errorf("%d %s %v", code, out, err)
	}
}

func TestMCPServerWarnsAboutTheRisksAtItsStart(t *testing.T) {
	startMCPServices(t, fakeHandlers{}, fakeHandlers{})
	fakeRisks(t, noPassword, "demo-docker")
	var diag, out bytes.Buffer
	srv, err := newMCPServer(context.Background(), &redact.Redactor{}, &diag)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Serve(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+mcpMeta+"}}\n"), &out); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{diag.String(), out.String()} {
		if strings.Count(text, "practically root") != 2 {
			t.Errorf("the two warnings are missing: %s", text)
		}
	}
}
