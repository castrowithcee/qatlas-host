package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// fakeACLFolders reads the folder with an invented ACL: ben may read and write, the group dev may read, and the
// mask holds ben down to read; new files get read for ada.
func fakeACLFolders(m *Model) {
	fakeHostFolders(m, 3)
	rx := hostadmin.ACLPerms{Read: true, Execute: true}
	rwx := hostadmin.ACLPerms{Read: true, Write: true, Execute: true}
	m.sys.fold.read = func(path string) (hostadmin.Folder, error) {
		f := demoFolder(path)
		yes := true
		f.ACL, f.GroupIsMask = &yes, true
		f.AccessACL = &hostadmin.ACLSet{Owner: rwx, Group: rx, Other: hostadmin.ACLPerms{}, Mask: &rx, Entries: []hostadmin.ACLEntry{
			{Kind: "user", Name: "ben", Perms: rwx, Effective: rx},
			{Kind: "group", Name: "dev", Perms: rx, Effective: rx}}}
		f.DefaultACL = &hostadmin.ACLSet{Owner: rwx, Group: rx, Mask: &rx, Entries: []hostadmin.ACLEntry{
			{Kind: "user", Name: "ada", Perms: rx, Effective: rx}}}
		return f, nil
	}
}

func TestFolderShowsItsACLWithTheLimitOfTheGroupLevel(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{
		i18n.English: {"User ben is given read, write, execute (rwx), but the group level limits this to: read, execute (r-x)",
			"Group dev may: read, execute (r-x)", "New files and folders inside get these extra rights:", "User ada may: read, execute (r-x)",
			"the group level above is the upper limit"},
		i18n.German: {"Benutzer ben erhält lesen, schreiben, ausführen (rwx), die Stufe der Gruppe begrenzt das aber auf: lesen, ausführen",
			"Neue Dateien und Ordner darin erhalten diese zusätzlichen Rechte:", "die Stufe der Gruppe oben die Obergrenze"},
	} {
		m, _ := systemModel(t, lang, wideWidth, 40)
		fakeACLFolders(m)
		toFolderPage(t, m)
		showFolder(t, m, "/srv/media")
		screen := flat(m.render())
		for _, w := range want {
			if !strings.Contains(screen, w) {
				t.Errorf("%s: the folder lacks %q:\n%s", lang, w, screen)
			}
		}
		if strings.Contains(screen, "does not change ACLs") || strings.Contains(screen, "ändert keine ACLs") {
			t.Errorf("%s: the old sentence on ACLs is still shown", lang)
		}
	}
}

func TestACLFormAsksWithOldAndNewAndRunsTheAction(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = appliedReport(hostchange.ActionFolderSetACL)
	fakeACLFolders(m)
	toFolderPage(t, m)
	showFolder(t, m, "/srv/media")
	// The entry of ben is chosen first; its level goes from read and write to nothing.
	send(m, "a", "down", "down", "pick:prev", "ctrl+s")
	if m.modal == nil {
		t.Fatalf("no confirmation:\n%s", m.render())
	}
	screen := flat(m.render())
	for _, want := range []string{"for this folder, user ben.", "Now: read, write, execute (rwx).", "Afterwards: nothing", "never lowered"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the confirmation lacks %q:\n%s", want, screen)
		}
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran before the answer: %v", f.reqs)
	}
	send(m, "y")
	want := []string{"apply", "--confirm", "--output", "json", "--", hostchange.ActionFolderSetACL, "/srv/media", "access:user:ben=---"}
	if got := f.lastArgs(t); !slices.Equal(got, want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
}

func TestACLFormRefusesToRemoveAnEntryThatIsNotThere(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	fakeHostFolders(m, 1)
	toFolderPage(t, m)
	showFolder(t, m, "/srv/media")
	send(m, "a", "down", "down", "pick:next", "pick:next", "ctrl+s")
	if m.modal != nil || m.set.form == nil || !strings.Contains(flat(m.render()), "has no entry to remove.") {
		t.Fatalf("want the form with its problem:\n%s", m.render())
	}
	if len(f.reqs) != 0 {
		t.Fatalf("something ran: %v", f.reqs)
	}
}

func TestACLChangeBelowCountsAndPassesRecursive(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = appliedReport(hostchange.ActionFolderSetACL)
	fakeACLFolders(m)
	toFolderPage(t, m)
	showFolder(t, m, "/srv/media")
	send(m, "a", "down", "down", "down", "pick:next", "ctrl+s")
	if m.modal == nil || !strings.Contains(flat(m.render()), "3 entries change: the folder and everything below it.") {
		t.Fatalf("want the count in the confirmation:\n%s", m.render())
	}
	send(m, "y")
	want := []string{"apply", "--confirm", "--output", "json", "--", hostchange.ActionFolderSetACL, "/srv/media", "access:user:ben=r-x", "recursive"}
	if got := f.lastArgs(t); !slices.Equal(got, want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
}
