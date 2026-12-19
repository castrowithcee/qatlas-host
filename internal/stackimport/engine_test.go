package stackimport

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// engineIDs is a range for both users and groups: the user of the engine and count numbers from first on.
func engineIDs(user, first, count uint64) ownermap.Namespace {
	m := idmap.Map{{Inside: 0, Outside: user, Count: 1}, {Inside: 1, Outside: first, Count: count}}
	return ownermap.Namespace{UID: m, GID: m}
}

func rootlessManifest() stackarchive.Manifest {
	m, ids := testManifest(), engineIDs(1000, 100000, 65536)
	m.Engine, m.IDs = "rootless:bob", &ids
	return m
}

func into(e Engine) EngineChoice {
	return func(bool) (Engine, *control.StackMoveIssue) { return e, nil }
}

func alice() Engine {
	return Engine{User: "alice", IDs: engineIDs(1200, 300000, 65536), Volumes: "/home/alice/.local/share/docker/volumes"}
}

func TestAnArchiveGoesOnlyIntoTheKindOfEngineItCameFrom(t *testing.T) {
	noRange, rootRange := rootlessManifest(), rootlessManifest()
	noRange.IDs = nil
	ids := engineIDs(0, 100000, 10)
	rootRange.IDs = &ids
	other := testManifest()
	other.Engine = "podman"
	for name, tc := range map[string]struct {
		m      stackarchive.Manifest
		choice EngineChoice
		want   string
	}{
		"rootless into the system engine": {rootlessManifest(), nil, "goes only into a rootless engine"},
		"system into a rootless engine":   {testManifest(), into(alice()), "goes only into the system engine"},
		"no range":                        {noRange, into(alice()), "it names none"},
		"a range with root of the host":   {rootRange, into(alice()), "root of the host"},
		"an engine nobody knows":          {other, nil, "podman"},
		"no engine of the host to go into": {rootlessManifest(), func(bool) (Engine, *control.StackMoveIssue) {
			return Engine{}, &control.StackMoveIssue{Code: BlockEngine, Reason: "several"}
		}, "several"},
	} {
		p := enginePreview(t, tc.m, tc.choice, content(testCompose))
		if !slices.Equal(codes(p), []string{BlockEngine}) || !strings.Contains(p.Blocks[0].Reason, tc.want) || p.Engine != "" {
			t.Errorf("%s: engine %q, %+v", name, p.Engine, p.Blocks)
		}
	}
	if p := enginePreview(t, testManifest(), nil, content(testCompose)); p.Engine != control.EngineSystem || p.Owners != nil || p.Rootless() || len(p.Blocks) != 0 {
		t.Errorf("the system engine: %+v", p)
	}
}

func enginePreview(t *testing.T, m stackarchive.Manifest, choice EngineChoice, items []item) Preview {
	t.Helper()
	pass, file := newPassphrase(t), filepath.Join(t.TempDir(), "shop.tar.age")
	if err := os.WriteFile(file, archive(t, m, pass, items), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Read(context.Background(), Options{File: file, Passphrase: pass, Folder: filepath.Join(t.TempDir(), "shop"), Engine: choice, TempDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// owned gives the items without an owner to the user of the engine of bob.
func owned(items ...item) []item {
	for i := range items {
		if items[i].uid == 0 {
			items[i].uid, items[i].gid = 1000, 1000
		}
	}
	return items
}

func TestThePreviewNamesNumbersWithoutAPlaceInTheEngine(t *testing.T) {
	p := enginePreview(t, rootlessManifest(), into(alice()), owned(content(testCompose, item{name: "volumes/pgdata/rows", uid: 100998, gid: 100998, acl: "user::rw-,user:100032:r--,group::---,mask::r--,other::---"})...))
	if len(p.Blocks) != 0 || p.Engine != "rootless:alice" || p.Owners == nil || p.Owners.From.UID.Arg() != "0:1000:1,1:100000:65536" || p.Owners.To.UID.Arg() != "0:1200:1,1:300000:65536" {
		t.Fatalf("%+v, blocks %+v", p.Owners, p.Blocks)
	}
	if out, err := json.Marshal(p); err != nil || !strings.Contains(string(out), `"engine":"rootless:alice"`) || !strings.Contains(string(out), `"owners":{"from":`) {
		t.Errorf("%s, %v", out, err)
	}
	if want := []string{p.File, p.Folder, p.SHA256, hostchange.StackImportEngine + "rootless:alice"}; !slices.Equal(p.ActionArgs(true), want) {
		t.Errorf("args = %q", p.ActionArgs(true))
	}
	small := alice()
	small.IDs = engineIDs(1200, 300000, 500)
	p = enginePreview(t, rootlessManifest(), into(small), owned(content(testCompose, item{name: "volumes/pgdata/rows", uid: 100998, gid: 1000}, item{name: "volumes/pgdata/more", uid: 100998, gid: 1000},
		item{name: "stack/x", uid: 5, gid: 1000}, item{name: "stack/y", uid: 1000, gid: 1000, acl: "user::rw-,user:33:r--,group::---,mask::r--,other::---"})...))
	if !slices.Equal(codes(p), []string{BlockOwners}) || len(p.Blocks[0].Items) != 3 {
		t.Fatalf("blocks = %+v", p.Blocks)
	}
	items := strings.Join(p.Blocks[0].Items, "\n")
	for _, want := range []string{"user ID 100998, 999 in the containers, does not fit", "for example volumes/pgdata/rows", "user ID 5 is outside", "for example stack/x", "user ID 33 is outside", "for example stack/y"} {
		if !strings.Contains(items, want) {
			t.Errorf("%q is missing in %s", want, items)
		}
	}
}

func TestUnpackGivesOnlyNumbersOfTheEngine(t *testing.T) {
	pass, file := newPassphrase(t), filepath.Join(t.TempDir(), "shop.tar.age")
	unpack := func(choice EngineChoice, items []item) (map[string]string, error) {
		if err := os.WriteFile(file, archive(t, rootlessManifest(), pass, items), 0o600); err != nil {
			t.Fatal(err)
		}
		got, dest := map[string]string{}, t.TempDir()
		_, err := Unpack(context.Background(), Options{File: file, Passphrase: pass, Folder: "/srv/shop", Engine: choice, TempDir: t.TempDir()},
			backuptarget.Unpack{Dest: dest, Chown: func(name string, uid, gid int) error {
				rel, _ := filepath.Rel(dest, name)
				got[rel] = fmt.Sprintf("%d:%d", uid, gid)
				return nil
			}})
		return got, err
	}
	items := owned(content(testCompose, item{name: "volumes/pgdata/rows", uid: 100998, gid: 100100})...)
	got, err := unpack(into(alice()), items)
	if err != nil || got["volumes/pgdata/rows"] != "300998:300100" || got["stack/compose.yaml"] != "1200:1200" || got["stack"] != "1200:1200" {
		t.Errorf("%v, %v", got, err)
	}
	got, err = unpack(into(alice()), append(items, item{name: "volumes/pgdata/root", uid: 33, gid: 1000}))
	if err == nil || !strings.Contains(err.Error(), "volumes/pgdata/root") || got["volumes/pgdata/root"] != "" {
		t.Errorf("a number of a host account: %v, %v", got, err)
	}
	if got, err = unpack(nil, items); err == nil || len(got) != 0 {
		t.Errorf("into the system engine: %v, %v", got, err)
	}
}

func TestARootlessEngineGetsNoRouteAndNamesLowPorts(t *testing.T) {
	m := rootlessManifest()
	m.Routes = []stackarchive.Route{{Domain: shopDomain, Service: "web", Port: 8080, Cert: "acme"}}
	m.Ports = []stackarchive.Port{{Service: "web", Port: 8080, Open: true, Reason: "shop"}}
	compose := "services:\n  web:\n    image: demo/web:1\n    ports: [\"80:80\", \"8080:8080\"]\n"
	items := owned(content(compose)...)
	p := enginePreview(t, m, into(alice()), items).AddHost(Host{Proxy: true, Unprivileged: 1024, Listening: []firewall.Port{}})
	r := p.Routes[0]
	if r.Code != RouteRootless || r.Command != "sudo qhost route add "+shopDomain+" host 8080 --cert acme --confirm" {
		t.Errorf("route = %+v", r)
	}
	setup := p.Setup()
	if len(setup) != 2 || len(setup[0].Action) != 0 || !slices.Equal(setup[1].Action, []string{hostchange.ActionFirewallOpen, "8080", "tcp", "shop"}) {
		t.Errorf("setup = %+v", setup)
	}
	low := slices.IndexFunc(p.NotChecked, func(n control.StackMoveUnchecked) bool { return n.What == "low-ports" })
	if low < 0 || !strings.Contains(p.NotChecked[low].Reason, "web: port 80/tcp") || strings.Contains(p.NotChecked[low].Reason, "8080") || p.NotChecked[low].Blocker {
		t.Errorf("not checked = %+v", p.NotChecked)
	}
}
