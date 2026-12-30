package tui

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// movePassword is made up for the tests; a real one is chosen by the admin.
const movePassword = "correct horse staple 42"

// moveModel is the tab of a hub whose export prints pkg on standard error.
func exportModel(t *testing.T, lang i18n.Lang, pkg string) (*Model, *fakeRoot) {
	t.Helper()
	m, f := vpnModel(t, lang, hubRead(time.Now().Add(time.Hour)))
	standIn(t, m, hostchange.ActionVPNHubExport, hostchange.ActionVPNHubRemove)
	f.report, f.stderr = appliedReport(hostchange.ActionVPNHubExport), pkg
	return m, f
}

func fillExport(m *Model, path, pw, again string) {
	send(m, seq(keys("M"), typed(path), keys("tab"), typed(pw), keys("tab"), typed(again), keys("ctrl+s"))...)
}

func TestVPNMoveExportWritesThePackageToANewFileAndShowsNeitherItNorThePassword(t *testing.T) {
	pkg := vpnhub.MovePrefix + "QUJDREVGRw=="
	m, f := exportModel(t, i18n.English, pkg+"\n")
	path := filepath.Join(t.TempDir(), "hub-move.pkg")
	fillExport(m, path, movePassword, movePassword)
	if s := shown(m); m.modal == nil || !strings.Contains(s, "Make the moving package") || !strings.Contains(s, "hub-move.pkg") || strings.Contains(s, movePassword) {
		t.Fatalf("no question, or it shows the password:\n%s", s)
	}
	if len(f.reqs) != 0 {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	capture := assertCaptured(t, f, hostchange.ActionVPNHubExport)
	got, err := os.ReadFile(path)
	fi, _ := os.Stat(path)
	if err != nil || string(got) != pkg+"\n" || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %q %v", err, got, fi)
	}
	if len(f.stdins) == 0 || string(f.stdins[len(f.stdins)-1]) != movePassword {
		t.Fatalf("the password did not reach the standard input: %q", f.stdins)
	}
	assertWritten(t, m, capture)
}

// assertWritten checks the result of a written package: what it says, and that no secret outlived the run.
func assertWritten(t *testing.T, m *Model, capture *bytes.Buffer) {
	t.Helper()
	s := flat(m.render())
	for _, w := range []string{"is written to", "private key", "apart", "import it"} {
		if !strings.Contains(s, w) {
			t.Errorf("the result lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, movePassword) || strings.Contains(s, "QUJDREVGRw") || bytes.Contains(capture.Bytes(), []byte("QUJDREVGRw")) {
		t.Errorf("the package or the password outlived the run:\n%s", s)
	}
}

func TestVPNMoveExportChecksFileAndPasswordAtTheirFields(t *testing.T) {
	taken := filepath.Join(t.TempDir(), "taken.pkg")
	if err := os.WriteFile(taken, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ path, pw, again, want string }{
		"no file":  {"", movePassword, movePassword, "Name the file"},
		"exists":   {taken, movePassword, movePassword, "exists already"},
		"short":    {filepath.Join(t.TempDir(), "a"), "short", "short", "fewer than 12 characters"},
		"mismatch": {filepath.Join(t.TempDir(), "b"), movePassword, movePassword + "x", "differ"},
		"empty":    {filepath.Join(t.TempDir(), "c"), "", "", "password"},
	} {
		m, f := exportModel(t, i18n.English, "")
		fillExport(m, tc.path, tc.pw, tc.again)
		if s := flat(m.render()); m.modal != nil || len(f.reqs) != 0 || !strings.Contains(strings.ToLower(s), strings.ToLower(tc.want)) {
			t.Errorf("%s: not refused at its field (%q):\n%s", name, tc.want, s)
		}
	}
	if b, _ := os.ReadFile(taken); string(b) != "x" {
		t.Fatal("wrote over a file")
	}
}

func TestVPNMoveExportThatPrintsNoPackageShowsTheResult(t *testing.T) {
	m, _ := exportModel(t, i18n.English, "some other output\n")
	path := filepath.Join(t.TempDir(), "none.pkg")
	fillExport(m, path, movePassword, movePassword)
	send(m, "y")
	if _, err := os.Stat(path); err == nil {
		t.Fatal("wrote a file without a package")
	}
	if s := flat(m.render()); strings.Contains(s, "some other output") || strings.Contains(s, "is written to") {
		t.Fatalf("shows the output or claims a package:\n%s", s)
	}
}

// movePackage seals a hub with one host and one device with internet, as the old hub would.
func movePackage(t *testing.T, path string) {
	t.Helper()
	st := vpnhub.State{Hub: &vpnhub.Hub{Interface: vpnhub.Interface, DNSName: "vpn.example.org", Network: "10.99.0.0/24", Address: "10.99.0.1", Port: 51820},
		Members: []vpnhub.Member{{Name: "db-1", Address: "10.99.0.2", PublicKey: vpnDemoKey, Joined: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)},
			{Name: "phone", Address: "10.99.0.3", PublicKey: vpnDemoKey, Joined: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), Device: true, Internet: true}}}
	mv, err := vpnhub.NewMove(st, deviceDemoPrivate)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := vpnhub.SealMove(mv, []byte(movePassword))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pkg, 0o600); err != nil {
		t.Fatal(err)
	}
}

func importModel(t *testing.T, lang i18n.Lang, wireGuard bool) (*Model, *fakeRoot) {
	t.Helper()
	m, f := vpnModel(t, lang, vpnRead{wireGuardOn: wireGuard})
	standIn(t, m, hostchange.ActionVPNHubImport, hostchange.ActionRecipeInstall)
	f.report = appliedReport(hostchange.ActionVPNHubImport)
	return m, f
}

func fillImport(m *Model, path, pw string) {
	send(m, seq(keys("I"), typed(path), keys("tab"), typed(pw), keys("ctrl+s"))...)
}

func TestVPNMoveImportOpensThePackageAsksWithItsContentAndChecksTheDNSName(t *testing.T) {
	m, f := importModel(t, i18n.English, true)
	m.ts.vpn.dnsSrc = func(_ context.Context, name string) (netshow.NameCheck, error) {
		return netshow.NameCheck{Name: name, State: netshow.DNSElsewhere, Addrs: []netip.Addr{netip.MustParseAddr("192.0.2.9")}}, nil
	}
	m.ts.vpn.src = func(context.Context) (vpnRead, error) {
		if askedApply(f, hostchange.ActionVPNHubImport) {
			return hubRead(time.Now().Add(time.Hour)), nil
		}
		return vpnRead{wireGuardOn: true}, nil
	}
	path := filepath.Join(t.TempDir(), "hub-move.pkg")
	movePackage(t, path)
	fillImport(m, path, movePassword)
	s := flat(m.render())
	for _, w := range []string{"vpn.example.org", "10.99.0.0/24", "port 51820", "to the outside and the NAT"} {
		if m.modal == nil || !strings.Contains(s, w) {
			t.Fatalf("the question lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, movePassword) || strings.Contains(s, deviceDemoPrivate) {
		t.Fatalf("the question shows a secret:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionVPNHubImport) {
		t.Fatalf("no import request: %v", f.reqs)
	}
	if got := strings.Join(f.lastArgs(t), " "); !strings.HasSuffix(got, "vpn.hub-import vpn.example.org 10.99.0.0/24 51820 1 1 1") {
		t.Fatalf("args %q", got)
	}
	if in := string(f.stdins[len(f.stdins)-1]); !strings.Contains(in, `"package"`) || !strings.Contains(in, `"password"`) {
		t.Fatalf("package and password are not the secret input: %q", in)
	}
	send(m, "esc")
	s = flat(m.render())
	for _, w := range []string{"Moving the hub to another host", "still points elsewhere", "192.0.2.9"} {
		if !strings.Contains(s, w) {
			t.Errorf("the panel lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, movePassword) || strings.Contains(s, deviceDemoPrivate) {
		t.Errorf("the page shows a secret:\n%s", s)
	}
}

func TestVPNMoveImportWithoutWireGuardInstallsItInTheSameQuestion(t *testing.T) {
	m, f := importModel(t, i18n.German, false)
	path := filepath.Join(t.TempDir(), "hub-move.pkg")
	movePackage(t, path)
	fillImport(m, path, movePassword)
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "WireGuard ist nicht installiert") || !strings.Contains(s, "vpn.example.org") {
		t.Fatalf("no question with both steps:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionRecipeInstall) || !askedApply(f, hostchange.ActionVPNHubImport) {
		t.Fatalf("the chain did not run: %v", f.reqs)
	}
}

func TestVPNMoveImportRefusesAtTheFields(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.pkg"), filepath.Join(dir, "bad.pkg")
	movePackage(t, good)
	if err := os.WriteFile(bad, []byte("not a package"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ path, pw, want string }{
		"no file":        {"", movePassword, "Name the file"},
		"missing":        {filepath.Join(dir, "none.pkg"), movePassword, "cannot be opened"},
		"wrong password": {good, "another password!", "the password is wrong"},
		"damaged":        {bad, movePassword, "package"},
	} {
		m, f := importModel(t, i18n.English, true)
		fillImport(m, tc.path, tc.pw)
		if s := flat(m.render()); m.modal != nil || len(f.reqs) != 0 || !strings.Contains(s, tc.want) || strings.Contains(s, tc.pw) && tc.pw != "" {
			t.Errorf("%s: not refused at its field (%q):\n%s", name, tc.want, s)
		}
	}
}

func TestVPNMoveKeysFollowTheRoleOfTheHost(t *testing.T) {
	for name, tc := range map[string]struct {
		read vpnRead
		want []string
		not  []string
	}{
		"hub":  {hubRead(time.Now().Add(time.Hour)), []string{"Move hub", "Check DNS name", "Moving the hub to another host"}, []string{"Import hub package"}},
		"none": {vpnRead{}, []string{"Import hub package"}, []string{"Move hub", "Check DNS name"}},
		"member": {vpnRead{membership: &vpnhub.Membership{Interface: vpnhub.Interface, HubDNSName: "vpn.example.org", HubPort: 51820, Address: "10.99.0.5"}}, nil,
			[]string{"Import hub package", "Move hub", "Check DNS name"}},
	} {
		m, _ := vpnModel(t, i18n.English, tc.read)
		s := shown(m)
		for _, w := range tc.want {
			if !strings.Contains(s, w) {
				t.Errorf("%s: lacks %q:\n%s", name, w, s)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(barText(m), " "+strings.ToUpper(w[:1])+w[1:]+" ") {
				t.Errorf("%s: shows %q:\n%s", name, w, s)
			}
		}
	}
	m, _ := vpnModel(t, i18n.English, vpnRead{membership: &vpnhub.Membership{HubDNSName: "vpn.example.org"}})
	send(m, "I")
	if m.set.form != nil {
		t.Fatal("a member opened the import")
	}
}

func TestVPNMoveDNSCheckOnTheHubAnswersInBothLanguages(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"vpn.example.org points to this host", "remove the old hub now"},
		i18n.German:  {"vpn.example.org zeigt auf diesen Host", "entferne also jetzt die alte Zentrale"},
	} {
		m, _ := vpnModel(t, lang, hubRead(time.Now().Add(time.Hour)))
		if s := flat(m.render()); !strings.Contains(s, "nicht geprüft") && lang == i18n.German || !strings.Contains(s, "not checked") && lang == i18n.English {
			t.Errorf("the panel does not say it was not checked:\n%s", s)
		}
		m.ts.vpn.dnsSrc = func(_ context.Context, name string) (netshow.NameCheck, error) {
			return netshow.NameCheck{Name: name, State: netshow.DNSHere}, nil
		}
		send(m, "N")
		s := flat(m.render())
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("%v: lacks %q:\n%s", lang, w, s)
			}
		}
	}
}

func TestVPNMoveDNSAnswerSaysHowToSeeBehindNAT(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	c := netshow.NameCheck{Name: "vpn.example.org", State: netshow.DNSNone}
	if s := strings.Join(m.vpnDNSAnswer(c, 200), " "); !strings.Contains(s, "no A or AAAA record") || !strings.Contains(s, netshow.PublicOnCommand) {
		t.Errorf("no hint on the public address:\n%s", s)
	}
	c.Public = netshow.Public{Enabled: true, Err: "no answer"}
	if s := strings.Join(m.vpnDNSAnswer(c, 200), " "); !strings.Contains(s, "could not be asked (no answer)") || strings.Contains(s, netshow.PublicOnCommand) {
		t.Errorf("no hint on the failed public address:\n%s", s)
	}
}

func TestVPNMoveDNSCheckThatFailsSaysSo(t *testing.T) {
	m, _ := vpnModel(t, i18n.English, hubRead(time.Now().Add(time.Hour)))
	m.ts.vpn.dnsSrc = func(context.Context, string) (netshow.NameCheck, error) {
		return netshow.NameCheck{}, errors.New("no interfaces")
	}
	send(m, "N")
	if s := flat(m.render()); !strings.Contains(s, "could not be checked.") || !strings.Contains(s, "no interfaces") {
		t.Fatalf("no failure:\n%s", s)
	}
}

func TestVPNRemoveHubWarnsToWaitForTheDNSName(t *testing.T) {
	m, _ := exportModel(t, i18n.English, "")
	reg := hostchange.NewRegistry()
	if err := reg.Register(hostchange.Definition{ID: hostchange.ActionVPNHubRemove, Plan: func([]string, []byte) (hostchange.Plan, error) {
		return hostchange.Plan{Commands: []hostchange.Command{{Argv: []string{"demo"}}}, NotReversible: "demo"}, nil
	}}); err != nil {
		t.Fatal(err)
	}
	m.hostReg = reg
	send(m, "d")
	if s := flat(m.render()); m.modal == nil || !strings.Contains(s, "If you are moving") {
		t.Fatalf("no hint on the move:\n%s", s)
	}
}

func TestVPNMovePasswordLengthMatchesTheHint(t *testing.T) {
	if !strings.Contains(vpnMoveTexts[textHintVPNMovePassword][0], "12 characters") || vpnhub.MinMovePassword != 12 {
		t.Fatal("the hint of the password names another length than the action requires")
	}
}
