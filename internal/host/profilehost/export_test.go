package profilehost

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// exportHost is an invented host: a firewall host with accounts, recipes and purpose areas. installed are its packages.
type exportHost struct {
	fwHost
	installed []string
	state     recipe.State
	areas     string
	extra     map[string]string // further files, written last
}

func newExportHost(kind string) *exportHost {
	return &exportHost{fwHost: fwHost{kind: kind, sshHost: sshHost{hardened: true}}, state: recipe.NewState()}
}

type testAccount struct {
	name       string
	uid        int
	home, hash string
}

// accountFiles are the files with the accounts of a host.
func accountFiles(groups string, accounts ...testAccount) map[string]string {
	var users, hashes strings.Builder
	for _, a := range accounts {
		fmt.Fprintf(&users, "%s:x:%d:%d::%s:/bin/sh\n", a.name, a.uid, a.uid, a.home)
		fmt.Fprintf(&hashes, "%s:%s:20000::::::\n", a.name, a.hash)
	}
	return map[string]string{"etc/passwd": users.String(), "etc/group": groups, "etc/shadow": hashes.String()}
}

func (w *exportHost) pkgRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name != "dpkg-query" {
		return w.run(ctx, name, args...)
	}
	if slices.Contains(w.installed, args[len(args)-1]) {
		return []byte("install ok installed\t1.0"), nil
	}
	return nil, errors.New("no packages found matching " + args[len(args)-1])
}

func (w *exportHost) source(t *testing.T) ExportSource {
	t.Helper()
	fw, sshd := w.setup(t)
	for name, content := range w.extra {
		w.write(t, name, content)
	}
	etc := w.root + "/etc"
	accounts := &hostadmin.Host{PasswdPath: etc + "/passwd", GroupPath: etc + "/group", ShadowPath: etc + "/shadow", Privileged: true, Now: time.Now}
	env := pkgmgr.Env{Run: w.pkgRun, FS: os.DirFS(w.root), Now: time.Now}
	host := sshd.Host
	sshd.Host = func() hostchange.SSHHost { h := host(); h.Accounts = accounts; return h }
	return ExportSource{Pkg: func() pkgmgr.Env { return env }, Recipes: func() (recipe.State, error) { return w.state, nil },
		Areas:    Areas{File: w.root + "/etc/qhost/areas.json", Present: func() bool { return w.areas == "present" }},
		Accounts: func() *hostadmin.Host { return accounts }, SSH: sshd, Firewall: fw}
}

func export(t *testing.T, s ExportSource, o ExportOptions) Exported {
	t.Helper()
	got, err := Export(t.Context(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// compareBack is the comparison of the host of s with its own exported profile.
func compareBack(t *testing.T, s ExportSource, text []byte) []profile.Drift {
	t.Helper()
	eff, err := profile.Merge(map[profile.Layer][]byte{profile.LayerBase: text})
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	e := Env(s.Pkg, nil, func() bool { return false }, s.Areas, s.Accounts, s.SSH, s.Firewall)
	e.Root = true
	e.Recipes = func(ctx context.Context) (profile.RecipePlanner, error) {
		st, err := s.Recipes()
		if err != nil {
			return nil, err
		}
		found, err := firstsetup.DetectRecipes(ctx, s.Pkg(), st)
		if err != nil {
			return nil, err
		}
		return recipePlanner(firstsetup.Facts{Recipes: found, Bans: true, Backend: "apt"}), nil
	}
	return profile.CompareWanted(t.Context(), eff, e)
}

func wantFits(t *testing.T, s ExportSource, text []byte, blocks ...string) {
	t.Helper()
	var got []string
	for _, d := range compareBack(t, s, text) {
		got = append(got, d.Block)
		if d.Status != profile.StatusFits {
			t.Errorf("%s: %s %s", d.Block, d.Status, d.Message)
		}
	}
	if !slices.Equal(got, blocks) {
		t.Errorf("blocks %v, want %v\n%s", got, blocks, text)
	}
}

func wantText(t *testing.T, got Exported, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(string(got.Text), p) {
			t.Errorf("missing %q in\n%s", p, got.Text)
		}
	}
}

func TestExportOfAHostFitsThatHost(t *testing.T) {
	for _, kind := range []string{"ufw", "firewalld"} {
		t.Run(kind, func(t *testing.T) {
			w := newExportHost(kind)
			w.sshHost.ports = []string{"40222"} // a random port
			w.installed = []string{"fail2ban"}
			w.state.Recipes[recipes.Fail2banRecipeName] = recipe.Entry{Origin: recipe.OriginInstalled, Settings: map[string]string{"demo": "demo-secret-value"}}
			w.areas = "present"
			if kind == "ufw" {
				w.files = ufw(allow("tcp", "40222", "") + allow("tcp", "443", "demo web\x1b[31m") + rule("allow", "tcp", "5432", "192.0.2.7", "demo db"))
			} else {
				w.sshHost.ports = []string{"22"}
				w.ports, w.services = "443/tcp", "ssh cockpit dhcpv6-client"
			}
			s := w.source(t)
			got := export(t, s, ExportOptions{Actor: 1000})
			if again := export(t, s, ExportOptions{Actor: 1000}); string(again.Text) != string(got.Text) {
				t.Error("two exports of the same host differ")
			}
			port := "port: 40222"
			if kind == "firewalld" {
				port = "port: 22"
			}
			wantText(t, got, "user: demo-user", "ssh-ed25519 ", "harden: true", port, "port: 443", profile.NoReason, "- fail2ban", "- deploy",
				"settings and secrets of these recipes are not part of it: fail2ban", "for some senders only")
			for _, secret := range []string{"demo-secret-value", "$6$", "\x1b", "192.0.2.7"} {
				if strings.Contains(string(got.Text), secret) {
					t.Errorf("%q is in the export", secret)
				}
			}
			blocks := []string{"admin", "ssh", "firewall", "updates", "recipes", "areas"}
			wantFits(t, s, got.Text, blocks...)
		})
	}
}

func TestExportLeavesOutWhatItCannotDescribe(t *testing.T) {
	for name, c := range map[string]struct {
		kind  string
		files map[string]string
		note  string
	}{
		"off":       {"none", nil, "it is off"},
		"foreign":   {"nftables", nil, "does not lead the firewall of this host (nftables)"},
		"range":     {"ufw", ufw(allow("tcp", "8000:8010", "")), "more than one port"},
		"one layer": {"ufw", map[string]string{"etc/ufw/user6.rules": "", "etc/ufw/user.rules": allow("tcp", "443", "demo")}, "in a part of it only"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newExportHost(c.kind)
			w.kind, w.files = c.kind, c.files
			got := export(t, w.source(t), ExportOptions{Actor: 1000})
			wantText(t, got, "The firewall is not part of it", c.note)
			if strings.Contains(string(got.Text), "\nfirewall:") {
				t.Errorf("a firewall block:\n%s", got.Text)
			}
		})
	}
}

func TestExportOfAnEmptyHostIsValid(t *testing.T) {
	w := newExportHost("none")
	w.hardened, w.noKey = false, true
	w.extra = accountFiles("", testAccount{"root", 0, "/root", "!"})
	s := w.source(t)
	got := export(t, s, ExportOptions{})
	wantText(t, got, "has none", "harden: false")
	for _, block := range []string{"\nadmin:", "\nfirewall:", "\nrecipes:", "\nareas:"} {
		if strings.Contains(string(got.Text), block) {
			t.Errorf("%q in\n%s", block, got.Text)
		}
	}
	wantFits(t, s, got.Text, "ssh", "updates")
}

func TestExportChoosesTheAdministrator(t *testing.T) {
	key, _ := newKey(t)
	restricted, _ := newKey(t)
	private := "-----BEGIN " + "OPENSSH PRIVATE KEY-----"
	w := newExportHost("none")
	source := func() ExportSource {
		w.extra = accountFiles("sudo:x:27:alice,bob\nwheel:x:10:alice,bob\n",
			testAccount{"alice", 1001, "HOME/alice", "$6$demo$hash"}, testAccount{"bob", 1002, "HOME/bob", "!"})
		w.extra["home/alice/.ssh/authorized_keys"] = key + "\ncommand=\"demo\" " + restricted + "\n" + private + "\n"
		s := w.source(t)
		w.write(t, "etc/passwd", strings.ReplaceAll(w.extra["etc/passwd"], "HOME", w.root+"/home"))
		return s
	}
	var choose ChooseAdminError
	if _, err := Export(t.Context(), source(), ExportOptions{Actor: 1000}); !errors.As(err, &choose) || !slices.Equal(choose.Admins, []string{"alice", "bob"}) {
		t.Fatalf("several administrators: %v", err)
	}
	if _, err := Export(t.Context(), source(), ExportOptions{Admin: "carol"}); !errors.Is(err, ErrNotAdmin) {
		t.Fatalf("no administrator: %v", err)
	}
	for _, o := range []ExportOptions{{Admin: "alice"}, {Actor: 1001}} {
		got := export(t, source(), o)
		wantText(t, got, "user: alice", "Other administrators of this host that are not part of it: 1.", "because they have options")
		for _, not := range []string{"bob", "command=", private, "$6$", strings.Fields(restricted)[1]} {
			if strings.Contains(string(got.Text), not) {
				t.Errorf("%q is in the export", not)
			}
		}
	}
}
