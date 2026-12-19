package stackimport

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/stackarchive"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// item is one entry of a synthetic archive; without a type it is a file.
type item struct {
	name, data, link string
	typ              byte
	uid, gid         int
	acl              string
}

func dir(name string) item         { return item{name: name + "/", typ: tar.TypeDir} }
func symlink(name, to string) item { return item{name: name, link: to, typ: tar.TypeSymlink} }

func testManifest() stackarchive.Manifest {
	return stackarchive.Manifest{Format: 1, Version: "1.2.3", Created: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Stack: "shop", Project: "shop", Engine: "system",
		Architecture: "linux/amd64", Stopped: true, Folders: []string{"data"},
		Volumes: []stackarchive.Volume{{Key: "pgdata", Name: "shop_pgdata"}, {Key: "later", Name: "shop_later", Missing: true}},
		Dumps: []stackarchive.Dump{{Service: "db", Kind: "postgresql", File: "db.sql"}, {Service: "cache", Kind: "redis", Skipped: "does not run"},
			{Kind: "command", File: "command.out"}}}
}

const testCompose = "services:\n  db:\n    image: postgres:16\n    volumes: [\"pgdata:/var/lib/postgresql/data\", \"./data:/data\"]\nvolumes:\n  pgdata:\n  later:\n"

func content(compose string, more ...item) []item {
	return append([]item{dir("stack"), {name: "stack/compose.yaml", data: compose}, dir("stack/data"), {name: "stack/data/rows", data: "rows"},
		dir("volumes/pgdata"), {name: "volumes/pgdata/f", data: "v"}, {name: "dumps/db.sql", data: "select 1;"}, {name: "dumps/command.out", data: "out"}}, more...)
}

func newPassphrase(t *testing.T) string {
	t.Helper()
	p, err := backuptarget.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// archive encrypts the tar of m and the items as an attacker could, without any check of the export.
func archive(t *testing.T, m any, pass string, items []item) []byte {
	t.Helper()
	data, err := json.Marshal(m)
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
	for _, it := range append([]item{{name: "manifest.json", data: string(data)}}, items...) {
		h := &tar.Header{Name: it.name, Linkname: it.link, Typeflag: it.typ, Mode: 0o644, Size: int64(len(it.data)), Format: tar.FormatPAX, Uid: it.uid, Gid: it.gid}
		if it.acl != "" {
			h.PAXRecords = map[string]string{"SCHILY.acl.access": it.acl}
		}
		if it.typ == tar.TypeDir {
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(it.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), enc.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// read writes the archive and reads its preview; nothing of the stack may be left on the disk.
func read(t *testing.T, data []byte, pass, folder string) (Preview, error) {
	t.Helper()
	file, tmp := filepath.Join(t.TempDir(), "shop.tar.age"), t.TempDir()
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Read(context.Background(), Options{File: file, Passphrase: pass, Folder: folder, TempDir: tmp})
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("the private folder is left: %v", left)
	}
	return p, err
}

func previewOf(t *testing.T, m stackarchive.Manifest, items []item) Preview {
	t.Helper()
	pass := newPassphrase(t)
	p, err := read(t, archive(t, m, pass, items), pass, filepath.Join(t.TempDir(), "shop"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func codes(p Preview) []string {
	var out []string
	for _, b := range p.Blocks {
		out = append(out, b.Code)
	}
	return out
}

func TestPreviewNamesWhatTheArchiveHolds(t *testing.T) {
	m := testManifest()
	m.Omitted, m.Routes = []string{"stack/data/pipe"}, []stackarchive.Route{{Domain: "shop.example.test", Service: "db"}}
	p := previewOf(t, m, content(testCompose))
	if len(p.Blocks) != 0 || p.Stack != "shop" || !p.Stopped || p.Version != "1.2.3" || len(p.SHA256) != 64 || p.Bytes == 0 {
		t.Fatalf("preview = %+v", p)
	}
	if len(p.Volumes) != 2 || len(p.Routes) != 1 || len(p.Omitted) != 1 {
		t.Errorf("lists = %+v", p)
	}
	want := []Dump{{Service: "db", Kind: "postgresql", File: "db.sql", Load: true}, {Service: "cache", Kind: "redis", Reason: "does not run"},
		{Kind: "command", File: "command.out", Reason: p.Dumps[2].Reason}}
	if !slices.Equal(p.LoadServices(), []string{"db"}) || !slices.Equal(p.Dumps, want) || p.Dumps[2].Reason == "" {
		t.Errorf("dumps = %+v", p.Dumps)
	}
}

func TestPreviewShowsTheCommandsButNoSecret(t *testing.T) {
	secret := rand(t)
	p := previewOf(t, testManifest(), content(testCompose, item{name: "stack/secrets.env", data: "DB_PASSWORD=" + secret + "\n"},
		item{name: "settings.yaml", data: "version: 2\nbackup:\n  volumes: [pgdata]\n  command: [pg_dump, \"--password=" + secret + "\", \"a\\nb\"]\n"}))
	if len(p.Commands) != 1 || !slices.Equal(p.Commands[0].Words, []string{"pg_dump", "--password=[redacted]", `a\nb`}) {
		t.Errorf("commands = %+v", p.Commands)
	}
	if len(p.NotChecked) != 1 || p.NotChecked[0].What != "backup.command" {
		t.Errorf("a hidden word is not named: %+v", p.NotChecked)
	}
	out, err := json.Marshal(p)
	if err != nil || strings.Contains(string(out), secret) || strings.Contains(string(out), "null") {
		t.Errorf("json = %s, %v", out, err)
	}
}

func TestThePreviewNeedsTheCheckOfTheHost(t *testing.T) {
	p := previewOf(t, testManifest(), content(testCompose))
	a := p.CheckArgs()
	if !slices.Equal(a.Volumes, []string{"shop_later", "shop_pgdata"}) || !slices.Equal(a.Images, []string{"postgres:16"}) || a.Folder != p.Folder {
		t.Errorf("check = %+v", a)
	}
	if p.CanImport() {
		t.Error("an import without the check of the host")
	}
	for name, c := range map[string]struct {
		res  control.StackImportCheckResult
		want bool
	}{
		"a free host": {control.StackImportCheckResult{Images: []control.StackImportImage{{Image: "postgres:16", State: control.ImageLocal}}}, true},
		"a note":      {control.StackImportCheckResult{NotChecked: []control.StackMoveUnchecked{{What: "image x"}}}, true},
		"a conflict":  {control.StackImportCheckResult{Conflicts: []control.StackMoveIssue{{Code: control.StackImportVolume}}}, false},
		"no answer":   {control.StackImportCheckResult{NotChecked: []control.StackMoveUnchecked{{What: "engine", Blocker: true}}}, false},
	} {
		if got := p.AddCheck(c.res); got.CanImport() != c.want || len(got.Images) != len(c.res.Images) || len(p.Blocks) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestUnpackWritesTheWholeArchiveAndAnswersThePreview(t *testing.T) {
	pass, m := newPassphrase(t), testManifest()
	m.Versioned = []string{"compose.yaml"}
	file, dest := filepath.Join(t.TempDir(), "shop.tar.age"), t.TempDir()
	items := content(testCompose, item{name: "stack/secrets.env", data: "B=2\n"}, item{name: "settings.yaml", data: "version: 2\n"}, item{name: "stack/big", data: strings.Repeat("x", stacks.MaxFileSize+1)},
		symlink("stack/link", "data/rows"), item{name: "stack/same.yaml", link: "stack/compose.yaml", typ: tar.TypeLink})
	if err := os.WriteFile(file, archive(t, m, pass, items), 0o600); err != nil {
		t.Fatal(err)
	}
	o := Options{File: file, Passphrase: pass, Folder: filepath.Join(t.TempDir(), "shop"), TempDir: t.TempDir()}
	owners := map[string]int{}
	u := backuptarget.Unpack{Dest: dest, Chown: func(name string, uid, _ int) error { owners[name] = uid; return nil }}
	p, err := Unpack(context.Background(), o, u)
	if err != nil || len(p.Blocks) != 0 || !slices.Equal(p.Versioned, m.Versioned) || len(owners) == 0 {
		t.Fatalf("%+v, %v", p, err)
	}
	for name, want := range map[string]int{"stack/compose.yaml": len(testCompose), "stack/same.yaml": len(testCompose), "stack/secrets.env": 4, "stack/data/rows": 4, "stack/big": stacks.MaxFileSize + 1,
		"volumes/pgdata/f": 1, "dumps/db.sql": 9, "settings.yaml": 11} {
		if b, err := os.ReadFile(filepath.Join(dest, name)); err != nil || len(b) != want {
			t.Errorf("%s: %d bytes, %v", name, len(b), err)
		}
	}
	if to, err := os.Readlink(filepath.Join(dest, "stack/link")); err != nil || to != "data/rows" {
		t.Errorf("link: %q, %v", to, err)
	}
	if plain, err := Read(context.Background(), o); err != nil || plain.SHA256 != p.SHA256 || plain.Bytes != p.Bytes {
		t.Errorf("the preview differs: %+v, %v", plain, err)
	}
}

// What the export writes, the import takes.
func TestReadTakesAnArchiveOfTheExport(t *testing.T) {
	root, pass := t.TempDir(), newPassphrase(t)
	for name, body := range map[string]string{"src/shop/compose.yaml": testCompose, "src/shop/.env": "A=1\n", "src/shop/secrets.env": "B=2\n", "src/shop/data/rows": "rows",
		"src/shop/.git/config": "x", "src/.qatlas/qhost/shop.yaml": "version: 2\n", "vol/f": "v", "dumps/db.sql": "select 1;", "dumps/command.out": "out"} {
		name = filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(body), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.Link(filepath.Join(root, "src/shop/compose.yaml"), filepath.Join(root, "src/shop/same.yaml")), os.Symlink("rows", filepath.Join(root, "src/shop/data/link"))); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	c := stackarchive.Content{Manifest: testManifest(), Source: filepath.Join(root, "src"), StackDir: "shop", Settings: ".qatlas/qhost/shop.yaml",
		Volumes: map[string]string{"pgdata": filepath.Join(root, "vol")}, Dumps: filepath.Join(root, "dumps")}
	if err := stackarchive.Write(context.Background(), &b, pass, c); err != nil {
		t.Fatal(err)
	}
	p, err := read(t, b.Bytes(), pass, filepath.Join(root, "shop"))
	if err != nil || len(p.Blocks) != 0 || len(p.NotChecked) != 0 || p.Bytes == 0 {
		t.Fatalf("preview = %+v, %v", p, err)
	}
}

func rand(t *testing.T) string { return strings.ReplaceAll(newPassphrase(t), "-", "") }

func TestReadRefusesAnArchiveThatIsNotSafe(t *testing.T) {
	long := strings.Repeat("x", 300)
	for name, more := range map[string][]item{
		"a name with ..":         {{name: "stack/../../etc/x", data: "x"}},
		"a file below a link":    {symlink("stack/l", "/etc"), {name: "stack/l/x", data: "x"}},
		"a device":               {{name: "stack/dev", typ: tar.TypeChar}},
		"a pipe":                 {{name: "stack/pipe", typ: tar.TypeFifo}},
		"a long name":            {{name: "stack/" + long, data: "x"}},
		"a file twice":           {{name: "stack/compose.yaml", data: "services: {}\n"}},
		"a repository":           {{name: "stack/.git/config", data: "x"}},
		"settings of its own":    {{name: "stack/.qatlas/qhost/shop.yaml", data: "x"}},
		"a link to the settings": {symlink("stack/.qatlas", "/etc")},
		"another volume":         {dir("volumes/other")},
		"a missing volume":       {dir("volumes/later")},
		"another dump":           {{name: "dumps/more.sql", data: "x"}},
		"a link as a dump":       {symlink("dumps/db.sql", "/etc/passwd")},
		"a link as the settings": {symlink("settings.yaml", "/etc/passwd")},
		"another top":            {{name: "etc/passwd", data: "x"}},
		"a second manifest":      {{name: "manifest.json", data: "{}"}},
	} {
		pass := newPassphrase(t)
		if p, err := read(t, archive(t, testManifest(), pass, content(testCompose, more...)), pass, "/srv/shop"); err == nil {
			t.Errorf("%s was taken: %+v", name, p)
		}
	}
	pass := newPassphrase(t)
	for name, items := range map[string][]item{"no stack": content(testCompose)[4:], "no volume": content(testCompose)[:4], "no dump": content(testCompose)[:6]} {
		if _, err := read(t, archive(t, testManifest(), pass, items), pass, "/srv/shop"); err == nil || !strings.Contains(err.Error(), "lacks") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReadRefusesAManifestThatLies(t *testing.T) {
	for name, change := range map[string]func(*stackarchive.Manifest){
		"stack":          func(m *stackarchive.Manifest) { m.Stack, m.Project = "../x", "../x" },
		"project":        func(m *stackarchive.Manifest) { m.Project = "other" },
		"folder":         func(m *stackarchive.Manifest) { m.Folders = []string{"../x"} },
		"whole folder":   func(m *stackarchive.Manifest) { m.Folders = []string{"."} },
		"volume key":     func(m *stackarchive.Manifest) { m.Volumes[0].Key = "../pgdata" },
		"volume name":    func(m *stackarchive.Manifest) { m.Volumes[0].Name = "../x" },
		"option as name": func(m *stackarchive.Manifest) { m.Volumes[1].Name = "--force" },
		"volume twice":   func(m *stackarchive.Manifest) { m.Volumes[1].Name = m.Volumes[0].Name },
		"key twice":      func(m *stackarchive.Manifest) { m.Volumes[1].Key = m.Volumes[0].Key },
		"dump file":      func(m *stackarchive.Manifest) { m.Dumps[0].File = "../db.sql" },
		"dump service":   func(m *stackarchive.Manifest) { m.Dumps[0].Service = "../db" },
		"other dump":     func(m *stackarchive.Manifest) { m.Dumps[0].Service = "web" },
		"format":         func(m *stackarchive.Manifest) { m.Format = 99 },
	} {
		m, pass := testManifest(), newPassphrase(t)
		change(&m)
		if p, err := read(t, archive(t, m, pass, content(testCompose)), pass, "/srv/shop"); err == nil {
			t.Errorf("%s was taken: %+v", name, p)
		}
	}
}

func TestReadTellsAWrongPassphraseAndACutFile(t *testing.T) {
	pass := newPassphrase(t)
	data := archive(t, testManifest(), pass, content(testCompose, item{name: "stack/big", data: strings.Repeat("x", 200000)}))
	if _, err := read(t, data, newPassphrase(t), "/srv/shop"); !errors.Is(err, stackarchive.ErrPassphrase) {
		t.Errorf("wrong passphrase: %v", err)
	}
	for _, n := range []int{len(data) - 1, len(data) / 2, 10} {
		if _, err := read(t, data[:n], pass, "/srv/shop"); err == nil {
			t.Errorf("an archive cut at %d was taken", n)
		}
	}
	if _, err := read(t, append(slices.Clone(data), 'x'), pass, "/srv/shop"); err == nil {
		t.Error("an archive with more behind it was taken")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	file := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(ctx, Options{File: file, Passphrase: pass, Folder: "/srv/shop", TempDir: t.TempDir()}); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled read: %v", err)
	}
	if err := os.Symlink(file, file+".link"); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(context.Background(), Options{File: file + ".link", Passphrase: pass, Folder: "/srv/shop"}); err == nil {
		t.Error("a link was followed")
	}
}

func TestPreviewNamesWhatTheStackMayDoOnTheHost(t *testing.T) {
	compose := "services:\n  db:\n    image: postgres:16\n    privileged: true\n    volumes: [\"pgdata:/d\", \"./data/out/not-there:/o\", \"/var/run/docker.sock:/s\", \"${HIDDEN}:/h\"]\n" +
		"    env_file: /etc/demo.env\ninclude: [more.yaml]\nvolumes:\n  pgdata:\n  later:\n  extra:\n"
	p := previewOf(t, testManifest(), content(compose, symlink("stack/data/out", "/etc"), item{name: "stack/secrets.env", data: "HIDDEN=/root/hidden-value\n"}))
	if len(p.Mounts) != 2 || p.Mounts[0] != (stacks.HostMount{Service: "db", Path: "./data/out/not-there", Target: "/etc/not-there"}) || !p.Mounts[1].Socket {
		t.Errorf("mounts = %+v", p.Mounts)
	}
	if !slices.Equal(p.Rights, []stacks.HostRight{{Service: "db", Key: "privileged", Value: "true"}}) || !slices.Equal(p.OutsideFiles, []string{"db: /etc/demo.env"}) {
		t.Errorf("rights = %+v, files = %q", p.Rights, p.OutsideFiles)
	}
	var what []string
	for _, n := range p.NotChecked {
		what = append(what, n.What)
		if strings.Contains(n.Reason, "hidden-value") {
			t.Errorf("a value of secrets.env is shown: %+v", n)
		}
	}
	if !slices.Equal(what, []string{"unresolved", "included-files", "volumes", "ports"}) {
		t.Errorf("not checked = %+v", p.NotChecked)
	}
	if !slices.Contains(p.CheckArgs().Volumes, "shop_extra") {
		t.Error("a volume the manifest does not name is not checked")
	}
}

// The preview never shows another stack than the one the import would start.
func TestPreviewBlocksWhatItCannotShow(t *testing.T) {
	big := strings.Repeat("#", stacks.MaxFileSize+1)
	hidden := []item{{name: "stack/docker-compose.yml", data: testCompose}}
	with := func(first item) []item {
		return append([]item{dir("stack"), first}, append(hidden, content(testCompose)[2:]...)...)
	}
	for name, c := range map[string]struct {
		items []item
		want  []string
	}{
		"no compose file":         {append([]item{dir("stack")}, content(testCompose)[2:]...), []string{BlockUnreadable}},
		"a large compose file":    {with(item{name: "stack/compose.yaml", data: big}), []string{BlockUnreadable}},
		"a link as compose file":  {with(symlink("stack/compose.yaml", "data/rows")), []string{BlockUnreadable}},
		"a folder in its place":   {with(dir("stack/compose.yaml")), []string{BlockUnreadable}},
		"a hard link to the data": {append(content(testCompose)[:1:1], append(append([]item{}, content(testCompose)[2:]...), item{name: "stack/compose.yaml", link: "stack/data/rows", typ: tar.TypeLink}, hidden[0])...), []string{BlockUnreadable}},
		"two documents":           {content(testCompose + "---\nname: other\n"), []string{BlockUnreadable}},
		"settings qhost refuses":  {content(testCompose, item{name: "settings.yaml", data: "unknown: 1\n"}), []string{BlockUnreadable}},
		"another project":         {content("name: other\n" + testCompose), []string{BlockProjectName}},
		"another volume name":     {content(testCompose[:len(testCompose)-len("  later:\n")] + "  later: {name: elsewhere}\n"), []string{BlockVolumeName}},
	} {
		if p := previewOf(t, testManifest(), c.items); !slices.Equal(codes(p), c.want) || p.Blocks[0].Fix == "" {
			t.Errorf("%s: %+v", name, p.Blocks)
		}
	}
}

func TestAHardLinkLeadsNowhereOutOfTheArchive(t *testing.T) {
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "compose.yaml"), []byte(testCompose), 0o600); err != nil {
		t.Fatal(err)
	}
	items := append([]item{dir("stack"), symlink("stack/l", out), {name: "stack/compose.yaml", link: "stack/l/compose.yaml", typ: tar.TypeLink}}, content(testCompose)[2:]...)
	if p := previewOf(t, testManifest(), items); !slices.Equal(codes(p), []string{BlockUnreadable}) {
		t.Errorf("a file of this host was read: %+v", p)
	}
	items = append([]item{dir("stack"), {name: "stack/base", data: testCompose}, {name: "stack/compose.yaml", link: "stack/base", typ: tar.TypeLink}}, content(testCompose)[2:]...)
	if p := previewOf(t, testManifest(), items); len(p.Blocks) != 0 {
		t.Errorf("a hard link in the stack: %+v", p.Blocks)
	}
}

func TestPreviewKeepsTheTopOfTheStackWithinLimits(t *testing.T) {
	d := newDefinitions(t.TempDir(), "shop")
	d.dir, d.files = t.TempDir(), maxDefinitions
	if err := d.put("sub/more.yaml", 1, strings.NewReader("x"), false); err != nil || d.skipped != 1 {
		t.Fatalf("a file in a folder: %v, %d skipped", err, d.skipped)
	}
	if err := d.put("compose.yaml", 1, strings.NewReader("x"), true); err != nil || d.skipped != 1 {
		t.Fatalf("a file at the top: %v, %d skipped", err, d.skipped)
	}
	d.files = 2 * maxDefinitions
	if d.put("compose.yml", 1, strings.NewReader("x"), true) == nil || d.link("l", "x", true) == nil {
		t.Error("the top of the stack has no limit")
	}
}

func TestPreviewBlocksTheFolderTheEngineAndTheSpace(t *testing.T) {
	pass := newPassphrase(t)
	m := testManifest()
	m.Engine = "rootless:example"
	data := archive(t, m, pass, content(testCompose))
	there := filepath.Join(t.TempDir(), "shop")
	if err := os.Mkdir(there, 0o755); err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string][]string{
		there:                               {BlockEngine, BlockFolderThere},
		"srv/shop":                          {BlockEngine, BlockFolder},
		"/srv/../shop":                      {BlockEngine, BlockFolder},
		filepath.Join(t.TempDir(), "other"): {BlockEngine, BlockProjectName},
	} {
		p, err := read(t, data, pass, folder)
		if err != nil || !slices.Equal(codes(p), want) {
			t.Errorf("%s: %+v, %v", folder, p.Blocks, err)
		}
	}
	p := Preview{Stack: "shop", Bytes: 1 << 62}
	if p.space(t.TempDir()); !slices.Equal(codes(p), []string{BlockSpace}) {
		t.Errorf("space: %+v", p.Blocks)
	}
}

func TestPreviewBlocksAMissingSystemPath(t *testing.T) {
	was := statHost
	t.Cleanup(func() { statHost = was })
	statHost = func(p string) (os.FileInfo, error) {
		if p == "/etc/localtime" {
			return nil, nil
		}
		return nil, fs.ErrNotExist
	}
	compose := "services:\n  app:\n    image: demo/app:1\n    volumes: [\"/etc/localtime:/a:ro\", \"/var/run/docker.sock:/s\"]\n"
	p := previewOf(t, testManifest(), content(compose))
	if len(p.Blocks) != 1 || p.Blocks[0].Code != BlockSystemPath || !slices.Equal(p.Blocks[0].Items, []string{"app: /var/run/docker.sock"}) {
		t.Fatalf("blocks = %+v", p.Blocks)
	}
	if len(p.Mounts) != 2 || !p.Mounts[1].Socket {
		t.Errorf("the socket is no longer named as a right: %+v", p.Mounts)
	}
	statHost = func(string) (os.FileInfo, error) { return nil, nil }
	if p := previewOf(t, testManifest(), content(compose)); len(p.Blocks) != 0 {
		t.Errorf("blocks = %+v", p.Blocks)
	}
}
