package hostchange

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const asideStamp = "20300102T030405Z"

// asideFixture is a file fixture whose root holds the directories of the stored state, as an invented host.
func asideFixture(t *testing.T) *fileFixture {
	t.Helper()
	f := newFileFixture(t)
	old := stateAsideRoot
	stateAsideRoot = f.root
	t.Cleanup(func() { stateAsideRoot = old })
	return f
}

func (f *fileFixture) stateFile(t *testing.T, rel, text string) string {
	t.Helper()
	p := filepath.Join(f.root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	mkfile(t, p, text, 0o600)
	return p
}

func TestStateAsideRenamesJournalsAndUndoes(t *testing.T) {
	f := asideFixture(t)
	// The last file is damaged: the action moves it as it is, whatever it holds.
	for i, rel := range []string{
		"var/lib/qhost-deploy/sources.json", "var/lib/qhost-deploy-alice/grants.json", "etc/qhost-hook/config.json",
		"etc/qhost-deploy/window.json", "var/lib/qhost-deploy/sources/ab12/engine.json", "var/lib/qhost-deploy/notify.json",
		"etc/qhost/station-permissions.json",
	} {
		text := `{"version":99}`
		if i == 5 {
			text = `{"schema":2,"channels":[`
		}
		p := f.stateFile(t, rel, text)
		q := AsideName(p, asideStamp)
		ino := statOf(t, p).Ino
		res := f.change(t, ActionStateAside, p, q)
		if !res.Entry.Reversible || res.Entry.Action != ActionStateAside ||
			strings.Join(res.Entry.Commands, ";") != "[builtin] file-rename "+p+" "+q {
			t.Fatalf("%s: %+v", rel, res.Entry)
		}
		if got, err := f.runner.Journal.Get(res.Entry.ID); err != nil || got.Args[0] != p || got.Result != ResultApplied {
			t.Fatalf("%s: journal %+v, error %v", rel, got, err)
		}
		wantGone(t, p)
		if content(t, q) != text || statOf(t, q).Ino != ino {
			t.Fatalf("%s: the file must be kept as it is", rel)
		}
		if undo := f.undo(t, res.Entry.ID); undo.Entry.Result != ResultApplied {
			t.Fatalf("%s: undo %+v", rel, undo.Entry)
		}
		wantGone(t, q)
		if statOf(t, p).Ino != ino {
			t.Fatalf("%s: the undo must bring the same file back", rel)
		}
	}
	if len(f.audited) != 14 {
		t.Errorf("audited %d entries, want 14", len(f.audited))
	}
}

func TestStateAsideFollowsNoLink(t *testing.T) {
	f := asideFixture(t)
	target := f.stateFile(t, "var/lib/qhost-deploy/real.json", "real")
	link := filepath.Join(f.root, "var/lib/qhost-deploy/sources.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	q := AsideName(link, asideStamp)
	_, err := f.runner.Apply(t.Context(), ActionStateAside, []string{link, q}, nil)
	if _, ok := isRefusal(err); !ok {
		t.Fatalf("want a refusal, got %v", err)
	}
	wantLink(t, link, target)
	wantGone(t, q)
	if content(t, target) != "real" {
		t.Error("the target of the link changed")
	}
	// A link in the folder chain is not followed either.
	other := filepath.Join(f.root, "elsewhere")
	mkdir(t, other, 0o755)
	mkfile(t, filepath.Join(other, "x.json"), "x", 0o600)
	if err := os.Symlink(other, filepath.Join(f.root, "etc")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(f.root, "etc/qhost-hook/x.json")
	if _, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p, AsideName(p, asideStamp)}, nil); err == nil {
		t.Error("a file below a linked folder was set aside")
	}
	if content(t, filepath.Join(other, "x.json")) != "x" {
		t.Error("the file behind the link changed")
	}
}

func TestStateAsideReplacesNothing(t *testing.T) {
	f := asideFixture(t)
	p := f.stateFile(t, "var/lib/qhost-deploy/sources.json", "new")
	q := f.stateFile(t, "var/lib/qhost-deploy/sources.json.aside-"+asideStamp, "kept")
	_, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p, q}, nil)
	if err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Fatalf("error %v", err)
	}
	if content(t, p) != "new" || content(t, q) != "kept" {
		t.Error("a file changed")
	}

	// An undo onto a source that exists again leaves both files as they are.
	q2 := AsideName(p, "20300102T030406Z")
	res := f.change(t, ActionStateAside, p, q2)
	mkfile(t, p, "again", 0o600)
	undo := f.undo(t, res.Entry.ID)
	if undo.Entry.Result != ResultFailed || content(t, p) != "again" || content(t, q2) != "new" {
		t.Fatalf("undo %+v", undo.Entry)
	}
}

func TestStateAsideRefusesWhatIsNoStoredStateFile(t *testing.T) {
	f := asideFixture(t)
	for _, rel := range []string{
		"etc/passwd", "etc/qhost/areas.json", "etc/qhost-host/x.json", "etc/qhost-deploy-alice/x.json", "etc/qhost-hook", "etc/qhost-hook/sub/../../passwd",
		"var/lib/qhost/audit.json", "var/lib/qhost-host/journal/x", "var/lib/qhost-deploy", "var/lib/qhost-deploy-/x.json",
		"var/lib/qhost-deployx/x.json", "home/alice/x.json", "usr/bin/qhost",
	} {
		p := filepath.Join(f.root, rel)
		if err := os.MkdirAll(filepath.Dir(filepath.Clean(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if filepath.Clean(p) == p {
			mkfile(t, p, "x", 0o600)
		}
		_, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p, AsideName(p, asideStamp)}, nil)
		if err == nil {
			t.Errorf("%s was set aside", rel)
		}
		wantGone(t, AsideName(p, asideStamp))
	}
	if content(t, filepath.Join(f.root, "etc/passwd")) != "x" {
		t.Error("etc/passwd changed")
	}
}

func TestStateAsideTakesOnlyTheNameWithTheStamp(t *testing.T) {
	f := asideFixture(t)
	p := f.stateFile(t, "var/lib/qhost-deploy/sources.json", "x")
	for _, q := range []string{
		p + ".old", p + ".aside-", p + ".aside-yesterday", p + ".aside-" + asideStamp + "/x",
		filepath.Join(f.root, "var/lib/qhost-deploy/other.json"), filepath.Join(f.root, "etc/passwd.aside-"+asideStamp),
	} {
		_, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p, q}, nil)
		wantArgError(t, q, err)
	}
	_, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p}, nil)
	wantArgError(t, "one argument", err)
	if content(t, p) != "x" {
		t.Error("the file changed")
	}
	if _, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p, p + ".aside-" + asideStamp + "-2"}, nil); err != nil {
		t.Errorf("a counter after the stamp: %v", err)
	}
}

func TestStateAsideRefusesADirectoryAndAMissingFile(t *testing.T) {
	f := asideFixture(t)
	dir := filepath.Join(f.root, "var/lib/qhost-deploy/sources")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, filepath.Join(f.root, "var/lib/qhost-deploy/missing.json")} {
		if _, err := f.runner.Apply(t.Context(), ActionStateAside, []string{p, AsideName(p, asideStamp)}, nil); err == nil {
			t.Errorf("%s was set aside", p)
		}
	}
}
