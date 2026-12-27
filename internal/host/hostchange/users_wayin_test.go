package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// giveKeys writes the keys into the authorized_keys file of the user.
func (f *userFixture) giveKeys(t *testing.T, user string, keys ...demoKey) {
	t.Helper()
	dir := filepath.Join(f.dir, "home", user, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var lines strings.Builder
	for _, k := range keys {
		lines.WriteString(k.line + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "authorized_keys"), []byte(lines.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// wayInFixture has the administrators demo-admin and demo-other, whose passwords SSH takes or not.
func wayInFixture(t *testing.T, actor int, passwords bool) *userFixture {
	t.Helper()
	f := newUserFixture(t, actor)
	h := f.host
	h.SSH = func(context.Context) (hostadmin.SSHEffective, error) {
		if passwords {
			return hostadmin.SSHEffective{PasswordAuthentication: "yes"}, nil
		}
		return hostadmin.SSHEffective{PasswordAuthentication: "no", KbdInteractiveAuthentication: "no"}, nil
	}
	f.runner.Registry = NewRegistry()
	if err := RegisterUserActions(f.runner.Registry, h); err != nil {
		t.Fatal(err)
	}
	return f
}

func refusedWith(t *testing.T, f *userFixture, want string, moot bool, id string, args ...string) {
	t.Helper()
	_, err := f.runner.Apply(context.Background(), id, args, nil)
	var r *RefusedError
	if !errors.As(err, &r) || !strings.Contains(r.Msg, want) || r.Moot != moot {
		t.Fatalf("%s %v: %v, want a refusal with %q, moot %v", id, args, err, want, moot)
	}
}

func TestLockKeepsAnAdministratorWhoCanLogIn(t *testing.T) {
	k := newDemoKey(t, "")
	refusedWith(t, wayInFixture(t, 0, false), "last administrator who can still log in", false, ActionUserLock, "demo-other")
	wayInFixture(t, 0, true).apply(t, ActionUserLock, "", "demo-other")
	f := wayInFixture(t, 0, false)
	f.giveKeys(t, "demo-admin", k)
	f.apply(t, ActionUserLock, "", "demo-other")
	refusedWith(t, f, "locked already", true, ActionUserLock, "demo-other")
	// The two together would leave nobody: the only key of the other administrator goes no more.
	refusedWith(t, f, "last administrator who can still log in", false, ActionUserRemoveKey, "demo-admin", k.fp)
}

func TestRemoveKeyKeepsTheLastWayIn(t *testing.T) {
	k, other := newDemoKey(t, ""), newDemoKey(t, "")
	f := wayInFixture(t, 0, false)
	f.giveKeys(t, "demo-other", k)
	refusedWith(t, f, "last administrator who can still log in", false, ActionUserRemoveKey, "demo-other", k.fp)
	refusedWith(t, f, "no SSH key", true, ActionUserRemoveKey, "demo-other", other.fp)
	f.giveKeys(t, "demo-other", k, other)
	f.apply(t, ActionUserRemoveKey, "", "demo-other", k.fp)
	// A user without administrator rights is no way in for anybody else.
	f.giveKeys(t, "demo-user", k)
	f.apply(t, ActionUserRemoveKey, "", "demo-user", k.fp)
}

func TestThePersonBehindTheChangeIsNotLockedOut(t *testing.T) {
	k, other := newDemoKey(t, ""), newDemoKey(t, "")
	f := wayInFixture(t, 1002, false)
	f.giveKeys(t, "demo-admin", other)
	f.giveKeys(t, "demo-other", k)
	refusedWith(t, f, "lock you out", false, ActionUserRemoveKey, "demo-other", k.fp)
	// Root through su: nothing tells the person but the login the kernel remembers.
	f.runner.SudoUID = 0
	dir := filepath.Join(f.host.Proc, strconv.Itoa(os.Getpid()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "loginuid"), []byte("1002"), 0o600); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, f, "lock yourself", false, ActionUserLock, "demo-other")
	refusedWith(t, f, "lock you out", false, ActionUserRemoveKey, "demo-other", k.fp)
}
