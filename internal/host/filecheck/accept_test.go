package filecheck

import (
	"errors"
	"os"
	"testing"
)

func TestAcceptTakesWhatWasSeen(t *testing.T) {
	w := newWorld(t)
	w.expect()
	w.write("/etc/hosts", "two\n")
	w.write("/etc/demo.conf", "two\n")
	w.write("/usr/bin/planted", "x")
	w.remove("/etc/group")
	r := w.expect("/etc changed 2 demo.conf hosts", "/etc deleted 1 group", "/usr/bin new 1 planted")
	accept := func(id string, want int) {
		t.Helper()
		if n, err := Accept(w.Dir, id, os.Getgid()); n != want || (err != nil) != (want == 0) || want == 0 && !errors.Is(err, ErrNoChange) {
			t.Fatalf("%s: %d, %v", id, n, err)
		}
	}
	// It changes again after the run that showed it: only what was shown is taken.
	w.write("/etc/hosts", "three\n")
	accept(FileID(r.Groups[0].Files[1].ID), 1)
	if got := open(w.result()); got != "/etc changed 1 demo.conf\n/etc deleted 1 group\n/usr/bin new 1 planted" {
		t.Errorf("open\n%s", got)
	}
	accept(FileID(r.Groups[0].Files[1].ID), 0)
	accept(GroupID(r.Groups[0].ID), 0) // it is another group now
	accept(GroupID(r.Groups[1].ID), 1)
	next := w.expect("/etc changed 2 hosts demo.conf", "/usr/bin new 1 planted")
	if next.Groups[0].New != 1 {
		t.Errorf("the new content is not new: %+v", next.Groups[0])
	}
	// A run between the look and the acceptance finds another content: the number of then means nothing any more.
	w.write("/usr/bin/planted", "y")
	w.run()
	accept(FileID(next.Groups[1].Files[0].ID), 0)
	accept("f0", 0)
	accept("12", 0)
	r = w.result()
	accept(GroupID(r.Groups[0].ID), 2)
	accept(GroupID(r.Groups[1].ID), 1)
	w.expect()
	w.write("/etc/hosts", "one\n")
	w.expect("/etc changed 1 hosts")
}

func TestAcceptWithoutAStateFindsNothing(t *testing.T) {
	if _, err := Accept(t.TempDir(), "g1", os.Getgid()); !errors.Is(err, ErrNoChange) {
		t.Error(err)
	}
}
