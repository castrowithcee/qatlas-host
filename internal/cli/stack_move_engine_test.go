package cli

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
)

// rootlessArchive is an archive of the stack shop from the rootless engine of carol on another host; uid owns its files.
func rootlessArchive(t *testing.T, pass string, uid int) []byte {
	t.Helper()
	ids := engineMap(t, "0:1000:1,1:100000:65536")
	m, err := json.Marshal(stackarchive.Manifest{Format: 1, Version: "1.2.3", Stack: "shop", Project: "shop", Engine: "rootless:carol", IDs: &ownermap.Namespace{UID: ids, GID: ids},
		Architecture: "linux/amd64", Stopped: true, Volumes: []stackarchive.Volume{{Key: "db", Name: "shop_db"}}})
	if err != nil {
		t.Fatal(err)
	}
	to, err := age.NewScryptRecipient(pass)
	if err != nil {
		t.Fatal(err)
	}
	to.SetWorkFactor(10)
	var out bytes.Buffer
	enc, err := age.Encrypt(&out, to)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(enc)
	for _, e := range [][2]string{{"manifest.json", string(m)}, {"stack/", ""}, {"stack/compose.yaml", importCompose}, {"volumes/db/", ""}, {"volumes/db/f", "v"}} {
		h := &tar.Header{Name: e[0], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e[1])), Uid: uid, Gid: 1000}
		if strings.HasSuffix(e[0], "/") {
			h.Typeflag, h.Mode = tar.TypeDir, 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), enc.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// rootlessFixture is an importFixture with the archive of a rootless engine on a host whose users have an instance each.
// The instances answer as the deploy service of the system engine does; alice has the source src-a.
func rootlessFixture(t *testing.T, users ...string) (f *importFixture, source string) {
	t.Helper()
	f = newImportFixture(t)
	d := useFolderHost(t)
	eps := engineHost(t, d, users...)
	startFakeService(t, f.handlers)
	useEngineAccounts(t)
	if err := os.WriteFile(f.file, rootlessArchive(t, f.pass, 100999), 0o600); err != nil {
		t.Fatal(err)
	}
	source = filepath.Join(t.TempDir(), "stacks")
	f.handlers[control.SourceListCommand] = func(json.RawMessage) any { return control.SourceListResult{} }
	ids := map[string]string{"alice": aliceIDs, "bob": "0:1300:1,1:400000:65536"}
	for _, u := range users {
		h := fakeHandlers{control.BackupEngineCommand: rootlessAnswer(t, ids[u], "/home/"+u), control.SourceListCommand: func(json.RawMessage) any {
			if u != "alice" {
				return control.SourceListResult{}
			}
			return control.SourceListResult{Sources: []control.SourceStatus{{ID: "src-a", Path: source}}}
		}}
		for k, v := range f.handlers {
			if h[k] == nil {
				h[k] = v
			}
		}
		serveFake(t, eps[u], h)
	}
	return f, source
}

func TestStackImportTakesTheOnlyRootlessEngine(t *testing.T) {
	f, source := rootlessFixture(t, "alice")
	code, out, errOut := f.run(t, "--confirm", "--yes", "--output", "json")
	if code != 0 || decode(t, out)["engine"] != "rootless:alice" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if len(f.args) != 4 || f.args[3] != hostchange.StackImportEngine+"rootless:alice" {
		t.Errorf("args = %q", f.args)
	}
	for _, want := range []string{"rootless engine of alice", "user IDs " + aliceIDs + " instead of 0:1000:1,1:100000:65536", "full control over the engine and everything its user has"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("%q is missing in %q", want, errOut)
		}
	}
	f.folder = ""
	if code, _, errOut := f.run(t, "--into", "src-a", "--confirm", "--yes"); code != 0 || !slices.Equal(f.args[3:], []string{"into=" + source, "engine=rootless:alice"}) {
		t.Errorf("into a source: code %d, args %q, stderr %q", code, f.args, errOut)
	}
}

func TestStackImportNeedsTheRightRootlessEngine(t *testing.T) {
	f, _ := rootlessFixture(t, "alice", "bob")
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"several engines":     {nil, "rootless:alice, rootless:bob"},
		"the system engine":   {[]string{"--engine", "system"}, "goes only into a rootless engine"},
		"no such engine":      {[]string{"--engine", "rootless:carol"}, "no deploy service is set up"},
		"with enable-deploy":  {[]string{"--engine", "rootless:alice", "--enable-deploy"}, "deploy-service setup --rootless"},
		"an engine of no one": {[]string{"--engine", "podman"}, "not known"},
	} {
		if code, _, errOut := f.run(t, append(tc.args, "--confirm", "--yes")...); code == 0 || f.args != nil || !strings.Contains(errOut, tc.want) {
			t.Errorf("%s: code %d, args %q, stderr %q", name, code, f.args, errOut)
		}
	}
	if code, _, errOut := f.run(t, "--engine", "rootless:bob", "--confirm", "--yes"); code != 0 || f.args[3] != "engine=rootless:bob" {
		t.Errorf("a named engine: code %d, args %q, stderr %q", code, f.args, errOut)
	}
	if err := os.WriteFile(f.file, rootlessArchive(t, f.pass, 33), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := f.run(t, "--engine", "rootless:bob", "--confirm", "--yes"); code == 0 || f.args != nil || !strings.Contains(errOut, "the user ID 33 is outside the range") || !strings.Contains(errOut, "for example stack") {
		t.Errorf("a number of the host: code %d, stderr %q", code, errOut)
	}
	if err := os.WriteFile(f.file, testArchive(t, f.pass), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := f.run(t, "--engine", "rootless:bob", "--confirm", "--yes"); code == 0 || !strings.Contains(errOut, "goes only into the system engine") {
		t.Errorf("a stack of the system engine: code %d, stderr %q", code, errOut)
	}
}

func TestStackImportSaysHowToGetARootlessEngine(t *testing.T) {
	f, _ := rootlessFixture(t)
	code, _, errOut := f.run(t, "--confirm", "--yes")
	if code == 0 || f.args != nil || !strings.Contains(errOut, "no rootless engine of this host has a deploy service") || !strings.Contains(errOut, "rootless engine of bob has no deploy service yet") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}

func TestTheStepsOfAnImportReachOnlyTheEngineOfTheStack(t *testing.T) {
	f, _ := rootlessFixture(t, "alice")
	s := stackImporter{}
	ctx, eng, err := s.Engine(t.Context(), "rootless:alice")
	if err != nil || eng.User != "alice" || eng.IDs.UID.Arg() != aliceIDs || eng.Volumes != "/home/alice/.local/share/docker/volumes" {
		t.Fatalf("%+v, %v", eng, err)
	}
	if targetOf(ctx).id() != "rootless:alice" {
		t.Error("the steps on the host are for another engine")
	}
	f.handlers[control.StackImportCheckCommand] = func(json.RawMessage) any { t.Error("the system engine was asked"); return nil }
	p, err := newEngineBackend().StackImportPreview(context.Background(), f.file, f.pass, f.folder, "")
	if err != nil || !p.CanImport() || p.Engine != "rootless:alice" {
		t.Fatalf("%+v, %v", p.Blocks, err)
	}
	r := hostchange.StackImportRequest{File: f.file, Folder: f.folder, SHA256: p.SHA256, Engine: "rootless:alice"}
	if err := s.Check(ctx, r, f.pass, true); err != nil {
		t.Error(err)
	}
	r.Engine = ""
	if err := s.Check(t.Context(), r, f.pass, true); err == nil || !strings.Contains(err.Error(), "goes only into a rootless engine") {
		t.Errorf("without an engine: %v", err)
	}
}

func TestStackExportFindsTheRootlessEngineOfTheStack(t *testing.T) {
	f := newStackExportFixture(t, func(pass string) string { return pass[len(pass)-4:] })
	d := useFolderHost(t)
	eps := engineHost(t, d, "alice")
	startFakeService(t, fakeHandlers{control.StatusCommand: statusWith(nil, "other")})
	useEngineAccounts(t)
	ids := aliceIDs
	serveFake(t, eps["alice"], fakeHandlers{control.StatusCommand: statusWith(nil, "shop"), control.BackupEngineCommand: func(r json.RawMessage) any { return rootlessAnswer(t, ids, "/home/alice")(r) }})
	src := filepath.Join(t.TempDir(), "shop")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	prepareExport = func(ctx context.Context, r hostchange.StackExportRequest, _ bool) (control.StackExportParts, error) {
		if r.Engine != "rootless:alice" || r.Rootless == nil || targetOf(ctx).id() != r.Engine {
			t.Errorf("%+v reaches %s", r, targetOf(ctx).id())
		}
		return control.StackExportParts{Source: src, DumpDir: "/d"}, nil
	}
	// The folder belongs to whoever runs the test, not to alice, as one of root would.
	code, _, errOut := run(t, "stack", "export", "shop", "/srv/shop.tar.age", "--confirm")
	if code == 0 || f.input != nil || strings.Contains(errOut, f.passphrase) || !strings.Contains(errOut, "is outside the range") || !strings.Contains(errOut, "for example stack") {
		t.Errorf("a file of another account: code %d, stderr %q", code, errOut)
	}
	ids = "0:0:4294967295"
	if code, _, errOut := run(t, "stack", "export", "shop", "/srv/shop.tar.age", "--confirm"); code == 0 || !strings.Contains(errOut, "cannot be used") {
		t.Errorf("IDs of the host: code %d, stderr %q", code, errOut)
	}
	if code, _, _ := run(t, "stack", "export", "shop", "/srv/shop.tar.age"); code != 2 || !slices.Equal(f.args, []string{"shop", "/srv/shop.tar.age", "engine=rootless:alice"}) {
		t.Errorf("code %d, args %q", code, f.args)
	}
}

func TestTheArchiveOfARootlessStackNamesItsRange(t *testing.T) {
	ids := engineMap(t, aliceIDs)
	r := hostchange.StackExportRequest{Stack: "shop", Engine: "rootless:alice", Rootless: &hostchange.RootlessEngine{User: "alice", IDs: ownermap.Namespace{UID: ids, GID: ids}}}
	c := exportContent(control.StackExportParts{Check: control.StackMoveCheckResult{Engine: "system"}}, r)
	if c.Manifest.Engine != "rootless:alice" || c.Rootless == nil || !c.Rootless.UID.Equal(ids) {
		t.Errorf("%+v", c)
	}
	if err := stackarchive.Write(context.Background(), io.Discard, "x", c); err == nil {
		t.Error("an archive without a stack folder was written")
	}
}
