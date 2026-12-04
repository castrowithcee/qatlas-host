package hostchange

import (
	"context"
	"strings"
	"testing"
)

// applyErr runs an action on an invented host and returns its refusal.
func applyErr(t *testing.T, actor int, id string, args []string, input []byte, setup func(*userFixture)) error {
	t.Helper()
	f := newUserFixture(t, actor)
	if setup != nil {
		setup(f)
	}
	_, err := f.runner.Apply(context.Background(), id, args, input)
	if err == nil {
		t.Fatalf("%s %q was not refused", id, args)
	}
	return err
}

func wantText(t *testing.T, what string, err error, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("%s: %q does not name %q", what, err, w)
		}
	}
}

func TestAdminRefusalsNameTheWayThroughQhost(t *testing.T) {
	way := "qhost host apply user.set-admin"
	onlyOne := func(f *userFixture) {
		f.group("sudo").members = []string{"demo-admin", "demo-user"}
		f.group("qhost").members = []string{"demo-admin"}
		f.flush()
	}
	wantText(t, "revoke from yourself", applyErr(t, 1000, ActionUserSetAdmin, []string{"demo-admin", "off"}, nil, nil), way)
	wantText(t, "last admin", applyErr(t, 0, ActionUserSetAdmin, []string{"demo-admin", "off"}, nil, onlyOne), way)
	wantText(t, "lock yourself", applyErr(t, 1000, ActionUserLock, []string{"demo-admin"}, nil, nil), way)
	wantText(t, "delete yourself", applyErr(t, 1001, ActionUserDelete, []string{"demo-user"}, nil, nil), way)
	wantText(t, "leave the group", applyErr(t, 1000, ActionGroupSetMembers, []string{"qhost", "-demo-admin"}, nil, nil), way)
}

func TestNameRefusalsNameTheWayToAnotherName(t *testing.T) {
	good := []byte(createInput(t, marker))
	wantText(t, "existing user", applyErr(t, 1000, ActionUserCreate, []string{"demo-user"}, good, nil), "choose another name")
	wantText(t, "existing group of the user", applyErr(t, 1000, ActionUserCreate, []string{"projects"}, good, nil), "choose another name")
	wantText(t, "system group", applyErr(t, 1000, ActionUserCreate, []string{"demo-new", "group=adm"}, good, nil), "choose another group")
	wantText(t, "existing group", applyErr(t, 1000, ActionGroupCreate, []string{"projects"}, nil, nil), "choose another name")
}

func TestGroupRefusalsNameTheirReason(t *testing.T) {
	wantText(t, "delete qhost", applyErr(t, 1000, ActionGroupDelete, []string{"qhost"}, nil, nil), "administrators their rights", "never deleted")
	wantText(t, "rename sudo", applyErr(t, 1000, ActionGroupRename, []string{"sudo", "wheel"}, nil, nil), "administrator rights", "never renamed")
}

func TestLockedPathsNameTheirWayOrReason(t *testing.T) {
	wantText(t, "stack settings", Refusef("%s", lockedReason("/srv/demo/.qatlas/qhost/settings.yaml")), "qhost stack settings set", "forms of the stack details")
	wantText(t, "git", Refusef("%s", lockedReason("/srv/demo/.git/config")), "belongs to Git")
	wantText(t, "journal", Refusef("%s", lockedReason(journalStateDir+"/journal/entry.json")), "the way back")
}

func TestSystemPathRefusalsNameTheirReason(t *testing.T) {
	wantText(t, "virtual file system", checkTreePath("/proc/1", false), "kernel")
	wantText(t, "system folder", refuseSystemRoot("/etc", "removed"), "whole system folder")
}

func TestCommandRefusalsNameTheirReason(t *testing.T) {
	wantText(t, "NUL byte", validateCommand(Command{Argv: []string{"echo", "a\x00b"}}), "cut the argument")
	wantText(t, "secret", validateCommand(Command{Argv: []string{"echo", "demo-secret"}, Secret: []byte("demo-secret")}), "standard input")
	wantText(t, "unknown step", validateCommand(Command{Argv: []string{"nothing"}, Builtin: true}), "only its own steps")
}

func TestStateAsideRefusalsNameTheirReason(t *testing.T) {
	f := asideFixture(t)
	other := f.stateFile(t, "etc/demo/other.json", "{}")
	wantText(t, "foreign file", checkAsidePaths(other, other+".aside-"+asideStamp), "protects every other file")
}
