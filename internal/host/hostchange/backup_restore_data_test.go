package hostchange

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// dataWorld is a server whose accounts of the snapshot are restored and a snapshot whose files are a map; a name that
// ends in -> is a link to its content.
type dataWorld struct {
	*restoreWorld
	stage string
}

func newDataWorld(t *testing.T) *dataWorld {
	t.Helper()
	w := &dataWorld{restoreWorld: newRestoreWorld(t), stage: filepath.Join(t.TempDir(), "stage")}
	oldStage, oldStream, oldUsers, oldChown, oldFree := unpackStage, sourceStream, readRestoreUsers, restoreChown, freeBytes
	t.Cleanup(func() {
		unpackStage, sourceStream, readRestoreUsers, restoreChown, freeBytes = oldStage, oldStream, oldUsers, oldChown, oldFree
	})
	unpackStage, sourceStream, sourceOutput = w.stage, w.list, w.extract
	restoreChown = func(string, int, int) error { return nil }
	freeBytes = func(string) (int64, error) { return 1 << 30, nil }
	readRestoreUsers = func() ([]hostadmin.User, error) {
		no := false
		return []hostadmin.User{{Name: "setup", UID: 1001, Home: "/home/setup", Admin: true, Locked: &no, Expired: &no, SSHKeys: []hostadmin.SSHKey{{}}},
			{Name: "anna", UID: 2000, Home: "/home/anna"}}, nil
	}
	for _, f := range []string{"passwd", "group", "shadow"} {
		w.write(t, "/etc/"+f, "")
	}
	for _, d := range []string{"/home/setup", "/srv", "/opt", "/usr/local", "/root"} {
		if err := os.MkdirAll(path.Join(w.root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w *dataWorld) restored(t *testing.T) {
	t.Helper()
	_, target, _, err := restoreSource("test", []string{"disk", "0123abcd"})
	if err != nil {
		t.Fatal(err)
	}
	n := oldaccounts.Numbers{Format: 1, Users: []oldaccounts.Number{{Name: "me", Old: os.Getuid(), New: os.Getuid()}},
		Groups: []oldaccounts.Number{{Name: "me", Old: os.Getgid(), New: os.Getgid()}}}
	if err := n.Save(numbersFile("disk", target, "0123abcd")); err != nil {
		t.Fatal(err)
	}
}

func (w *dataWorld) list(_ context.Context, argv []string, line func([]byte) error) error {
	for f, content := range w.snapshot {
		name, link := strings.CutSuffix(f, "->")
		kind := "file"
		if link {
			kind = "symlink"
		}
		if strings.HasPrefix(name, "/var/") || strings.HasPrefix(name, "/etc/") {
			continue
		}
		if err := line([]byte(`{"path":"` + name + `","type":"` + kind + `","size":` + strconv.Itoa(len(content)) + `}`)); err != nil {
			return err
		}
	}
	return nil
}

// extract stands for both programs: it lists and prints single files and extracts a path into the stage.
func (w *dataWorld) extract(ctx context.Context, argv []string) ([]byte, error) {
	if !slices.Contains(argv, "--include") {
		return w.source(ctx, argv)
	}
	wanted := func(name string) bool {
		for i, a := range argv {
			if a == "--include" && lexicallyUnder(argv[i+1], name) {
				return true
			}
		}
		return false
	}
	for f, content := range w.snapshot {
		name, link := strings.CutSuffix(f, "->")
		if !wanted(name) {
			continue
		}
		full := w.stage + name
		if err := os.MkdirAll(path.Dir(full), 0o755); err != nil {
			return nil, err
		}
		var err error
		if link {
			err = os.Symlink(content, full)
		} else {
			err = os.WriteFile(full, []byte(content), 0o644)
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func (w *dataWorld) data(t *testing.T, entries ...string) map[string]RestoreOutcome {
	t.Helper()
	plan, err := planBackupRestoreData(append([]string{"disk", "0123abcd"}, entries...), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Capture(context.Background()); err != nil {
		t.Fatal(err)
	}
	out, err := runRestoreDataStep(context.Background(), plan.Commands[0])
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RestoreOutcome{}
	for _, o := range ParseRestoreOutcomes(out) {
		got[o.ID] = o
	}
	return got
}

func checkListedData(t *testing.T) {
	t.Helper()
	checks, err := CheckRestoreData(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]DataCheck{}
	for _, c := range checks {
		found[c.Path] = c
	}
	for _, p := range []string{"/home/setup", "/opt/containerd", "/srv/docker"} {
		if found[p].Problem == "" {
			t.Errorf("%s has no problem", p)
		}
	}
	if c := found["/srv/app"]; !c.Here || c.Files != 4 || !strings.Contains(strings.Join(c.Notes, " "), "holds stacks") {
		t.Errorf("/srv/app: %+v", c)
	}
}

func (w *dataWorld) checkPlaced(t *testing.T, outside string) {
	t.Helper()
	for p, want := range map[string]bool{"/home/anna/notes": true, "/home/anna/.ssh/known_hosts": true, "/home/anna/.ssh/authorized_keys": false,
		"/home/setup/notes": false, "/srv/app/new": true, "/usr/local/bin/tool": true, "/usr/local/bin/qhost": false} {
		if _, err := os.Lstat(path.Join(w.root, p)); (err == nil) != want {
			t.Errorf("%s: there %v, want %v", p, err == nil, want)
		}
	}
	if data, _ := hostFile("/srv/app/kept"); string(data) != "new here" {
		t.Errorf("a file that was here was replaced: %q", data)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Error("the restore followed a link")
	}
	if _, err := os.Lstat(w.stage); err == nil {
		t.Error("the private folder is left")
	}
}

func TestRestoreDataAddsOnlyWhatIsMissing(t *testing.T) {
	w := newDataWorld(t)
	outside := t.TempDir()
	if _, err := CheckRestoreData(context.Background(), "disk", "0123abcd"); err == nil || !strings.Contains(err.Error(), "backup restore-accounts disk 0123abcd") {
		t.Fatalf("without the account step: %v", err)
	}
	w.restored(t)
	w.snapshot = map[string]string{
		"/home/anna/notes": "old", "/home/anna/.ssh/authorized_keys": "key", "/home/anna/.ssh/known_hosts": "hosts",
		"/home/setup/notes": "old", "/srv/app/kept": "old", "/srv/app/same": "same", "/srv/app/new": "new",
		"/srv/app/way/file": "x", "/opt/containerd/bin": "x", "/usr/local/bin/qhost": "x", "/usr/local/bin/tool->": "/usr/bin/env",
		"/var/lib/qhost-deploy/sources.json": `{"sources":[{"path":"/srv/app"}]}`,
		"/srv/docker/volumes/v":              "x", "/etc/docker/daemon.json": `{"data-root":"/srv/docker"}`,
	}
	w.write(t, "/srv/app/kept", "new here")
	w.write(t, "/srv/app/same", "same")
	// A link here, which its owner could have set, is never followed.
	if err := os.Symlink(outside, path.Join(w.root, "/srv/app/way")); err != nil {
		t.Fatal(err)
	}

	checkListedData(t)

	entries := []string{"/home/anna", "/home/setup", "/srv/app", "/usr/local/bin", "/srv/gone"}
	got := w.data(t, entries...)
	for id, want := range map[string]string{"/home/anna": RestoreApplied, "/home/setup": RestoreSkipped, "/srv/app": RestoreApplied,
		"/usr/local/bin": RestoreApplied, "/srv/gone": RestoreSkipped} {
		if got[id].Status != want {
			t.Errorf("%s: %+v, want %s", id, got[id], want)
		}
	}
	if r := got["/srv/app"].Reason; !strings.Contains(r, "2 here differ and stay") || !strings.Contains(r, "qhost backup restore disk 0123abcd /srv/app --to") {
		t.Errorf("conflicts: %q", r)
	}
	w.checkPlaced(t, outside)
	again := w.data(t, "/home/anna", "/usr/local/bin")
	for id, o := range again {
		if o.Status != RestorePresent {
			t.Errorf("second run, %s: %+v", id, o)
		}
	}
}

func TestRestoreDataRefusesWithoutSpaceAndOtherPaths(t *testing.T) {
	w := newDataWorld(t)
	w.restored(t)
	w.snapshot = map[string]string{"/srv/app/new": "new"}
	freeBytes = func(string) (int64, error) { return 1, nil }
	plan, err := planBackupRestoreData([]string{"disk", "0123abcd", "/srv/app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var refused *RefusedError
	if _, err := plan.Capture(context.Background()); !errors.As(err, &refused) {
		t.Errorf("no space: %v", err)
	}
	for _, p := range []string{"/etc/hosts", "/srv", "/srv/app/deeper", "/usr/bin", "/srv/../etc", "srv/app", "/srv/a*"} {
		if _, err := planBackupRestoreData([]string{"disk", "0123abcd", p}, nil); err == nil {
			t.Errorf("%s is taken", p)
		}
	}
}

func TestRestoredEntriesNeverFallToAnotherAccount(t *testing.T) {
	old := restoreChown
	t.Cleanup(func() { restoreChown = old })
	var owner []int
	restoreChown = func(_ string, uid, gid int) error { owner = []int{uid, gid}; return nil }
	numbers := oldaccounts.Numbers{Users: []oldaccounts.Number{{Name: "a", Old: 2000, New: 3000}}, Groups: []oldaccounts.Number{{Name: "a", Old: 2000, New: 3000}}}
	dir := t.TempDir()
	for _, tt := range []struct {
		old        uint32
		p          string
		mode, want uint32
		uid        int
	}{
		{2000, "/srv/tool", 0o4755, 0o4755, 3000},
		{2000, "/home/a/tool", 0o4755, 0o755, 3000},
		{2001, "/srv/tool", 0o6775, 0o700, 0},
	} {
		file := filepath.Join(dir, "f")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		c := &ownedCopy{}
		if err := c.ownOne(file, tt.p, 0, unix.Stat_t{Uid: tt.old, Gid: tt.old, Mode: tt.mode}, numbers, dataRules{}.copyRules()); err != nil {
			t.Fatal(err)
		}
		var st unix.Stat_t
		if err := unix.Lstat(file, &st); err != nil || st.Mode&0o7777 != tt.want || owner[0] != tt.uid || owner[1] != tt.uid {
			t.Errorf("%d at %s: mode %o owner %v, want %o %d", tt.old, tt.p, st.Mode&0o7777, owner, tt.want, tt.uid)
		}
		if tt.uid == 0 && !strings.Contains(c.unowned.String(), "old owner 2001:2001: /srv/tool") {
			t.Errorf("not named: %q", c.unowned.String())
		}
	}
}

func TestDataRulesLeaveOut(t *testing.T) {
	r := dataRules{admins: []string{"/home/setup"}, volumes: []string{"/srv/volumes"}}
	for p, out := range map[string]bool{
		"/home/setup": true, "/home/setup/x": true, "/home/setup2": false, "/root/.ssh/authorized_keys": true, "/root/.ssh/known_hosts": false,
		"/usr/local/share/ca-certificates/own.crt": true, "/usr/local/share/other": false,
		"/opt/containerd/x": true, "/usr/local/share/man/man1/qhost-x.1": true, "/usr/local/lib/systemd/system/qhost-hook.service": true,
		"/home/a/.local/share/docker/volumes": true, "/root/.local/share/docker": true, "/srv/.local/share/docker": false, "/srv/volumes/v": true,
	} {
		if got := r.leftOut(p, 0) != ""; got != out {
			t.Errorf("%s: left out %v", p, got)
		}
	}
}

func TestRestoreDataReplacesOnlyFilesStillAsTheSkeleton(t *testing.T) {
	w := newDataWorld(t)
	w.restored(t)
	outside := filepath.Join(t.TempDir(), "outside")
	w.snapshot = map[string]string{"/home/anna/.bashrc": "old", "/home/anna/.profile": "old", "/home/anna/.vimrc->": "vim/rc",
		"/home/anna/.logout": "old", "/srv/app/.bashrc": "old"}
	for _, f := range []string{".bashrc", ".profile", ".vimrc", ".logout"} {
		w.write(t, "/etc/skel/"+f, "skeleton")
	}
	w.write(t, "/home/anna/.bashrc", "skeleton")
	w.write(t, "/home/anna/.profile", "changed here")
	w.write(t, "/home/anna/.vimrc", "skeleton")
	w.write(t, "/srv/app/.bashrc", "skeleton")
	if err := errors.Join(os.WriteFile(outside, []byte("skeleton"), 0o644), os.Symlink(outside, path.Join(w.root, "/home/anna/.logout"))); err != nil {
		t.Fatal(err)
	}
	got := w.data(t, "/home/anna", "/srv/app")
	if o := got["/home/anna"]; o.Status != RestoreApplied || !strings.Contains(o.Reason, "2 still as /etc/skel") || !strings.Contains(o.Reason, "2 here differ") {
		t.Errorf("/home/anna: %+v", o)
	}
	for p, want := range map[string]string{"/home/anna/.bashrc": "old", "/home/anna/.profile": "changed here", "/srv/app/.bashrc": "skeleton"} {
		if data, _ := hostFile(p); string(data) != want {
			t.Errorf("%s: %q, want %q", p, data, want)
		}
	}
	if to, _ := os.Readlink(path.Join(w.root, "/home/anna/.vimrc")); to != "vim/rc" {
		t.Errorf(".vimrc: link to %q", to)
	}
	if data, _ := os.ReadFile(outside); string(data) != "skeleton" {
		t.Error("the restore wrote through a link")
	}
}

// The way of a place on another file system than the private folder.
func TestRestoredEntriesAreCopiedAcrossFileSystems(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	if err := errors.Join(os.Mkdir(src+"/app", 0o750), os.WriteFile(src+"/app/a", []byte("a"), 0o640), os.Symlink("a", src+"/app/l")); err != nil {
		t.Fatal(err)
	}
	dir, err := openDirNoFollow(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(dir)
	if err := copyAcross(context.Background(), src+"/app", dir, "app", unix.RENAME_NOREPLACE); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest + "/app/l")
	if left, _ := os.ReadDir(dest); err != nil || string(data) != "a" || len(left) != 1 {
		t.Errorf("%q %v %v", data, err, left)
	}
}
