package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

type ownedFile struct {
	os.FileInfo
	uid, gid int
}

func (i ownedFile) Sys() any { return &syscall.Stat_t{Uid: uint32(i.uid), Gid: uint32(i.gid)} }

// orphanHost is a host below a temporary root whose paths report the owners the test sets (default root:root) and
// whose Chown records and applies them, so no test depends on the rights of the user running it.
type orphanHost struct {
	root   string
	owners map[string][2]int
	chowns []string
}

const orphanCompose = "services:\n  app:\n    image: example.invalid/app:1\n    volumes:\n      - ./db:/var/lib/db\n"

// useOrphanHost sets up the host after the move to root: /etc/qhost-deploy belongs to 996:996 and neither an
// account nor a group has that number, unless passwd or group name it. /srv/stacks is bound to the system engine.
func useOrphanHost(t *testing.T, passwd, groups string) *orphanHost {
	t.Helper()
	o := &orphanHost{root: t.TempDir(), owners: map[string][2]int{}}
	writeTestFile(t, filepath.Join(o.root, "etc/passwd"), passwd)
	writeTestFile(t, filepath.Join(o.root, "etc/group"), groups)
	writeTestFile(t, filepath.Join(o.root, "var/lib/qhost-deploy/sources.json"), sourcesJSON("/srv/stacks"))
	o.set("etc/qhost-deploy", 996, 996)
	old := deploySetup
	deploySetup = deploySetupHost{euid: func() int { return 0 }, host: deploysetup.Host{Root: o.root, WaitNoRun: noWaitDeploy,
		Lstat: func(p string) (os.FileInfo, error) {
			info, err := os.Lstat(p)
			if err != nil {
				return nil, err
			}
			return ownedFile{info, o.owners[p][0], o.owners[p][1]}, nil
		},
		Chown: func(p string, uid, gid int) error {
			ids := o.owners[p]
			if uid >= 0 {
				ids[0] = uid
			}
			if gid >= 0 {
				ids[1] = gid
			}
			o.owners[p] = ids
			rel, _ := filepath.Rel(o.root, p)
			o.chowns = append(o.chowns, filepath.ToSlash(rel)+" "+strconv.Itoa(uid)+":"+strconv.Itoa(gid))
			return nil
		}}}
	t.Cleanup(func() { deploySetup = old })
	return o
}

// set creates the folder or file p below the root, as a folder when it has no dot-name suffix of a file, and gives it
// uid:gid.
func (o *orphanHost) set(p string, uid, gid int) {
	full := filepath.Join(o.root, filepath.FromSlash(p))
	if err := os.MkdirAll(full, 0o755); err != nil {
		panic(err)
	}
	o.owners[full] = [2]int{uid, gid}
}

func (o *orphanHost) file(t *testing.T, p, content string, uid, gid int) {
	t.Helper()
	full := filepath.Join(o.root, filepath.FromSlash(p))
	writeTestFile(t, full, content)
	o.owners[full] = [2]int{uid, gid}
}

func (o *orphanHost) migrate(t *testing.T) string {
	t.Helper()
	var report bytes.Buffer
	if _, err := runTransitions(context.Background(), o.root, []transition{orphanIDsTransition}, &report); err != nil {
		t.Fatal(err)
	}
	return report.String()
}

const (
	noAccountPasswd = "root:x:0:0::/root:/bin/bash\nalice:x:1000:1000::/home/alice:/bin/bash\n"
	noAccountGroups = "root:x:0:\nalice:x:1000:\n"
)

func TestOrphanIDsTransitionHandsTheNumbersBackOnceOutsideTheDataFolders(t *testing.T) {
	o := useOrphanHost(t, noAccountPasswd, noAccountGroups)
	o.set("srv/stacks/demo", 1000, 996)
	o.file(t, "srv/stacks/demo/compose.yaml", orphanCompose, 1000, 1000)
	o.file(t, "srv/stacks/demo/.env", "A=1\n", 996, 996)
	o.file(t, "srv/stacks/demo/secrets.env", "B=2\n", 1000, 996)
	o.set("srv/stacks/.qatlas/qhost", 996, 996)
	o.file(t, "srv/stacks/.qatlas/qhost/demo.yaml", "version: 1\n", 996, 996)
	// data folders: ./data by name and ./db as a bind mount of the compose file; a container's number is normal there
	o.set("srv/stacks/demo/data", 70, 70)
	o.file(t, "srv/stacks/demo/data/f", "d\n", 996, 996)
	o.set("srv/stacks/demo/db", 996, 996)
	o.file(t, "srv/stacks/demo/db/f", "d\n", 996, 996)
	outside := filepath.Join(o.root, "outside")
	o.file(t, "outside/file", "o\n", 996, 996)
	o.file(t, "etc/qhost-deploy/window.json", "{}\n", 996, 996)
	o.file(t, "etc/qhost-deploy/other.json", "{}\n", 1000, 1000)
	if err := os.Symlink(outside+"/file", filepath.Join(o.root, "srv/stacks/demo/link")); err != nil {
		t.Fatal(err)
	}

	if done, err := orphanIDsTransition.done(context.Background(), o.root); err != nil || done {
		t.Fatalf("done before = %v, %v", done, err)
	}
	if report := o.migrate(t); !strings.Contains(report, "transition "+orphanIDsName+": applied\n") {
		t.Fatalf("report %q", report)
	}
	want := []string{
		"etc/qhost-deploy 0:0",
		"etc/qhost-deploy/window.json 0:0",
		"srv/stacks/.qatlas/qhost 0:0",
		"srv/stacks/.qatlas/qhost/demo.yaml 0:0",
		"srv/stacks/demo -1:0",
		"srv/stacks/demo/.env 0:0",
		"srv/stacks/demo/secrets.env -1:0",
	}
	slices.Sort(o.chowns)
	if !slices.Equal(o.chowns, want) {
		t.Fatalf("changed:\n%v\nwant\n%v", o.chowns, want)
	}
	if o.owners[outside+"/file"] != [2]int{996, 996} {
		t.Fatal("the file behind the link changed")
	}
	if done, err := orphanIDsTransition.done(context.Background(), o.root); err != nil || !done {
		t.Fatalf("done after = %v, %v", done, err)
	}
	o.chowns = nil
	if report := o.migrate(t); !strings.Contains(report, "already recorded") || len(o.chowns) != 0 {
		t.Fatalf("repeat: %q %v", report, o.chowns)
	}
}

func TestOrphanIDsTransitionLeavesNumbersWithAnAccountAlone(t *testing.T) {
	o := useOrphanHost(t, noAccountPasswd+"newcomer:x:996:996::/home/n:/bin/bash\n", noAccountGroups+"newcomer:x:996:\n")
	o.file(t, "srv/stacks/demo/compose.yaml", orphanCompose, 996, 996)
	if report := o.migrate(t); !strings.Contains(report, "already present, recorded") || len(o.chowns) != 0 {
		t.Fatalf("report %q, changed %v", report, o.chowns)
	}
}

func TestOrphanIDsTransitionIsDoneWithoutTheDeployService(t *testing.T) {
	o := useOrphanHost(t, noAccountPasswd, noAccountGroups)
	if err := os.RemoveAll(filepath.Join(o.root, "etc/qhost-deploy")); err != nil {
		t.Fatal(err)
	}
	if done, err := orphanIDsTransition.done(context.Background(), o.root); err != nil || !done {
		t.Fatalf("done = %v, %v", done, err)
	}
}

func TestStatusNamesTheTransitionThatIsStillPending(t *testing.T) {
	o := useOrphanHost(t, noAccountPasswd, noAccountGroups)
	fields := pendingTransitionFields()
	if len(fields) != 2 || fields[0].Name != "pending_transition" ||
		!strings.Contains(fields[0].Value.(string), orphanIDsName+": /etc/qhost-deploy has owner 996 and group 996 of the account qhost-deploy of earlier releases") ||
		fields[1].Value != "sudo qhost update migrate" {
		t.Fatalf("fields = %v", fields)
	}
	o.migrate(t)
	if fields := pendingTransitionFields(); fields != nil {
		t.Fatalf("after the transition: %v", fields)
	}
}

func TestTheHostWindowFailureNamesTheCommandThatFixesTheFolder(t *testing.T) {
	orphan := &window.HostDirError{Dir: "/etc/qhost-deploy", Orphan: true}
	other := &window.HostDirError{Dir: "/etc/qhost-deploy"}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{orphan, "Run 'sudo qhost update migrate' or 'sudo qhost doctor --fix', then retry."},
		{other, "Run 'sudo qhost doctor --fix' to set /etc/qhost-deploy right, then retry."},
		{errors.New("damaged"), "Fix or move aside " + windowHostFile() + " if it is damaged, then retry."},
	} {
		if got := hostWindowNextStep(tc.err, "retry"); got != tc.want {
			t.Errorf("next step = %q, want %q", got, tc.want)
		}
	}
}

func TestOrphanIDsTransitionFailsForAFolderWhoseDataFoldersAreNotKnownAndStaysPending(t *testing.T) {
	o := useOrphanHost(t, noAccountPasswd, noAccountGroups)
	o.file(t, "srv/stacks/demo/compose.yaml", orphanCompose, 996, 996)
	o.file(t, "srv/stacks/.qatlas/qhost/demo.yaml", "x: 1\n", 996, 996)
	var report bytes.Buffer
	_, err := runTransitions(context.Background(), o.root, []transition{orphanIDsTransition}, &report)
	if err == nil || !strings.Contains(err.Error(), `"/srv/stacks": stack demo cannot be read`) || len(o.chowns) != 0 {
		t.Fatalf("err %v, changed %v", err, o.chowns)
	}
	if done, err := orphanIDsTransition.done(context.Background(), o.root); err != nil || done {
		t.Fatalf("done = %v, %v", done, err)
	}
}
