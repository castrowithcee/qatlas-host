package notifier

import (
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestFollowIsOwnChannelsWithoutAFileAndKeepsWhatIsSet(t *testing.T) {
	dir := t.TempDir()
	f, err := OpenFollow(dir)
	if err != nil {
		t.Fatal(err)
	}
	if on, err := f.FollowsHost(); err != nil || on {
		t.Fatalf("without a file = %v, %v", on, err)
	}
	for _, want := range []bool{true, false} {
		if err := f.Set(want); err != nil {
			t.Fatal(err)
		}
		if on, err := f.FollowsHost(); err != nil || on != want {
			t.Fatalf("after Set(%v) = %v, %v", want, on, err)
		}
	}
	if errs := CheckFormats(dir); len(errs) != 0 {
		t.Fatalf("CheckFormats = %v", errs)
	}
}

func TestFollowUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", followSchema, `"follow_host":true`) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, FollowFile)
			formatnumtest.Seed(t, path, doc)
			f, err := OpenFollow(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.FollowsHost()
			formatnumtest.Refused(t, err, path)
			formatnumtest.Refused(t, f.Set(false), path)
			formatnumtest.Unchanged(t, path, doc)
			if errs := CheckFormats(dir); len(errs) != 1 {
				t.Fatalf("CheckFormats = %v", errs)
			}
		})
	}
}

func TestFollowAllowListsUsersInOrderAndTakesThemOff(t *testing.T) {
	dir := t.TempDir()
	a, err := OpenFollowAllow(dir)
	if err != nil {
		t.Fatal(err)
	}
	if users, err := a.Users(); err != nil || len(users) != 0 {
		t.Fatalf("without a file = %v, %v", users, err)
	}
	for _, u := range []string{"example-bob", "example-alice", "example-bob"} {
		if _, err := a.Set(u, true); err != nil {
			t.Fatal(err)
		}
	}
	if users, _ := a.Set("example-carol", false); len(users) != 2 || users[0] != "example-alice" || users[1] != "example-bob" {
		t.Fatalf("list = %v", users)
	}
	if ok, err := a.Allows("example-alice"); err != nil || !ok {
		t.Fatalf("Allows(alice) = %v, %v", ok, err)
	}
	if _, err := a.Set("example-alice", false); err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.Allows("example-alice"); ok {
		t.Fatal("alice is still on the list")
	}
	if err := CheckFollowAllowFormat(dir); err != nil {
		t.Fatal(err)
	}
}

func TestFollowAllowUnknownFormatNumberIsRefusedAndKept(t *testing.T) {
	for name, doc := range formatnumtest.Cases("schema", followAllowSchema, `"users":["example-alice"]`) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, FollowAllowFile)
			formatnumtest.Seed(t, path, doc)
			a, err := OpenFollowAllow(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = a.Users()
			formatnumtest.Refused(t, err, path)
			_, err = a.Set("example-bob", true)
			formatnumtest.Refused(t, err, path)
			formatnumtest.Unchanged(t, path, doc)
			formatnumtest.Refused(t, CheckFollowAllowFormat(dir), path)
		})
	}
}
