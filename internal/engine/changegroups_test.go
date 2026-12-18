package engine

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// UnfitPaths of the fake judges by the name: *.pem is a secret and *.link no regular file.
func (f *fakeCopy) UnfitPaths(paths []string) (map[string]gitrepo.Unfit, error) {
	out := map[string]gitrepo.Unfit{}
	for _, p := range paths {
		switch path.Ext(p) {
		case ".pem":
			out[p] = gitrepo.UnfitSecret
		case ".link":
			out[p] = gitrepo.UnfitNotRegular
		}
	}
	return out, nil
}

func writeCompose(t *testing.T, r *rig, stack, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.wc, stack, "compose.yaml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const appCompose = "services:\n  app:\n    image: registry.example.test/demo/app:${APP_VERSION}\n"

// groupLine is a ChangeGroup in one line: the stacks, the reason with what it is about, and the files.
func groupLine(g ChangeGroup) string {
	var files []string
	for _, c := range g.Changes {
		files = append(files, c.Path)
	}
	return strings.Join([]string{strings.Join(g.Stacks, "+"), g.Held, g.HeldBy, strings.Join(files, ",")}, "|")
}

func groupLines(t *testing.T, r *rig) []string {
	t.Helper()
	got, err := r.eng.GroupedChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.Head != commit(1) {
		t.Fatalf("head = %s", got.Head)
	}
	var out []string
	for _, g := range got.Groups {
		out = append(out, groupLine(g))
	}
	return out
}

func TestGroupedChangesJoinStacksThatShareAFile(t *testing.T) {
	r := newRig(t, "api", "db", "mail", "web")
	for _, name := range []string{"api", "web"} {
		writeCompose(t, r, name, appCompose+"    env_file: ../shared/common.env\n")
	}
	r.deployAll()
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{
			{Code: " M", Path: "web/.env"}, {Code: " M", Path: "db/.env"}, {Code: "??", Path: "README.md"}, {Code: " M", Path: "api/.env"},
			{Code: " D", Path: "gone/compose.yaml"}, {Code: " M", Path: stacks.SettingsPath("db")}, {Code: " M", Path: "shared/common.env"},
		}
	})
	want := []string{
		"api+web|||api/.env,shared/common.env,web/.env",
		"db|||" + stacks.SettingsPath("db") + ",db/.env",
		"|||README.md,gone/compose.yaml",
	}
	if got := groupLines(t, r); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	// Without the shared file the two stacks stand alone.
	r.copy.set(func(f *fakeCopy) { f.changes = f.changes[:4] })
	want = []string{"api|||api/.env", "db|||db/.env", "web|||web/.env", "|||README.md"}
	if got := groupLines(t, r); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
}

func TestGroupedChangesNameWhatHoldsAGroupAndLeaveTheOthersReady(t *testing.T) {
	r := newRig(t, "bad", "busy", "key", "link", "merge", "web")
	r.deployAll()
	writeCompose(t, r, "bad", "services: [\n")
	release, err := r.eng.claim("busy", "run")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r.copy.set(func(f *fakeCopy) {
		f.changes = []gitrepo.Change{
			{Code: " M", Path: "bad/compose.yaml"}, {Code: " M", Path: "busy/.env"}, {Code: "??", Path: "key/tls.pem"},
			{Code: "??", Path: "link/a.link"}, {Code: "UU", Path: "merge/.env"}, {Code: " M", Path: "web/.env"},
		}
	})
	want := []string{
		"bad|unreadable|bad|bad/compose.yaml", "busy|run-active|busy|busy/.env", "key|secret-like|key/tls.pem|key/tls.pem",
		"link|not-regular|link/a.link|link/a.link", "merge|conflict|merge/.env|merge/.env", "web|||web/.env",
	}
	if got := groupLines(t, r); !slices.Equal(got, want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	// An operation left open can touch every file, so it holds every group.
	r.copy.set(func(f *fakeCopy) { f.conflict = gitrepo.Conflict{Operation: gitrepo.OpMerge} })
	for _, line := range groupLines(t, r) {
		if !strings.Contains(line, "|conflict||") {
			t.Errorf("group = %q", line)
		}
	}
}

func stateOf(t *testing.T, r *rig) string {
	t.Helper()
	got, err := r.eng.GroupedChanges(t.Context())
	if err != nil || len(got.Groups) != 1 {
		t.Fatalf("groups = %+v, %v", got.Groups, err)
	}
	return got.Groups[0].State
}

func TestGroupedChangesStateFollowsTheFilesNotTheHead(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	env := filepath.Join(r.wc, "web", ".env")
	write := func(text string) {
		if err := os.WriteFile(env, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("A=1\n")
	r.copy.set(func(f *fakeCopy) { f.changes = []gitrepo.Change{{Code: " M", Path: "web/.env"}} })
	first := stateOf(t, r)
	if len(first) != 64 || stateOf(t, r) != first {
		t.Fatalf("state = %q, then %q", first, stateOf(t, r))
	}
	r.copy.set(func(f *fakeCopy) { f.head = commit(2) })
	if got := stateOf(t, r); got != first {
		t.Errorf("a moved head changed the state: %q", got)
	}
	write("A=2\n")
	if got := stateOf(t, r); got == first || got == "" {
		t.Errorf("a changed content kept the state: %q", got)
	}
	// A file that cannot be hashed leaves the state empty and the group listed.
	if err := os.Remove(env); err != nil {
		t.Fatal(err)
	}
	if got := stateOf(t, r); got != "" {
		t.Errorf("state of a vanished file = %q", got)
	}
}
