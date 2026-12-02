package deploysetup

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
)

// ownerHost is a fake host whose paths report the owners the test sets (default root:root) and whose Chown records
// instead of changing them, so no test depends on the rights of the user running it.
type ownerHost struct {
	*fakeHost
	owners map[string][2]int
	chowns []string
}

type ownedInfo struct {
	os.FileInfo
	uid, gid int
}

func (i ownedInfo) Sys() any { return &syscall.Stat_t{Uid: uint32(i.uid), Gid: uint32(i.gid)} }

func newOwnerHost(t *testing.T, passwd, groups string) *ownerHost {
	t.Helper()
	o := &ownerHost{fakeHost: newFakeHost(t, groups, passwd), owners: map[string][2]int{}}
	o.host.Lstat = func(p string) (os.FileInfo, error) {
		info, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		ids := o.owners[p]
		return ownedInfo{info, ids[0], ids[1]}, nil
	}
	o.host.Chown = func(p string, uid, gid int) error {
		ids := o.owners[p]
		if uid >= 0 {
			ids[0] = uid
		}
		if gid >= 0 {
			ids[1] = gid
		}
		o.owners[p] = ids
		o.chowns = append(o.chowns, o.rel(p)+" "+strconv.Itoa(uid)+":"+strconv.Itoa(gid))
		return nil
	}
	return o
}

func (o *ownerHost) rel(p string) string {
	r, _ := filepath.Rel(o.root, p)
	return filepath.ToSlash(r)
}

// own makes the host path p (created when missing) belong to uid:gid.
func (o *ownerHost) own(p string, uid, gid int) {
	full := filepath.Join(o.root, filepath.FromSlash(p))
	if _, err := os.Lstat(full); err != nil {
		o.put(p, "x\n")
	}
	o.owners[full] = [2]int{uid, gid}
}

func (o *ownerHost) dir(p string, uid, gid int) {
	full := filepath.Join(o.root, filepath.FromSlash(p))
	if err := os.MkdirAll(full, 0o755); err != nil {
		o.t.Fatal(err)
	}
	o.owners[full] = [2]int{uid, gid}
}

func TestOrphanIDsAreTheNumbersOfTheConfigFolderThatNoAccountOrTheOldOneHas(t *testing.T) {
	for _, tc := range []struct {
		name, passwd, groups string
		uid, gid             int
		want                 OrphanIDs
	}{
		{"both gone", basePasswd, baseGroups, 996, 996, OrphanIDs{996, 996}},
		{"another account has the uid", basePasswd + "newcomer:x:996:996::/home/n:/bin/bash\n", baseGroups, 996, 996, OrphanIDs{-1, 996}},
		{"another group has the gid", basePasswd, baseGroups + "newcomer:x:996:\n", 996, 996, OrphanIDs{996, -1}},
		{"the old account and group still have them", oldPasswd, oldGroups, 996, 996, OrphanIDs{996, 996}},
		{"only the group is gone", basePasswd, baseGroups, 0, 996, OrphanIDs{-1, 996}},
		{"root owns it", basePasswd, baseGroups, 0, 0, OrphanIDs{-1, -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := newOwnerHost(t, tc.passwd, tc.groups)
			o.dir("etc/qhost-deploy", tc.uid, tc.gid)
			got, err := o.host.OrphanIDs()
			if err != nil || got != tc.want || got.None() != (tc.want == OrphanIDs{-1, -1}) {
				t.Fatalf("OrphanIDs = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestNoConfigFolderOrALinkHasNoOrphanIDs(t *testing.T) {
	o := newOwnerHost(t, basePasswd, baseGroups)
	if got, err := o.host.OrphanIDs(); err != nil || !got.None() {
		t.Fatalf("missing folder: %+v, %v", got, err)
	}
	target := t.TempDir()
	if err := os.MkdirAll(filepath.Join(o.root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(o.root, "etc/qhost-deploy")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	o.owners[link] = [2]int{996, 996}
	if got, err := o.host.OrphanIDs(); err != nil || !got.None() {
		t.Fatalf("link: %+v, %v", got, err)
	}
}

func TestReleaseOrphansChangesOnlyTheLeftBehindNumberAndNeverFollowsLinks(t *testing.T) {
	o := newOwnerHost(t, basePasswd, baseGroups)
	o.dir("srv/stacks", 1000, 996)
	o.dir("srv/stacks/.qatlas/qhost", 996, 996)
	o.own("srv/stacks/.qatlas/qhost/demo.yaml", 996, 996)
	o.dir("srv/stacks/demo", 1000, 996)
	o.own("srv/stacks/demo/.env", 996, 996)
	o.own("srv/stacks/demo/secrets.env", 1000, 996)
	o.own("srv/stacks/demo/mine", 1000, 1000)
	o.own("srv/stacks/demo/other-group", 996, 1000)
	o.dir("srv/stacks/demo/data/db", 996, 996)
	o.own("srv/stacks/demo/data/db/file", 996, 996)
	o.dir("srv/stacks/demo/config", 996, 996)
	o.own("srv/stacks/demo/config/app.conf", 996, 996)
	// a link to a folder and to a file outside, both holding the number
	outside := filepath.Join(o.root, "outside")
	o.dir("outside/sub", 996, 996)
	o.own("outside/file", 996, 996)
	for name, target := range map[string]string{"dirlink": filepath.Join(outside, "sub"), "filelink": filepath.Join(outside, "file")} {
		link := filepath.Join(o.root, "srv/stacks/demo", name)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		o.owners[link] = [2]int{996, 996}
	}
	o.own("outside/sub/inner", 996, 996)

	n, err := o.host.ReleaseOrphans(OrphanIDs{996, 996}, "/srv/stacks", []string{"demo/data", "demo/config/missing"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"srv/stacks -1:0", // group only: 1000 is not the number that was left behind
		"srv/stacks/.qatlas/qhost 0:0",
		"srv/stacks/.qatlas/qhost/demo.yaml 0:0",
		"srv/stacks/demo -1:0",
		"srv/stacks/demo/.env 0:0",
		"srv/stacks/demo/config 0:0",
		"srv/stacks/demo/config/app.conf 0:0",
		"srv/stacks/demo/dirlink 0:0",
		"srv/stacks/demo/filelink 0:0",
		"srv/stacks/demo/other-group 0:-1",
		"srv/stacks/demo/secrets.env -1:0",
	}
	slices.Sort(o.chowns)
	if n != len(want) || !slices.Equal(o.chowns, want) {
		t.Fatalf("changed %d:\n%v\nwant\n%v", n, o.chowns, want)
	}
	if again, err := o.host.ReleaseOrphans(OrphanIDs{996, 996}, "/srv/stacks", []string{"demo/data"}); err != nil || again != 0 {
		t.Fatalf("a repeat changed %d entries: %v", again, err)
	}
}

func TestReleaseOrphansLeavesALinkedOrMissingFolderAlone(t *testing.T) {
	o := newOwnerHost(t, basePasswd, baseGroups)
	if n, err := o.host.ReleaseOrphans(OrphanIDs{996, 996}, "/srv/missing", nil); err != nil || n != 0 {
		t.Fatalf("missing: %d, %v", n, err)
	}
	o.dir("elsewhere/inner", 996, 996)
	if err := os.MkdirAll(filepath.Join(o.root, "srv"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(o.root, "srv/stacks")
	if err := os.Symlink(filepath.Join(o.root, "elsewhere"), link); err != nil {
		t.Fatal(err)
	}
	o.owners[link] = [2]int{996, 996}
	if n, err := o.host.ReleaseOrphans(OrphanIDs{996, 996}, "/srv/stacks", nil); err != nil || n != 0 || len(o.chowns) != 0 {
		t.Fatalf("link: %d, %v, %v", n, err, o.chowns)
	}
}

func TestReleaseConfigDirGivesRootAndMode0755OnlyToARealFolderAndItsEntriesWithTheNumber(t *testing.T) {
	ids := OrphanIDs{996, 996}
	o := newOwnerHost(t, basePasswd, baseGroups)
	if n, err := o.host.ReleaseConfigDir(ids); err != nil || n != 0 || len(o.chowns) != 0 {
		t.Fatalf("missing folder: %d %v %v", n, err, o.chowns)
	}
	o.dir("etc/qhost-deploy", 996, 996)
	o.own("etc/qhost-deploy/window.json", 996, 996)
	o.own("etc/qhost-deploy/other.json", 1000, 1000)
	outside := filepath.Join(o.root, "outside")
	o.own("outside", 996, 996)
	link := filepath.Join(o.root, "etc/qhost-deploy/link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	o.owners[link] = [2]int{1000, 1000}
	dir := filepath.Join(o.root, "etc/qhost-deploy")
	if err := os.Chmod(dir, 0o775); err != nil {
		t.Fatal(err)
	}
	n, err := o.host.ReleaseConfigDir(ids)
	if err != nil || n != 1 {
		t.Fatalf("changed %d: %v", n, err)
	}
	// the entry goes before the folder, which names the number
	if want := []string{"etc/qhost-deploy/window.json 0:0", "etc/qhost-deploy 0:0"}; !slices.Equal(o.chowns, want) {
		t.Fatalf("chowns %v, want %v", o.chowns, want)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o755 || o.owners[dir] != [2]int{0, 0} {
		t.Fatalf("mode %v, owner %v", info.Mode().Perm(), o.owners[dir])
	}
	if o.owners[outside] != [2]int{996, 996} || o.owners[link] != [2]int{1000, 1000} {
		t.Fatal("a link or its target changed")
	}
	if got, err := o.host.OrphanIDs(); err != nil || !got.None() {
		t.Fatalf("still orphaned: %+v %v", got, err)
	}
}

func TestSetupRepairsAWrongGroupOfTheConfigFolder(t *testing.T) {
	o := newOwnerHost(t, basePasswd, baseGroups)
	if _, err := o.setUp(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(o.root, "etc/qhost-deploy")
	own := func(gid int) [2]int { return [2]int{os.Geteuid(), gid} }
	o.owners[dir] = own(os.Getegid())
	if !o.host.ownDir(configDir, configDirMode) {
		t.Fatal("a folder of the right owner and group is refused")
	}
	o.owners[dir] = own(os.Getegid() + 1)
	plan, err := o.host.Plan(context.Background())
	if err != nil || !slices.Contains(plan.Commands(), "mkdir /etc/qhost-deploy (root, mode 0755)") {
		t.Fatalf("a wrong group is not repaired: %v %v", plan.Commands(), err)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := o.chowns[len(o.chowns)-1]; got != "etc/qhost-deploy "+strconv.Itoa(os.Geteuid())+":"+strconv.Itoa(os.Getegid()) {
		t.Fatalf("chown = %q", got)
	}
}
