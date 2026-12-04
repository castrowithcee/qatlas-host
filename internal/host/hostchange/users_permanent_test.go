package hostchange

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// overridable is every refusal of an undo that could not be exact, as the three changes meet it.
var overridable = []struct {
	name  string
	id    string
	args  []string
	setup func(*userFixture)
}{
	{"delete: shared UID", ActionUserDelete, []string{"demo-user"}, func(f *userFixture) {
		f.users = append(f.users, worldUser{"demo-alias", 1001, 2001, "/nonexistent", "*", "19000"})
	}},
	{"delete: own group is primary of another", ActionUserDelete, []string{"demo-user"}, func(f *userFixture) {
		f.users = append(f.users, worldUser{"demo-twin", 1500, 1001, "/nonexistent", "*", "19000"})
	}},
	{"delete: unusual home", ActionUserDelete, []string{"demo-user"}, func(f *userFixture) {
		f.user("demo-user").home = f.dir + "/home/../home/demo-user"
	}},
	{"delete: unusual comment", ActionUserDelete, []string{"demo-user"}, func(f *userFixture) { f.gecos["demo-user"] = "a\tb" }},
	{"delete: empty password", ActionUserDelete, []string{"demo-user"}, func(f *userFixture) { f.user("demo-user").hash = "" }},
	{"delete with home: shared UID", ActionUserDelete, []string{"demo-user", "with-home"}, func(f *userFixture) {
		f.users = append(f.users, worldUser{"demo-alias", 1001, 2001, "/nonexistent", "*", "19000"})
	}},
	{"lock: empty password", ActionUserLock, []string{"demo-user"}, func(f *userFixture) { f.user("demo-user").hash = "" }},
	{"lock: unusual expiry", ActionUserLock, []string{"demo-user"}, func(f *userFixture) { f.expires["demo-user"] = "2030-01-01" }},
	{"group: shared GID", ActionGroupDelete, []string{"projects"}, func(f *userFixture) {
		f.groups = append(f.groups, worldGroup{"demo-twin", 2000, nil})
	}},
	{"group: member without an account", ActionGroupDelete, []string{"media"}, func(f *userFixture) {
		f.group("media").members = []string{"demo-user", "demo-gone"}
	}},
	{"group: password", ActionGroupDelete, []string{"projects"}, func(f *userFixture) { f.gshadow["projects"] = "$6$demo:" }},
	{"group: administrators", ActionGroupDelete, []string{"projects"}, func(f *userFixture) { f.gshadow["projects"] = "!:demo-admin" }},
}

func TestPermanentLiftsEveryRefusalOfAnInexactUndoAndTheUndoIsRefused(t *testing.T) {
	for _, tc := range overridable {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserFixture(t, 1000)
			tc.setup(f)
			f.flush()
			_, err := f.runner.Apply(context.Background(), tc.id, tc.args, nil)
			var refusal *RefusedError
			if !errors.As(err, &refusal) || refusal.Override != OptionPermanent {
				t.Fatalf("err %v, want a refusal that permanent lifts", err)
			}
			if len(f.calls) != 0 {
				t.Fatalf("something ran: %q", f.calls)
			}
			res := f.apply(t, tc.id, "", append(append([]string{}, tc.args...), OptionPermanent)...)
			if res.Entry.Reversible || res.Entry.NotReversible == "" {
				t.Errorf("entry %+v is reversible", res.Entry)
			}
			if !strings.Contains(res.Entry.Sentence, "cannot be undone") {
				t.Errorf("sentence %q", res.Entry.Sentence)
			}
			if _, err := f.runner.Undo(context.Background(), res.Entry.ID); err == nil || !strings.Contains(err.Error(), "cannot be undone") {
				t.Errorf("undo err %v", err)
			}
			if _, err := f.runner.PreviewUndo(res.Entry.ID); err == nil {
				t.Error("the preview of the undo is offered")
			}
		})
	}
}

func TestPermanentNeverLiftsProtectionsOrRunningProcesses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		actor  int
		id     string
		args   []string
		setup  func(*userFixture)
		reason string
	}{
		{"own account", 1001, ActionUserDelete, []string{"demo-user"}, nil, "your own account"},
		{"own account with home", 1001, ActionUserDelete, []string{"demo-user", "with-home"}, nil, "your own account"},
		{"lock yourself", 1001, ActionUserLock, []string{"demo-user"}, nil, "lock yourself"},
		{"last administrator", 1000, ActionUserDelete, []string{"demo-other"}, func(f *userFixture) {
			f.group("qhost").members = []string{"demo-other"}
		}, "last administrator"},
		{"last administrator locked", 1000, ActionUserLock, []string{"demo-other"}, func(f *userFixture) {
			f.group("qhost").members = []string{"demo-other"}
		}, "last administrator"},
		{"running process", 1000, ActionUserDelete, []string{"demo-user"}, func(f *userFixture) { f.process(4711, 1001, 1001) }, "running processes"},
		{"running process with home", 1000, ActionUserDelete, []string{"demo-user", "with-home"}, func(f *userFixture) { f.process(4711, 1001, 1001) }, "running processes"},
		{"sudo group", 1000, ActionGroupDelete, []string{"sudo"}, nil, "never deleted"},
		{"qhost group", 1000, ActionGroupDelete, []string{"qhost"}, nil, "never deleted"},
		{"primary group of a user", 1000, ActionGroupDelete, []string{"demo-user"}, nil, "primary group of demo-user"},
		{"home that cannot be named", 1000, ActionUserDelete, []string{"demo-user", "with-home"}, func(f *userFixture) {
			f.user("demo-user").home = f.dir + "/home/../home/demo-user"
		}, "is unusual and is not deleted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserFixture(t, tc.actor)
			if tc.setup != nil {
				tc.setup(f)
				f.flush()
			}
			_, err := f.runner.Apply(context.Background(), tc.id, append(append([]string{}, tc.args...), OptionPermanent), nil)
			var refusal *RefusedError
			if !errors.As(err, &refusal) || !strings.Contains(err.Error(), tc.reason) || refusal.Override != "" {
				t.Fatalf("err %v, want a refusal %q that nothing lifts", err, tc.reason)
			}
			if len(f.calls) != 0 || f.journalText(t) != "" {
				t.Errorf("something ran: %q", f.calls)
			}
		})
	}
}

func TestPermanentOnAnExactCaseStillRecordsNothingToRestore(t *testing.T) {
	f := newUserFixture(t, 1000)
	res := f.apply(t, ActionUserDelete, "", "demo-user", OptionPermanent)
	if res.Entry.Reversible || strings.Contains(string(res.Entry.Previous), "hash") {
		t.Errorf("entry %+v", res.Entry)
	}
}
