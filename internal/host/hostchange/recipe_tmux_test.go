package hostchange

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// tmuxFixture is a file fixture with the tmux action and a passwd file that lists the demo users, whose homes
// lie in the temporary tree. Every file belongs to the user running the test, so a user entry with another UID
// stands for a home that belongs to someone else.
type tmuxFixture struct {
	*fileFixture
	home string
}

func newTmuxFixture(t *testing.T) *tmuxFixture {
	t.Helper()
	f := newFileFixture(t)
	home := filepath.Join(f.root, "home")
	mkdir(t, home, 0o755)
	mkdir(t, filepath.Join(f.root, "etc"), 0o755)
	old := tmuxSystemConf
	tmuxSystemConf = filepath.Join(f.root, "etc", "tmux.conf")
	oldOwner := tmuxSystemOwner
	tmuxSystemOwner = os.Getuid()
	t.Cleanup(func() { tmuxSystemConf, tmuxSystemOwner = old, oldOwner })
	passwd := filepath.Join(f.root, "passwd")
	uid := os.Getuid()
	lines := fmt.Sprintf("demo-user:x:%d:%d::%s:/bin/sh\nother-user:x:%d:%d::%s:/bin/sh\nsystem-user:x:%d:%d::/etc:/bin/sh\n",
		uid, uid, home, uid+1, uid, home, uid, uid)
	if err := os.WriteFile(passwd, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := registerTmuxConfigAction(f.runner.Registry, &hostadmin.Host{PasswdPath: passwd, GroupPath: passwd}); err != nil {
		t.Fatal(err)
	}
	return &tmuxFixture{fileFixture: f, home: home}
}

func (f *tmuxFixture) apply(t *testing.T, content string, args ...string) (Result, error) {
	t.Helper()
	return f.runner.Apply(t.Context(), ActionRecipeTmuxConfig, args, []byte(content))
}

func TestTmuxConfigReplacesTheFileOfAUserAndTheUndoPutsItBack(t *testing.T) {
	f := newTmuxFixture(t)
	conf := filepath.Join(f.home, ".tmux.conf")
	mkfile(t, conf, "set -g mouse off\n", 0o600)
	res, err := f.apply(t, "set -g mouse on\n", WordUser, "demo-user")
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed {
		t.Fatalf("apply: %v %+v", err, res.Entry)
	}
	if got := content(t, conf); got != "set -g mouse on\n" {
		t.Fatalf("the file holds %q", got)
	}
	if m := statOf(t, conf).Mode & 0o777; m != 0o600 {
		t.Fatalf("the mode changed to %o", m)
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if got := content(t, conf); got != "set -g mouse off\n" {
		t.Fatalf("the undo left %q", got)
	}
}

func TestTmuxConfigCreatesAMissingFileAndTheUndoRemovesIt(t *testing.T) {
	f := newTmuxFixture(t)
	conf := filepath.Join(f.home, ".tmux.conf")
	res, err := f.apply(t, "", WordUser, "demo-user", WordBase)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("apply: %v %+v", err, res.Entry)
	}
	if got := content(t, conf); got != string(recipes.TmuxBaseConfig()) {
		t.Fatalf("the file does not hold the base configuration: %q", got)
	}
	if statOf(t, conf).Uid != statOf(t, f.home).Uid {
		t.Fatal("the new file does not belong to the owner of the home folder")
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(conf); !os.IsNotExist(err) {
		t.Fatalf("the undo left the file: %v", err)
	}
}

func TestTmuxConfigWritesTheSystemFile(t *testing.T) {
	f := newTmuxFixture(t)
	mkfile(t, tmuxSystemConf, "old\n", 0o644)
	res, err := f.apply(t, "new\n", WordSystem)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("apply: %v %+v", err, res.Entry)
	}
	if content(t, tmuxSystemConf) != "new\n" {
		t.Fatal("the system file was not written")
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if content(t, tmuxSystemConf) != "old\n" {
		t.Fatal("the undo did not restore the system file")
	}
}

func TestTmuxConfigRefusesWhatIsNotTheFileOfTheChosenUser(t *testing.T) {
	f := newTmuxFixture(t)
	victim := filepath.Join(f.root, "victim")
	mkfile(t, victim, "keep\n", 0o600)
	if err := os.Symlink(victim, filepath.Join(f.home, ".tmux.conf")); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"a link as the file":     {[]string{WordUser, "demo-user"}, "link"},
		"an unknown user":        {[]string{WordUser, "no-one"}, "no local user"},
		"a home of someone else": {[]string{WordUser, "other-user"}, "does not belong"},
		"a home in /etc":         {[]string{WordUser, "system-user"}, "not a folder of its own"},
		"a path as the user":     {[]string{WordUser, "../etc"}, "not a valid user name"},
		"no target":              {nil, "needs"},
		"junk after the target":  {[]string{WordSystem, "/etc/passwd"}, "takes only"},
	} {
		if _, err := f.apply(t, "x\n", c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
	if content(t, victim) != "keep\n" {
		t.Fatal("a refused change wrote through the link")
	}
}

func TestTmuxConfigRefusesBinaryContentBeforeItRuns(t *testing.T) {
	f := newTmuxFixture(t)
	if _, err := f.apply(t, "a\x00b", WordSystem); err == nil {
		t.Fatal("binary content was accepted")
	}
}
