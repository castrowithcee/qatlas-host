package tui

import (
	"slices"
	"strings"
	"testing"
)

func TestBinaryAndLargeFilesOfferReplacingInsteadOfTheEditor(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/etc/demo-app/logo.bin", "is a binary file, which the editor does not open"},
		{"/etc/demo-app/dump.sql", "is larger than 1 MiB, which the editor does not open"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			m, f, e := editModel(t)
			editEntry(t, m, tc.path)
			containsFlat(t, m, tc.want)
			if len(e.reqs) != 0 || m.sys.fold.files.edit != nil || m.sys.fold.files.replace != nil {
				t.Fatalf("%d requests, replace %v before the answer", len(e.reqs), m.sys.fold.files.replace)
			}
			send(m, "n")
			if m.modal != nil || m.sys.fold.files.replace != nil || len(f.reqs) != 0 {
				t.Fatalf("cancel left a pick or asked root:\n%s", m.render())
			}
		})
	}
}

func TestReplaceChoosesTheSourceInTheBrowserAndAsksForFileReplace(t *testing.T) {
	m, f, _ := editModel(t)
	f.report, f.reports = appliedReport("file"), nil
	editEntry(t, m, "/etc/demo-app/logo.bin")
	send(m, "y")
	if m.sys.fold.files.replace == nil || !strings.Contains(toldNotice(m), "Choose the file that replaces /etc/demo-app/logo.bin") {
		t.Fatalf("no pick, notice %q", toldNotice(m))
	}
	// The first esc clears the filter that marked the target, the next two go up to the root.
	send(m, "esc", "esc", "esc")
	mark(t, m, "srv")
	send(m, "enter")
	mark(t, m, "media")
	send(m, "enter")
	mark(t, m, "motd.txt")
	send(m, "enter")
	containsFlat(t, m, "Replace the content of /etc/demo-app/logo.bin with the content of /srv/media/motd.txt.")
	if m.sys.fold.files.replace != nil || len(f.reqs) != 0 {
		t.Fatalf("pick not closed or root asked before the answer")
	}
	send(m, "y")
	if got, want := applied(t, f), []string{"file.replace", "/etc/demo-app/logo.bin", "/srv/media/motd.txt", "system-path"}; !slices.Equal(got, want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
}

func TestReplaceBeyondTheJournalAsksForPermanent(t *testing.T) {
	m, f, _ := editModel(t)
	f.report, f.reports = appliedReport("file"), nil
	browseTo(t, m, "/srv/media")
	m.sys.fold.files.replace = &fileReplace{path: "/srv/media/big.bin", size: bigTree}
	mark(t, m, "motd.txt")
	send(m, "enter")
	containsFlat(t, m, "cannot be undone")
	send(m, "y")
	if got, want := applied(t, f), []string{"file.replace", "/srv/media/big.bin", "/srv/media/motd.txt", "permanent"}; !slices.Equal(got, want) {
		t.Fatalf("arguments %q, want %q", got, want)
	}
}

func TestReplaceSourceMustBeARegularFileAndEscAtTheRootCancels(t *testing.T) {
	m, f, _ := editModel(t)
	browseTo(t, m, "/etc")
	m.sys.fold.files.replace = &fileReplace{path: "/etc/demo-app/logo.bin", size: 1}
	mark(t, m, "motd")
	send(m, "enter")
	if !strings.Contains(toldNotice(m), "is no regular file") || m.sys.fold.files.replace == nil || len(f.reqs) != 0 {
		t.Fatalf("link accepted as source, notice %q", toldNotice(m))
	}
	// The first esc clears the filter, the second goes up to the root and the third leaves it.
	send(m, "esc", "esc", "esc")
	if m.sys.fold.files.replace != nil {
		t.Fatalf("esc at the root kept the pick")
	}
}
