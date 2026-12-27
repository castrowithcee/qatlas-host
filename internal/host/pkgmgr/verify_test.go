package pkgmgr

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func md5Of(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }
func shaOf(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func program(content string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(content), Mode: 0o755, ModTime: now}
}

func TestTheOutputOfTheToolsNamesWhatToLookAt(t *testing.T) {
	for file, want := range map[string][]string{
		"debian-verify.txt": {"+/bin/ls", "+/usr/bin/du", "+/usr/bin/id", "/usr/bin/nl", "/usr/bin/find", "+/bin/ps", "+/lib/x86_64-linux-gnu/libbz2.so.1.0.4"},
		"rocky9-verify.txt": {"+/usr/lib/os-release", "/", "+/usr/lib64/libform.so.6", "+/usr/bin/awk", "/usr/bin/du", "+/usr/bin/id", "+/usr/bin/ls",
			"/usr/bin/nl", "+/usr/bin/sum", "/usr/bin/tail", "/usr/bin/tr", "/usr/bin/who", "+/usr/bin/find", "/usr/bin/newgidmap", "+/usr/bin/ps",
			"/usr/bin/uptime", "/usr/bin/sudo", "/var/lib/selinux/targeted/active/commit_num"},
		"rocky10-verify.txt": {"+/usr/lib/os-release", "/", "+/usr/lib64/libform.so.6", "/usr/bin/du", "+/usr/bin/id", "+/usr/bin/ls", "/usr/bin/who",
			"+/etc/mtab", "+/usr/bin/awk", "+/usr/bin/ps"},
	} {
		data, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range readSuspects(data) {
			if s.told {
				s.path = "+" + s.path
			}
			got = append(got, s.path)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q\nwant %q", file, got, want)
		}
	}
}

func TestOnlyProgramsLibrariesAndKernelModulesCount(t *testing.T) {
	const plain, run, folder = fs.FileMode(0o644), fs.FileMode(0o755), fs.ModeDir | 0o755
	for _, tc := range []struct {
		path string
		mode fs.FileMode
		want bool
	}{
		{"/usr/bin/ls", plain, true}, {"/sbin/init", run, true}, {"/usr/libexec/x/y", plain, true}, {"/usr/bin/who", folder, true},
		{"/usr/lib/x86_64-linux-gnu/libc.so.6", plain, true}, {"/usr/lib64/security/pam_unix.so", plain, true}, {"/lib/libz.so", plain, true},
		{"/usr/lib/modules/6.1/kernel/fs/x.ko.xz", plain, true}, {"/usr/lib/modules/6.1/modules.dep", plain, false}, {"/boot/vmlinuz-6.1", plain, true},
		{"/usr/lib/openssh/sftp-server", run, true}, {"/usr/lib/openssh/sftp-server", fs.ModeSymlink | 0o777, true}, {"/usr/lib/python3/x.py", plain, true},
		{"/usr/lib/python3/__pycache__/x.pyc", run, false}, {"/usr/lib/os-release", plain, false}, {"/usr/lib/systemd/system/x.service", plain, false},
		{"/opt/tool/run", run, true}, {"/opt/tool/README", plain, false}, {"/boot/efi/EFI/x/BOOT.CSV", run, false}, {"/boot/efi/EFI/x/shimx64.efi", run, true},
		{"/usr/share/doc/x/copyright", fs.ModeSymlink | 0o777, false}, {"/usr/share/x/run", run, true}, {"/etc/init.d/x", run, false}, {"/var/lib/x/run", run, false},
		{"/usr/bin/../../etc/x", run, false},
	} {
		if got := isProgram(tc.path, tc.mode); got != tc.want {
			t.Errorf("%s with %v: %v, want %v", tc.path, tc.mode, got, tc.want)
		}
	}
}

// tool answers the questions of a comparison: answers holds the output by the last argument that is no package.
func tool(asked *[]string, out, stderr string, code int) VerifyTool {
	return func(_ context.Context, name string, args ...string) ([]byte, []byte, int, error) {
		*asked = append(*asked, name+" "+strings.Join(args, " "))
		return []byte(out), []byte(stderr), code, nil
	}
}

func verify(t *testing.T, fsys fs.FS, run VerifyTool) (Verification, []string, error) {
	t.Helper()
	v, err := VerifyPrograms(context.Background(), Env{FS: fsys}, run)
	var got []string
	for _, c := range v.Changed {
		if c.SHA256 == "" {
			t.Errorf("%s has no checksum", c.Path)
		}
		got = append(got, c.Package+" "+c.Path)
	}
	return v, got, err
}

// verifyHost is an invented Debian host with a merged /usr whose files are as their packages brought them.
func verifyHost() fstest.MapFS {
	return fstest.MapFS{
		"etc/os-release": text("ID=debian"), "bin": link("usr/bin"), "lib": link("usr/lib"),
		"usr/bin/ls": program("ls"), "usr/bin/find": program("find"), "usr/bin/tool": program("tool"), "usr/lib/demo.so.1": text("demo"),
		"usr/bin/raw": program("raw"), "etc/demo.conf": text("demo"),
		"var/lib/dpkg/info/demo-core.list":         text("/bin/ls", "/usr/bin/find", "/etc/demo.conf"),
		"var/lib/dpkg/info/demo-core.md5sums":      text(md5Of("ls")+"  bin/ls", md5Of("find")+"  usr/bin/find"),
		"var/lib/dpkg/info/demo-lib:amd64.list":    text("/lib/demo.so.1", "/usr/bin/tool"),
		"var/lib/dpkg/info/demo-lib:amd64.md5sums": text(md5Of("demo\n")+"  lib/demo.so.1", md5Of("tool")+"  usr/bin/tool"),
		"var/lib/dpkg/info/demo-raw.list":          text("/usr", "/usr/bin", "/usr/bin/raw"),
		"var/lib/dpkg/info/demo-gone.list":         text("/usr/bin/raw"),
		"var/lib/dpkg/status": text("Package: demo-core", "Status: install ok installed", "Conffiles:", " /etc/demo.conf "+sumA, "",
			"Package: demo-lib", "Status: install ok installed", "", "Package: demo-raw", "Status: hold ok installed", "",
			"Package: demo-gone", "Status: deinstall ok config-files"),
	}
}

func TestDpkgVerifyReportsChangedContentOnly(t *testing.T) {
	host := verifyHost()
	host["usr/bin/ls"], host["usr/bin/find"], host["opt/find"] = program("evil"), link("../../opt/find"), program("find")
	host["etc/demo.conf"] = text("changed")
	delete(host, "usr/lib/demo.so.1")
	var asked []string
	// The tool ran before an update that brought the tool back; a missing library does not count.
	v, got, err := verify(t, host, tool(&asked, "??5?????? c /etc/demo.conf\n??5??????   /bin/ls\n?M.??????   /usr/bin/find\n??5??????   /usr/bin/tool\nmissing     /lib/demo.so.1\n", "", 0))
	if want := []string{"demo-core /usr/bin/find", "demo-core /usr/bin/ls"}; err != nil || !slices.Equal(got, want) || !v.Complete() {
		t.Fatalf("changed %q, %v, %+v; want %q", got, err, v, want)
	}
	if v.Changed[1].SHA256 != shaOf("evil") || v.Compared != 4 || v.WithoutSums != 1 || len(asked) != 1 || asked[0] != "dpkg --verify" {
		t.Errorf("%+v, asked %q", v, asked)
	}
	// The mark of a link covers the program it leads to.
	before := v.Changed[0].SHA256
	host["opt/find"] = program("evil")
	if v, _, _ = verify(t, host, tool(&asked, "?M5??????   /usr/bin/find\n", "", 1)); v.Changed[0].SHA256 == before {
		t.Error("the content behind a link does not change its checksum")
	}
}

func TestDpkgNeverOpensWhatStopsIt(t *testing.T) {
	host := verifyHost()
	delete(host, "usr/bin/find")
	host["usr/bin/find/x"], host["usr/bin/ls"] = text("x"), program("evil")
	var asked []string
	v, got, err := verify(t, host, tool(&asked, "", "", 0))
	if want := []string{"demo-core /usr/bin/find", "demo-core /usr/bin/ls"}; err != nil || !slices.Equal(got, want) || !v.Complete() {
		t.Errorf("changed %q, %v, %+v; want %q", got, err, v, want)
	}
	if len(asked) != 1 || asked[0] != "dpkg --verify demo-lib:amd64 demo-raw" {
		t.Errorf("asked %q", asked)
	}
	host = verifyHost()
	delete(host, "etc/demo.conf")
	host["etc/demo.conf/x"] = text("x")
	asked = nil
	_, _, _ = verify(t, host, tool(&asked, "", "", 0))
	if len(asked) != 1 || strings.Contains(asked[0], "demo-core") {
		t.Errorf("a folder in the place of a configuration file: asked %q", asked)
	}
}

func TestADamagedDatabaseIsNeverAGoodResult(t *testing.T) {
	var database *DatabaseError
	for name, tc := range map[string]struct {
		change       func(fstest.MapFS)
		out, stderr  string
		code, issues int
	}{
		"empty":   {change: func(h fstest.MapFS) { h["var/lib/dpkg/status"] = text("") }},
		"missing": {change: func(h fstest.MapFS) { delete(h, "var/lib/dpkg/status") }},
		"cut":     {change: func(h fstest.MapFS) { h["var/lib/dpkg/status"] = text("Package: demo-core") }},
		"no sums": {change: func(h fstest.MapFS) {
			delete(h, "var/lib/dpkg/info/demo-core.md5sums")
			delete(h, "var/lib/dpkg/info/demo-lib:amd64.md5sums")
		}},
		"tool ends": {code: 2, stderr: "dpkg: error: parsing file", out: "??5??????   /bin/ls\n", issues: 1},
		"tool dies": {code: 127},
	} {
		host := verifyHost()
		host["usr/bin/ls"] = program("evil")
		if tc.change != nil {
			tc.change(host)
		}
		var asked []string
		if _, got, err := verify(t, host, tool(&asked, tc.out, tc.stderr, tc.code)); !errors.As(err, &database) || len(got) != tc.issues {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	var asked []string
	if v, _, err := verify(t, verifyHost(), tool(&asked, "", "dpkg: warning: files list file missing", 0)); err != nil || v.Complete() {
		t.Errorf("a complaint of the tool: %+v, %v", v, err)
	}
	if _, err := VerifyPrograms(context.Background(), Env{FS: fstest.MapFS{}}, nil); !errors.Is(err, ErrUnsupported) {
		t.Errorf("without a package manager: %v", err)
	}
}

func rpmVerifyHost() (fstest.MapFS, string) {
	line := func(pkg, sum, path string) string { return pkg + "\t" + sum + "\t" + path + "\n" }
	files := line("demo", shaOf("ls"), "/usr/bin/ls") + line("demo", shaOf("tail"), "/usr/bin/tail") + line("demo", shaOf("id"), "/usr/bin/id") +
		line("demo", "", "/usr/lib64/demo.so.1") + line("demo", "", "/usr/lib/demo") + line("demo", shaOf("who"), "/usr/bin/who") + line("gawk", "", "/usr/bin/awk") +
		line("demo", shaOf("conf"), "/etc/demo.conf")
	return fstest.MapFS{"etc/os-release": text(`ID="rocky"`, `ID_LIKE="rhel"`), "usr/bin/ls": program("evil"), "usr/bin/tail": program("tail"),
		"usr/bin/id": link("true"), "usr/bin/true": program("true"), "usr/lib64/demo.so.1": link("/tmp/evil"), "usr/lib/demo/x": text("x"),
		"usr/bin/who/x": text("x"), "usr/bin/awk": program("evil")}, files
}

func rpmTool(asked *[]string, files, out, stderr string, code int) VerifyTool {
	return func(_ context.Context, name string, args ...string) ([]byte, []byte, int, error) {
		*asked = append(*asked, name+" "+args[0])
		if args[0] == "-qa" {
			return []byte(files), nil, 0, nil
		}
		return []byte(out), []byte(stderr), code, nil
	}
}

func rpmEnv(host fs.FS, files string) Env {
	return Env{FS: host, Run: func(context.Context, string, ...string) ([]byte, error) { return []byte(files), nil }}
}

func TestRpmVerifyReportsChangedContentOnly(t *testing.T) {
	host, files := rpmVerifyHost()
	out := "S.5....T.    /usr/bin/ls\n.M.......    /usr/bin/tail\n....L....    /usr/bin/id\n....L....    /usr/lib64/demo.so.1\n.M.......    /usr/lib/demo\n" +
		".M.......    /usr/bin/who\nSM5....T.    /usr/bin/awk\nS.5....T.  c /etc/demo.conf\nmissing     /usr/bin/df\n"
	var asked []string
	v, err := VerifyPrograms(context.Background(), rpmEnv(host, files), rpmTool(&asked, files, out, "", 1))
	var got []string
	for _, c := range v.Changed {
		got = append(got, c.Package+" "+c.Path)
	}
	want := []string{"gawk /usr/bin/awk", "demo /usr/bin/id", "demo /usr/bin/ls", "demo /usr/bin/who", "demo /usr/lib64/demo.so.1"}
	if err != nil || !slices.Equal(got, want) || v.Compared != 4 || !v.Complete() {
		t.Errorf("changed %q, %v, %+v; want %q", got, err, v, want)
	}
	if !slices.Equal(asked, []string{"rpm -qa", "rpm -Va"}) {
		t.Errorf("asked %q", asked)
	}
}

// rpm ends with 0 on a database it cannot read, and names no package without a database.
func TestADamagedRpmDatabaseIsNeverAGoodResult(t *testing.T) {
	host, files := rpmVerifyHost()
	var asked []string
	var database *DatabaseError
	for name, run := range map[string]VerifyTool{
		"damaged": rpmTool(&asked, files, "", "error: SELECT hnum, blob FROM 'Packages': 11: database disk image is malformed", 0),
		"missing": rpmTool(&asked, "", "", "", 0),
	} {
		if v, err := VerifyPrograms(context.Background(), rpmEnv(host, files), run); !errors.As(err, &database) || len(v.Changed) != 0 {
			t.Errorf("%s: %+v, %v", name, v, err)
		}
	}
}

func TestAProgramNobodyCanReadLeavesTheResultIncomplete(t *testing.T) {
	host := unreadable{verifyHost(), "usr/bin/ls"}
	var asked []string
	v, got, err := verify(t, host, tool(&asked, "?????????   /bin/ls\n", "", 0))
	if err != nil || v.Unread != 1 || v.Complete() || len(got) != 0 {
		t.Errorf("%+v, %v", v, err)
	}
}

type unreadable struct {
	fstest.MapFS
	name string
}

func (u unreadable) Open(name string) (fs.File, error) {
	if name == u.name {
		return nil, fs.ErrPermission
	}
	return u.MapFS.Open(name)
}

func TestTheRealToolIsRunAndEnded(t *testing.T) {
	out, stderr, code, err := RunVerifyTool(context.Background(), "sh", "-c", "echo out; echo complaint >&2; exit 1")
	if string(out) != "out\n" || string(stderr) != "complaint\n" || code != 1 || err != nil {
		t.Errorf("%q, %q, %d, %v", out, stderr, code, err)
	}
	if _, _, _, err := RunVerifyTool(context.Background(), "sh", "-c", "kill -9 $$"); err == nil {
		t.Error("a tool that was killed counts as ended")
	}
	if _, _, code, err := RunVerifyTool(context.Background(), "/nonexistent/tool"); err == nil || code != -1 {
		t.Errorf("a missing tool: %d, %v", code, err)
	}
}
