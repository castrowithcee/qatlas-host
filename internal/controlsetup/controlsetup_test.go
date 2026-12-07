package controlsetup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeHost is a host below a temporary root with the account files of an invented system. Run records the calls
// and, like the tools, makes the entries and the directory of the channel.
type fakeHost struct {
	Host
	t     *testing.T
	calls []string
}

func newFake(t *testing.T, passwd, group string) *fakeHost {
	t.Helper()
	f := &fakeHost{t: t}
	f.Host = Host{Root: t.TempDir(), Owner: os.Getuid(), Group: os.Getgid(), Run: f.run}
	f.put("/etc/passwd", "root:x:0:0:root:/root:/bin/bash\nqhost:x:990:990::/var/lib/qhost:/usr/sbin/nologin\n"+passwd)
	f.put("/etc/group", "root:x:0:\nqhost:x:990:example-admin\n"+group)
	for _, d := range []string{"/var/lib", "/usr/local/bin", "/etc/tmpfiles.d", "/run"} {
		if err := os.MkdirAll(f.path(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fakeHost) put(p, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path(p)), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.path(p), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeHost) run(_ context.Context, name string, args ...string) error {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	switch name {
	case "groupadd":
		f.append("/etc/group", control.StationGroup+":x:991:\n")
	case "useradd":
		f.append("/etc/passwd", control.StationUser+":x:991:991::"+control.StationHome+":"+control.StationShell+"\n")
	case "userdel", "groupdel":
	case "systemd-tmpfiles":
		return os.Mkdir(f.path(control.StationEndpoint().Dir), 0o750)
	}
	return nil
}

func (f *fakeHost) append(p, s string) {
	data, _ := os.ReadFile(f.path(p))
	f.put(p, string(data)+s)
}

const (
	goodUser  = "qhost-control:x:991:991::/var/lib/qhost-control:/usr/local/bin/qhost-control-shell\n"
	goodGroup = "qhost-control:x:991:\n"
)

func TestApplyMakesTheWholeSetupOnceWithFixedCommands(t *testing.T) {
	f := newFake(t, "", "")
	var undone int
	f.OnUndo = func(func(context.Context) error) { undone++ }
	made, err := f.Apply(context.Background())
	if err != nil || len(made) != 8 {
		t.Fatalf("made %q, %v", made, err)
	}
	want := []string{
		"groupadd --system qhost-control",
		"useradd --system --gid qhost-control --home-dir /var/lib/qhost-control --no-create-home --shell /usr/local/bin/qhost-control-shell --password * qhost-control",
		"systemd-tmpfiles --create /etc/tmpfiles.d/qhost-control.conf",
	}
	if !slices.Equal(f.calls, want) || undone != 3 {
		t.Errorf("calls = %q, undone %d", f.calls, undone)
	}
	if m, err := f.Missing(); err != nil || len(m) != 0 {
		t.Fatalf("missing %q, %v", m, err)
	}
	f.calls = nil
	if made, err := f.Apply(context.Background()); err != nil || len(made) != 0 || len(f.calls) != 0 {
		t.Fatalf("second run made %q, %q, %v", made, f.calls, err)
	}
	checkFiles(t, f)
}

func checkFiles(t *testing.T, f *fakeHost) {
	t.Helper()
	conf, _ := os.ReadFile(f.path(control.StationTmpfilesConf))
	if string(conf) != "d /run/qhost-control 2750 qhost qhost-control -\n" {
		t.Errorf("rule = %q", conf)
	}
	for p, mode := range map[string]os.FileMode{control.StationHome: 0o755 | os.ModeDir, filepath.Dir(control.StationKeysFile): 0o755 | os.ModeDir, control.StationKeysFile: 0o644} {
		if info, err := os.Lstat(f.path(p)); err != nil || info.Mode() != mode {
			t.Errorf("%s: %v, %v", p, info, err)
		}
	}
	if to, err := os.Readlink(f.path(control.StationShell)); err != nil || to != control.StationProgram {
		t.Errorf("shell link = %q, %v", to, err)
	}
}

func TestApplyKeepsTheStationsAndTheAccountOfAnEarlierRun(t *testing.T) {
	f := newFake(t, goodUser, goodGroup)
	f.put(control.StationKeysFile, "# the stations\n")
	if err := os.Chmod(f.path(control.StationKeysFile), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.HasPrefix(c, "useradd") || strings.HasPrefix(c, "groupadd") {
			t.Errorf("call %q", c)
		}
	}
	data, _ := os.ReadFile(f.path(control.StationKeysFile))
	info, _ := os.Lstat(f.path(control.StationKeysFile))
	if string(data) != "# the stations\n" || info.Mode().Perm() != 0o644 {
		t.Errorf("key file %q %v", data, info.Mode())
	}
}

func TestAnAccountThatIsNotAsExpectedIsNeverTakenOver(t *testing.T) {
	for name, c := range map[string]struct{ passwd, group string }{
		"regular uid":               {"qhost-control:x:1001:991::/var/lib/qhost-control:/usr/local/bin/qhost-control-shell\n", goodGroup},
		"uid root":                  {"qhost-control:x:0:991::/var/lib/qhost-control:/usr/local/bin/qhost-control-shell\n", goodGroup},
		"other group":               {"qhost-control:x:991:990::/var/lib/qhost-control:/usr/local/bin/qhost-control-shell\n", goodGroup},
		"no group":                  {goodUser, ""},
		"bash":                      {"qhost-control:x:991:991::/var/lib/qhost-control:/bin/bash\n", goodGroup},
		"nologin":                   {"qhost-control:x:991:991::/var/lib/qhost-control:/usr/sbin/nologin\n", goodGroup},
		"other home":                {"qhost-control:x:991:991::/home/qhost-control:/usr/local/bin/qhost-control-shell\n", goodGroup},
		"in another group":          {goodUser, goodGroup + "docker:x:998:qhost-control\n"},
		"group has member":          {goodUser, "qhost-control:x:991:example-admin\n"},
		"group only, with a member": {"", "qhost-control:x:991:example-admin\n"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, c.passwd, c.group)
			if made, err := f.Apply(context.Background()); err == nil {
				t.Fatalf("applied %q", made)
			}
			if len(f.calls) != 0 {
				t.Errorf("calls = %q", f.calls)
			}
			if _, err := f.Missing(); err == nil {
				t.Error("missing reports no error")
			}
		})
	}
}

func TestOtherFilesInTheWayStopTheSetup(t *testing.T) {
	for name, prepare := range map[string]func(f *fakeHost){
		"home is a file":    func(f *fakeHost) { f.put(control.StationHome, "x") },
		"home is a link":    func(f *fakeHost) { _ = os.Symlink("/tmp", f.path(control.StationHome)) },
		"keys is a link":    func(f *fakeHost) { f.mkSSH(); _ = os.Symlink("/etc/passwd", f.path(control.StationKeysFile)) },
		"shell is a file":   func(f *fakeHost) { f.put(control.StationShell, "x") },
		"shell elsewhere":   func(f *fakeHost) { _ = os.Symlink("/bin/sh", f.path(control.StationShell)) },
		"rule is a link":    func(f *fakeHost) { _ = os.Symlink("/etc/passwd", f.path(control.StationTmpfilesConf)) },
		"channel is a link": func(f *fakeHost) { _ = os.Symlink("/tmp", f.path(control.StationEndpoint().Dir)) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, goodUser, goodGroup)
			prepare(f)
			if _, err := f.Apply(context.Background()); err == nil {
				t.Fatal("applied")
			}
		})
	}
}

func (f *fakeHost) mkSSH() {
	_ = os.MkdirAll(f.path(filepath.Dir(control.StationKeysFile)), 0o755)
}
