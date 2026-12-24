package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/userfile"
)

// useExport runs the export on an invented host of which nothing but the accounts, none, can be read, for a person who
// is the user of the test behind sudo.
func useExport(t *testing.T, uid int) string {
	t.Helper()
	newChangeFixture(t, uid)
	dir := t.TempDir()
	etc := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	accounts := &hostadmin.Host{PasswdPath: etc("passwd", ""), GroupPath: etc("group", ""), ShadowPath: etc("shadow", ""), Privileged: true}
	env := pkgmgr.Env{FS: fstest.MapFS{}, Run: func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("exit status 1") }}
	oldSource, oldUser := profileExportOf, profileUserEnv
	t.Cleanup(func() { profileExportOf, profileUserEnv = oldSource, oldUser })
	profileExportOf = func() profilehost.ExportSource {
		return profilehost.ExportSource{Pkg: func() pkgmgr.Env { return env }, Accounts: func() *hostadmin.Host { return accounts },
			Recipes: func() (recipe.State, error) { return recipe.NewState(), nil },
			Areas:   profilehost.Areas{File: filepath.Join(dir, "areas.json")},
			SSH:     profilehost.SSH{Host: func() hostchange.SSHHost { return hostchange.SSHHost{Env: env} }}}
	}
	profileUserEnv = func() userfile.Env {
		return userfile.Env{Euid: func() int { return 0 }, Egid: func() int { return 0 },
			Getenv: func(k string) string {
				return map[string]string{"SUDO_UID": strconv.Itoa(os.Getuid()), "SUDO_GID": strconv.Itoa(os.Getgid())}[k]
			},
			Lookup: func(uid int) (userfile.Account, error) { return userfile.Account{UID: uid, Home: dir}, nil }}
	}
	return dir
}

func TestProfileExportNeedsRootAndPrintsOrSavesTheProfile(t *testing.T) {
	useExport(t, 1000)
	if code, _, errOut := run(t, "profile", "export"); code == 0 || !strings.Contains(errOut, "must run as root") {
		t.Fatalf("without root: code %d, err %q", code, errOut)
	}
	dir := useExport(t, 0)
	code, out, errOut := run(t, "profile", "export")
	if code != 0 || !strings.Contains(out, "format: 1") || !strings.HasPrefix(out, "# ") {
		t.Fatalf("code %d, out %q, err %q", code, out, errOut)
	}
	// The interface reads the structured answer.
	if code, out, errOut := run(t, "profile", "export", "--output", "json"); code != 0 || !strings.Contains(out, `"profile":`) {
		t.Fatalf("as JSON: code %d, out %q, err %q", code, out, errOut)
	}
	path := filepath.Join(dir, "host.yaml")
	if code, _, errOut := run(t, "profile", "export", "--out", path); code != 0 {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st := info.Sys().(*syscall.Stat_t); info.Mode().Perm() != 0o600 || int(st.Uid) != os.Getuid() {
		t.Errorf("mode %v, owner %d", info.Mode(), st.Uid)
	}
}

func TestProfileExportReplacesAFileOnlyWithConsentAndNeverThroughALink(t *testing.T) {
	dir := useExport(t, 0)
	path, other := filepath.Join(dir, "host.yaml"), filepath.Join(dir, "other")
	for _, p := range []string{path, other} {
		if err := os.WriteFile(p, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldIn, oldTerm := stdinStream, isTerminal
	t.Cleanup(func() { stdinStream, isTerminal = oldIn, oldTerm })
	answer := func(terminal bool, text string) {
		f, err := os.CreateTemp(t.TempDir(), "in")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(text)
		_, _ = f.Seek(0, io.SeekStart)
		stdinStream, isTerminal = func() io.Reader { return f }, func(*os.File) bool { return terminal }
	}
	content := func(p string) string {
		data, _ := os.ReadFile(p)
		return string(data)
	}
	for _, c := range []struct {
		terminal bool
		text     string
	}{{false, "y\n"}, {true, "n\n"}, {true, ""}} {
		answer(c.terminal, c.text)
		if code, _, errOut := run(t, "profile", "export", "--out", path); code == 0 || content(path) != "keep" || !strings.Contains(errOut, "not replaced") {
			t.Fatalf("%+v: code %d, err %q", c, code, errOut)
		}
	}
	answer(true, "y\n")
	if code, _, errOut := run(t, "profile", "export", "--out", path); code != 0 || !strings.Contains(content(path), "format: 1") {
		t.Fatalf("after yes: code %d, err %q", code, errOut)
	}
	link := filepath.Join(dir, "link.yaml")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "profile", "export", "--out", link, "--overwrite"); code == 0 || content(other) != "keep" {
		t.Fatalf("through a link: code %d, err %q", code, errOut)
	}
	answer(false, "")
	if code, _, errOut := run(t, "profile", "export", "--out", path, "--overwrite"); code != 0 {
		t.Fatalf("--overwrite: code %d, err %q", code, errOut)
	}
	if left, _ := filepath.Glob(path + ".new-*"); len(left) != 0 {
		t.Errorf("left over: %v", left)
	}
}
