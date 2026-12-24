package hostchange

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// voluntary is the invented host of an action without a deadline of its own; its state is everything below root.
func voluntary(r *Runner, root, action, secret string, args ...string) cutHost {
	r.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
	h := cutHost{r: r, root: root, action: action, args: args, noDefault: true}
	if secret != "" {
		h.secret = []byte(secret)
	}
	h.state = func(t *testing.T) string { return folders(t, root) + files(t, root) }
	return h
}

// folders is every folder below root with its rights.
func folders(t *testing.T, root string) string {
	t.Helper()
	out := ""
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		fi, err := d.Info()
		out += fmt.Sprintf("folder %s %v\n", p, fi.Mode())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// fileCut builds a host with a folder of files, on which the action gets the paths below the root.
func fileCut(action, secret, target string, to ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		f := newFileFixture(t)
		mkdir(t, filepath.Join(f.root, "srv"), 0o755)
		mkdir(t, filepath.Join(f.root, "srv/data"), 0o750)
		mkfile(t, filepath.Join(f.root, "srv/data/one"), "one\n", 0o640)
		mkfile(t, filepath.Join(f.root, "srv/conf"), "before, and longer than what is written\n", 0o600)
		args := []string{filepath.Join(f.root, target)}
		for _, p := range to {
			args = append(args, filepath.Join(f.root, p))
		}
		return voluntary(f.runner, f.root, action, secret, args...)
	}
}

func fileCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"file.write":                 fileCut(ActionFileWrite, "after\n", "srv/conf"),
		"file.write, new file":       fileCut(ActionFileWrite, "after\n", "srv/new"),
		"file.write, new empty file": fileCut(ActionFileWrite, "", "srv/new"),
		"file.replace":               fileCut(ActionFileReplace, "", "srv/data/one", "srv/conf"),
		"file.create-folder":         fileCut(ActionFileCreateFolder, "", "srv/new"),
		"file.rename":                fileCut(ActionFileRename, "", "srv/conf", "srv/data/two"),
		"file.rename, folder":        fileCut(ActionFileRename, "", "srv/data", "srv/other"),
		"file.copy":                  fileCut(ActionFileCopy, "", "srv/conf", "srv/data/two"),
		"file.copy, folder":          fileCut(ActionFileCopy, "", "srv/data", "srv/other"),
		"file.remove":                fileCut(ActionFileRemove, "", "srv/conf"),
		"file.remove, folder":        fileCut(ActionFileRemove, "", "srv/data"),
		"state.set-aside": func(t *testing.T) cutHost {
			f := asideFixture(t)
			p := f.stateFile(t, "var/lib/qhost-deploy/sources.json", `{"version":99}`)
			return voluntary(f.runner, f.root, ActionStateAside, "", p, p+".aside-"+asideStamp)
		},
		"recipe.tmux-config": func(t *testing.T) cutHost {
			f := newTmuxFixture(t)
			mkfile(t, filepath.Join(f.home, ".tmux.conf"), "set -g mouse off\n", 0o600)
			return voluntary(f.runner, f.root, ActionRecipeTmuxConfig, "set -g mouse on\n", WordUser, "demo-user")
		},
		"recipe.tmux-config, new file": func(t *testing.T) cutHost {
			f := newTmuxFixture(t)
			return voluntary(f.runner, f.root, ActionRecipeTmuxConfig, "set -g mouse on\n", WordUser, "demo-user")
		},
		"network.domain-add":              networkCut(ActionNetworkDomainAdd, "b.example.org"),
		"network.domain-remove":           networkCut(ActionNetworkDomainRemove, "a.example.org"),
		"network.public":                  networkCut(ActionNetworkPublic, "on"),
		"folder.set-permissions":          permissionsCutHost,
		"folder.set-acl":                  aclCutHost,
		"profile.assign":                  profileCut(false, ActionProfileAssign, demoProfile2, "role"),
		"profile.assign, over a taken":    profileCut(true, ActionProfileAssign, demoProfile2, "role"),
		"profile.take":                    profileCut(false, ActionProfileTake, demoProfile2, "role", "hosts/web.yaml", demoCommit2),
		"profile.take, over a taken":      profileCut(true, ActionProfileTake, demoProfile2, "role", "hosts/web.yaml", demoCommit2),
		"profile.receive":                 profileCut(false, ActionProfileReceive, demoProfile2, "role", "laptop"),
		"profile.receive, over a taken":   profileCut(true, ActionProfileReceive, demoProfile2, "role", "laptop"),
		"profile.unassign":                profileCut(true, ActionProfileUnassign, "", "role"),
		"control.remove":                  stationRemoveCutHost,
		"control.invite":                  stationInviteCutHost,
		"control.admit":                   stationAdmitCutHost,
		"area.on":                         areaCut(`{"schema":1,"areas":{"control":true,"deploy":false}}` + "\n"),
		"area.on, no choice yet":          areaCut(""),
		"control.permission-add":          permissionCut(ActionPermissionAdd),
		"control.permission-remove":       permissionCut(ActionPermissionRemove),
		"backup.restore-stations":         restoreStationsCutHost,
		"control.invite, role propose":    stationProposeCutHost,
		"network.domain-add, first state": networkCut(ActionNetworkDomainAdd, ""),
	}
}

// networkCut has a state file with one domain; without an argument there is none yet.
func networkCut(action, arg string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		f := newNetworkFixture(t)
		if arg == "" {
			return voluntary(f.runner, f.root, action, "", "a.example.org")
		}
		mustApply(t, f, ActionNetworkDomainAdd, "a.example.org")
		return voluntary(f.runner, f.root, action, "", arg)
	}
}

// chmodWorld changes modes for real; the owner in these tests is the one the files have.
type chmodWorld struct{ aclWorld }

func (w *chmodWorld) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Argv[0] == "chmod" {
		return exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...).CombinedOutput()
	}
	return w.aclWorld.Run(ctx, c)
}

func newChmodFixture(t *testing.T) *folderFixture {
	t.Helper()
	f, w := newACLFixture(t, memXattrs{}.ops())
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	passwd := fmt.Sprintf("demo-user:x:%s:%s:Demo:/home/demo-user:/bin/bash\n", me.Uid, me.Gid)
	group := fmt.Sprintf("demo-group:x:%s:demo-user\n", me.Gid)
	for p, text := range map[string]string{f.accounts.PasswdPath: passwd, f.accounts.GroupPath: group} {
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.runner.Exec = &chmodWorld{*w}
	buildTree(t, f.root)
	return f
}

func permissionsCutHost(t *testing.T) cutHost {
	f := newChmodFixture(t)
	return voluntary(f.runner, f.root, ActionFolderSetPermissions, "", f.args(f.root, "recursive")...)
}

func aclCutHost(t *testing.T) cutHost {
	store := memXattrs{}
	f, _ := newACLFixture(t, store.ops())
	buildTree(t, f.root)
	mask := uint16(5)
	before := raw(hostadmin.RawACL{User: 7, Group: 5, Other: 5, Mask: &mask, Users: []hostadmin.ACLID{{ID: 1, Perm: 5}}})
	if err := store.ops().set(f.root, hostadmin.XattrACLAccess, before); err != nil {
		t.Fatal(err)
	}
	h := voluntary(f.runner, f.root, ActionFolderSetACL, "", f.root, "access:user:demo-user=rw-", "default:group:demo-group=r-x", "recursive")
	h.state = func(t *testing.T) string {
		out := folders(t, f.root)
		for _, k := range slices.Sorted(maps.Keys(store)) {
			if store[k] != nil {
				out += fmt.Sprintf("%q %x\n", k, store[k])
			}
		}
		return out
	}
	return h
}

// profileCut has, if taken, a profile of the source with the record of its origin.
func profileCut(taken bool, action, content string, args ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		w, r := newProfileFixture(t)
		if taken {
			res, err := r.Apply(t.Context(), ActionProfileTake, []string{string(profile.LayerRole), "hosts/web.yaml", demoCommit}, []byte(demoProfile))
			applied(t, res, err)
		}
		return voluntary(r, w.root, action, content, args...)
	}
}

// stationCut leaves the couplings out of the state: an undo never puts one back, since a new id is what takes the grants of
// an earlier station of that name away.
func stationCut(t *testing.T, f *fileFixture, action string, args ...string) cutHost {
	h := voluntary(f.runner, f.root, action, "", args...)
	h.state = func(t *testing.T) string {
		out := ""
		for _, dir := range []string{".ssh", "propose", "etc"} {
			if _, err := os.Stat(filepath.Join(f.root, dir)); err == nil {
				out += folders(t, filepath.Join(f.root, dir)) + files(t, filepath.Join(f.root, dir))
			}
		}
		return out
	}
	return h
}

func stationRemoveCutHost(t *testing.T) cutHost {
	f, _ := stationFixture(t, stationLine("alpha", demoKeyA)+"# written by hand\n"+stationLine("beta", demoKeyB))
	return stationCut(t, f, ActionControlRemove, "alpha")
}

func stationInviteCutHost(t *testing.T) cutHost {
	f, _, args := inviteFixture(t, stationLine("alpha", demoKeyA))
	return stationCut(t, f, ActionControlInvite, args...)
}

func stationProposeCutHost(t *testing.T) cutHost {
	f, _, _, args := rolesFixture(t, stationLine("alpha", demoKeyA), "")
	return stationCut(t, f, ActionControlInvite, args...)
}

func stationAdmitCutHost(t *testing.T) cutHost {
	f, _, _, _ := rolesFixture(t, "", askingLine("office", newBlob(t), ""))
	a := Admission{ID: "laptop", Role: StationRoleRead, Key: newBlob(t), By: "office"}
	return stationCut(t, f, ActionControlAdmit, a.Args()...)
}

// areaExec does what 'qhost area on deploy' does.
type areaExec struct {
	Executor
	file string
}

func (e areaExec) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Argv[0] == qhostProgram {
		return nil, areas.Write(e.file, areas.Deploy, true)
	}
	return e.Executor.Run(ctx, c)
}

func areaCut(before string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		f := newFileFixture(t)
		dir := filepath.Join(f.root, "areas")
		mkdir(t, dir, 0o750) // areas.Write refuses a folder that others can write
		h := AreaHost{File: filepath.Join(dir, "areas.json")}
		if err := RegisterAreaActions(f.runner.Registry, h); err != nil {
			t.Fatal(err)
		}
		if before != "" {
			mkfile(t, h.File, before, 0o644)
		}
		f.runner.Exec = areaExec{f.runner.Exec, h.File}
		return voluntary(f.runner, f.root, ActionAreaOn, "", areas.Deploy)
	}
}

func permissionCut(action string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		f, _, _ := permissionFixture(t)
		args := []string{"desk", stationperms.GroupServices, stationKey(t, "desk")}
		if action == ActionPermissionRemove {
			mustApply(t, f, ActionPermissionAdd, args...)
			args = args[:2]
		}
		return stationCut(t, f, action, args...)
	}
}

func restoreStationsCutHost(t *testing.T) cutHost {
	f, snap, _ := restoreStationsFixture(t, stationLineOf("own", demoStationBlob(t), StationRoleRead, "")+"\n")
	snapshotKeys(snap, StationRoleRead, stationLineOf("alpha", demoStationBlob(t), StationRoleRead, ""))
	voucher := VoucherComment(base64.StdEncoding.EncodeToString(make([]byte, 64)))
	snapshotKeys(snap, StationRolePropose, stationLineOf("beta", demoStationBlob(t), StationRolePropose, "")+voucher)
	return stationCut(t, f, ActionBackupRestoreStations, "disk", "0123abcd", "station:alpha", "station:beta")
}
