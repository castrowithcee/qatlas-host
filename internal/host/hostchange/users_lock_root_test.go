package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// giveKey stores a fresh key in the authorized_keys of an invented user.
func giveKey(t *testing.T, f *userFixture, name string) {
	t.Helper()
	dir := filepath.Join(f.dir, "home", name, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "authorized_keys"), []byte(newDemoKey(t, "demo").line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLockRootLocksThePasswordOnlyAndUndoRestoresExactly(t *testing.T) {
	f := newUserFixture(t, 1000)
	giveKey(t, f, "demo-admin")
	res := f.apply(t, ActionUserLock, "", "root")
	sameList(t, "lock", f.calls, []string{"usermod -L root"})
	if f.user("root").hash != "!$6$demo-root" || f.expires["root"] != "" || res.Entry.Check != CheckPassed {
		t.Fatalf("%+v %v", f.user("root"), f.expires)
	}
	if strings.Contains(res.Entry.Sentence, "no login is possible") {
		t.Errorf("sentence %q", res.Entry.Sentence)
	}
	f.calls = nil
	f.undo(t, res.Entry.ID)
	sameList(t, "undo", f.calls, []string{"usermod -U -e -1 root"})
	if f.user("root").hash != "$6$demo-root" || f.expires["root"] != "" {
		t.Fatalf("not restored: %+v %v", f.user("root"), f.expires)
	}
}

func TestLockRootRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		setup  func(*userFixture)
		reason string
	}{
		{"no administrator has a key", []string{"root"}, nil, "no other administrator"},
		{"the administrator with a key has ended", []string{"root"}, func(f *userFixture) {
			giveKey(t, f, "demo-admin")
			f.expires["demo-admin"] = "1"
			f.flush()
		}, "no other administrator"},
		{"the administrator with a key has a locked password", []string{"root"}, func(f *userFixture) {
			giveKey(t, f, "demo-admin")
			f.user("demo-admin").hash = "!$6$demo-admin"
			f.flush()
		}, "no other administrator"},
		{"the key belongs to a plain user", []string{"root"}, func(f *userFixture) { giveKey(t, f, "demo-user") }, "no other administrator"},
		{"already locked", []string{"root"}, func(f *userFixture) {
			giveKey(t, f, "demo-admin")
			f.user("root").hash = "!"
			f.flush()
		}, "locked already"},
		{"permanent", []string{"root", OptionPermanent}, nil, "always recorded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserFixture(t, 1000)
			if tc.setup != nil {
				tc.setup(f)
			}
			_, err := f.runner.Apply(context.Background(), ActionUserLock, tc.args, nil)
			if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("err %v, want %q", err, tc.reason)
			}
			if len(f.calls) != 0 || f.journalText(t) != "" {
				t.Errorf("something ran: %q", f.calls)
			}
		})
	}
}
