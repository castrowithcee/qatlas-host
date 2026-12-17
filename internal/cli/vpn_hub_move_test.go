package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

const cliMovePassword = "an invented long password"

// moveExec stands in for the steps of the move: export returns a demo package, and every call is kept with its secret input.
type moveExec struct {
	calls   []string
	secrets [][]byte
}

func (e *moveExec) Run(_ context.Context, c hostchange.Command) ([]byte, error) {
	e.calls = append(e.calls, c.Display())
	e.secrets = append(e.secrets, append([]byte(nil), c.Secret...))
	if c.Argv[0] == "demo-export" {
		return []byte(vpnhub.MovePrefix + "demo\n"), nil
	}
	return nil, nil
}

// useMoveFixture runs as root on an invented hub with demo versions of the actions of the move; the password comes from vaultSecret.
func useMoveFixture(t *testing.T, password string) *moveExec {
	t.Helper()
	useVPNFixture(t, true, hubState())
	e := &moveExec{}
	reg := hostchange.NewRegistry()
	for _, d := range []hostchange.Definition{
		{ID: hostchange.ActionVPNHubExport, WantsSecret: true, Plan: func(_ []string, secret []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo export.", NotReversible: "demo", Live: true,
				Commands: []hostchange.Command{{Argv: []string{"demo-export"}, Secret: secret, SecretLabel: "<password>"}}}, nil
		}},
		{ID: hostchange.ActionVPNHubImport, WantsSecret: true, PreviewSecret: []byte(`{"password":"preview","package":"preview"}`),
			Plan: func(args []string, secret []byte) (hostchange.Plan, error) {
				return hostchange.Plan{Sentence: "Demo import " + strings.Join(args, " ") + ".", NotReversible: "demo",
					Commands: []hostchange.Command{{Argv: append([]string{"demo-import"}, args...), Secret: secret, SecretLabel: "<package and password>"}}}, nil
			}},
		{ID: hostchange.ActionRecipeInstall, Plan: func([]string, []byte) (hostchange.Plan, error) {
			return hostchange.Plan{Sentence: "Demo recipe.", NotReversible: "demo", Commands: []hostchange.Command{{Argv: []string{"demo-recipe"}}}}, nil
		}},
	} {
		if err := reg.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	changeEnv.registry, changeEnv.exec = func() *hostchange.Registry { return reg }, e
	oldSecret, oldOwner := vaultSecret, deviceFileOwner
	t.Cleanup(func() { vaultSecret, deviceFileOwner = oldSecret, oldOwner })
	vaultSecret = func(string) (string, error) { return password, nil }
	deviceFileOwner = func() (int, int) { return os.Getuid(), os.Getgid() }
	return e
}

func TestVPNHubExportWritesANewFileOfTheAdminAndKeepsThePasswordOut(t *testing.T) {
	e := useMoveFixture(t, cliMovePassword)
	path := filepath.Join(t.TempDir(), "move.pkg")
	if code, _, errOut := run(t, "vpn", "hub", "export", path); code != 2 || !strings.Contains(errOut, "demo-export") || len(e.calls) != 0 {
		t.Fatalf("preview: %d %q", code, errOut)
	}
	code, out, errOut := run(t, "vpn", "hub", "export", path, "--confirm")
	if code != 0 || len(e.calls) != 1 || string(e.secrets[0]) != cliMovePassword {
		t.Fatalf("code %d, ran %v, stderr %q", code, e.calls, errOut)
	}
	fi, err := os.Stat(path)
	if b, _ := os.ReadFile(path); err != nil || fi.Mode().Perm() != 0o600 || string(b) != vpnhub.MovePrefix+"demo\n" {
		t.Fatalf("file %v %v %q", fi, err, b)
	}
	if strings.Contains(out+errOut+e.calls[0], cliMovePassword) {
		t.Errorf("the password appears in the output: %q %q %q", out, errOut, e.calls[0])
	}
}

func TestVPNHubExportRefusesAFileThatIsThereAnAgentAndAShortPassword(t *testing.T) {
	e := useMoveFixture(t, cliMovePassword)
	path := filepath.Join(t.TempDir(), "move.pkg")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "vpn", "hub", "export", path, "--confirm"); code == 0 || !strings.Contains(errOut, "exists already") || len(e.calls) != 0 {
		t.Errorf("over an existing file: %d %q", code, errOut)
	}
	if code, _, errOut := run(t, "vpn", "hub", "export", path+".2", "--confirm", "--agent"); code == 0 || !strings.Contains(errOut, "not by an agent") {
		t.Errorf("agent: %d %q", code, errOut)
	}
	vaultSecret = func(string) (string, error) { return "short", nil }
	if code, _, errOut := run(t, "vpn", "hub", "export", path+".3", "--confirm"); code == 0 || !strings.Contains(errOut, "fewer than") || len(e.calls) != 0 {
		t.Errorf("short password: %d %q", code, errOut)
	}
}

// movePackage seals a package of the invented hub of hubState with the password, in a new file.
func movePackage(t *testing.T, password string) (path string, m vpnhub.Move) {
	t.Helper()
	st, err := vpnhub.ParseState([]byte(hubState()))
	if err != nil {
		t.Fatal(err)
	}
	if m, err = vpnhub.NewMove(st, vpnDemoKey("p")); err != nil {
		t.Fatal(err)
	}
	pkg, err := vpnhub.SealMove(m, []byte(password))
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "move.pkg")
	if err := os.WriteFile(path, pkg, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, m
}

func TestVPNHubImportOpensThePackageAndShowsWhereTheNameLeads(t *testing.T) {
	e := useMoveFixture(t, cliMovePassword)
	useNetFixture(t, "")
	hostEnv.euid = func() int { return 0 }
	path, m := movePackage(t, cliMovePassword)
	code, _, errOut := run(t, "vpn", "hub", "import", path)
	if code != 2 || !strings.Contains(errOut, "Demo import vpn.example.org 10.99.0.0/24 51820 1 0 0") || len(e.calls) != 0 || strings.Contains(errOut, cliMovePassword) {
		t.Fatalf("preview: %d %q", code, errOut)
	}
	code, out, errOut := run(t, "vpn", "hub", "import", path, "--confirm", "--output", "json")
	if code != 0 || len(e.calls) != 1 || strings.Contains(e.calls[0], cliMovePassword) || strings.Contains(e.calls[0], m.PrivateKey) {
		t.Fatalf("code %d, ran %v, stderr %q", code, e.calls, errOut)
	}
	if !strings.Contains(string(e.secrets[0]), cliMovePassword) || strings.Contains(out+errOut, cliMovePassword) || strings.Contains(out+errOut, m.PrivateKey) {
		t.Errorf("secret %q, out %q, stderr %q", e.secrets[0], out, errOut)
	}
	if f := decode(t, out); f["dns"] != "unknown" || !strings.Contains(f["dns_text"].(string), "no A or AAAA") {
		t.Errorf("the name of the demo hub has no record in the fixture: %v", f)
	}
}

func TestVPNHubImportRefusesAWrongPasswordAndAgentsBeforeAnythingRuns(t *testing.T) {
	e := useMoveFixture(t, "another invented password")
	hostEnv.euid = func() int { return 0 }
	path, _ := movePackage(t, cliMovePassword)
	if code, _, errOut := run(t, "vpn", "hub", "import", path, "--confirm"); code == 0 || !strings.Contains(errOut, "password is wrong") || len(e.calls) != 0 {
		t.Errorf("wrong password: %d %q", code, errOut)
	}
	if code, _, errOut := run(t, "vpn", "hub", "import", path, "--confirm", "--agent"); code == 0 || !strings.Contains(errOut, "not by an agent") || len(e.calls) != 0 {
		t.Errorf("agent: %d %q", code, errOut)
	}
	if err := os.WriteFile(path+".txt", []byte("not a package"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, "vpn", "hub", "import", path+".txt", "--confirm"); code == 0 || len(e.calls) != 0 {
		t.Errorf("a file that is no package ran %v", e.calls)
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, "vpn", "hub", "import", path+".link", "--confirm"); code == 0 || len(e.calls) != 0 {
		t.Errorf("a link was followed: %v", e.calls)
	}
}

func TestVPNHubDNSSaysWhereTheNameLeads(t *testing.T) {
	useVPNFixture(t, true, strings.Replace(hubState(), "vpn.example.org", "app.example.org", 1))
	useNetFixture(t, "")
	code, out, errOut := run(t, "vpn", "hub", "dns", "--output", "json")
	m := decode(t, out)
	if code != 0 || m["dns"] != "here" || m["dns_name"] != "app.example.org" {
		t.Fatalf("here: %d %q %q", code, out, errOut)
	}
	useVPNFixture(t, true, strings.Replace(hubState(), "vpn.example.org", "away.example.org", 1))
	useNetFixture(t, "")
	code, out, _ = run(t, "vpn", "hub", "dns", "--output", "json")
	m = decode(t, out)
	if code != 0 || m["dns"] != "elsewhere" || !strings.Contains(m["dns_text"].(string), "192.0.2.99") || !strings.Contains(m["dns_hint"].(string), "sudo qhost network public on") {
		t.Fatalf("elsewhere: %d %v", code, m)
	}
	useVPNFixture(t, true, "")
	useNetFixture(t, "")
	if code, _, _ := run(t, "vpn", "hub", "dns"); code == 0 {
		t.Error("a host that is no hub has no name to check")
	}
}
