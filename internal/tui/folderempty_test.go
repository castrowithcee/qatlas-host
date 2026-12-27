package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const emptyDir = "/srv/empty-example"

// withEmptyDir adds a missing folder to the inspections of b: the case empty without an address, the case clone with
// one, as the service answers.
func withEmptyDir(b *fakeBackend) *fakeBackend {
	access := &control.SourceAccess{ModePath: "/srv", Owner: "root", Group: "root", Mode: "0755"}
	b.inspects[emptyDir] = control.SourceInspectResult{Path: emptyDir, Case: control.SourceCaseEmpty, Access: access, Stacks: []control.SourceStack{}}
	b.inspectsURL = map[string]control.SourceInspectResult{
		emptyDir: {Path: emptyDir, Case: control.SourceCaseClone, URL: repoURL, Access: access, Stacks: []control.SourceStack{}}}
	b.dirKeys[emptyDir] = control.KeyResult{Fingerprint: fingerprint}
	return b
}

func emptyBackend() *fakeBackend {
	b := foldersBackend()
	b.dirKeys = map[string]control.KeyResult{}
	return withEmptyDir(b)
}

func TestFolderAddOfAnEmptyFolderOffersBothWays(t *testing.T) {
	b := emptyBackend()
	m := newSettingsModel(t, b)
	send(m, addKeys(emptyDir)...)
	contains(t, m, "Create "+emptyDir+" as an empty stack folder, or clone a repository into it?", "case: empty",
		"created with owner root:root", "no remote", "create empty", "clone a repository")
	noChange(t, b)
	if m.set.form != nil || len(b.sourceAdds) != 0 || len(b.repoSet) != 0 {
		t.Fatalf("form %v, adds %v, binds %v", m.set.form, b.sourceAdds, b.repoSet)
	}
}

func TestFolderAddCreatesAnEmptyStackFolder(t *testing.T) {
	b := emptyBackend()
	m := newSettingsModel(t, b)
	send(m, addKeys(emptyDir)...)
	send(m, "y")
	if got := b.host.changes(); !slices.Equal(got, []string{"grant:" + emptyDir + ":true"}) {
		t.Fatalf("host changes = %v", got)
	}
	want := control.SourceAddArgs{Path: emptyDir}
	if len(b.sourceAdds) != 1 || b.sourceAdds[0].Path != want.Path || b.sourceAdds[0].URL != "" || len(b.sourceAdds[0].Files) != 0 {
		t.Fatalf("adds = %+v, want %+v", b.sourceAdds, want)
	}
	contains(t, m, "The stack folder "+emptyDir+" is added")
}

func TestFolderAddClonesAnEmptyFolderAfterTheChoice(t *testing.T) {
	b := emptyBackend()
	m := newSettingsModel(t, b)
	send(m, addKeys(emptyDir)...)
	send(m, "w")
	if m.set.form == nil || m.set.form.kind != formFolderURL {
		t.Fatal("no address asked for the clone")
	}
	send(m, typed(repoURL)...)
	send(m, "ctrl+s")
	if !slices.Equal(b.inspectURLs, []string{"", repoURL}) {
		t.Fatalf("inspections with the addresses %q, want one without and one with %q", b.inspectURLs, repoURL)
	}
	contains(t, m, "Trust this host key for", fingerprint)
	send(m, "y")
	contains(t, m, "Clone "+repoURL+" into "+emptyDir, "created with owner root:root")
	noChange(t, b)
	send(m, "y")
	if got := b.host.changes(); !slices.Equal(got, []string{"grant:" + emptyDir + ":true"}) {
		t.Fatalf("host changes = %v", got)
	}
	want := control.RepoSetArgs{URL: repoURL, Dir: emptyDir, Fingerprint: fingerprint}
	if len(b.repoSet) != 1 || b.repoSet[0] != want || len(b.sourceAdds) != 0 {
		t.Fatalf("binds = %+v, adds %+v, want %+v", b.repoSet, b.sourceAdds, want)
	}
}

func TestFolderAddOfAnEmptyFolderChangesNothingWithoutYes(t *testing.T) {
	for name, keySeq := range map[string][]string{
		"cancel":        keys("n"),
		"enter":         keys("enter"),
		"address form":  seq(keys("w"), typed(repoURL), keys("ctrl+s", "n")),
		"last question": seq(keys("w"), typed(repoURL), keys("ctrl+s", "y", "n")),
	} {
		t.Run(name, func(t *testing.T) {
			b := emptyBackend()
			m := newSettingsModel(t, b)
			send(m, seq(addKeys(emptyDir), keySeq)...)
			noChange(t, b)
			if len(b.repoSet) != 0 || len(b.sourceAdds) != 0 {
				t.Fatalf("binds %v, adds %v", b.repoSet, b.sourceAdds)
			}
		})
	}
}

func TestFolderAddOfAnEmptyFolderWithoutRootShowsTheCommandWithoutAddress(t *testing.T) {
	b := withEmptyDir(sudoFolders())
	m, f := sudoFolderModel(t, i18n.English, b, wideWidth, 50, map[string]string{
		"source inspect": inspectJSON(t, b.inspects[emptyDir], true, nil),
		"source add":     `{"id":"srv-empty-example","path":"` + emptyDir + `","kind":"local","head":"` + commitB + `","changed_paths":0}`})
	send(m, addKeys(emptyDir)...)
	wantCommands(t, m, f, inspectArgs(emptyDir))
	contains(t, m, "Create "+emptyDir+" as an empty stack folder", "created with owner root:root")
	add := []string{"source", "add", "--expect-effect", effectExample, "--yes", "--output", "json", "--", emptyDir}
	showsCommand(t, m, add)
	untouched(t, b)
	send(m, "y")
	wantCommands(t, m, f, inspectArgs(emptyDir), add)
	untouched(t, b)
	contains(t, m, "The stack folder "+emptyDir+" is added.")
}

func TestFolderAddOfAnEmptyFolderWithoutRootClonesWithTheAddressInspected(t *testing.T) {
	b := withEmptyDir(sudoFolders())
	replies := map[string]string{"source inspect": inspectJSON(t, b.inspects[emptyDir], true, nil), "repo probe": probeJSON,
		"source add": `{"url":"` + repoURL + `","dir":"` + emptyDir + `","host_key_fingerprint":"` + fingerprint + `","head":"` + commitA +
			`","cloned":true,"changed_paths":0}`}
	m, f := sudoFolderModel(t, i18n.English, b, wideWidth, 50, replies)
	plain := f.reports
	cloneInspect := inspectJSON(t, b.inspectsURL[emptyDir], true, nil)
	f.reports = func(argv []string) string {
		if len(argv) > 3 && argv[2] == "source" && argv[3] == "inspect" && slices.Contains(argv, "--url") {
			return cloneInspect
		}
		return plain(argv)
	}
	send(m, addKeys(emptyDir)...)
	send(m, "w")
	send(m, typed(repoURL)...)
	send(m, "ctrl+s")
	inspect := []string{"source", "inspect", "--url", repoURL, "--output", "json", "--", emptyDir}
	wantCommands(t, m, f, inspectArgs(emptyDir), inspect)
	showsCommand(t, m, probeArgs(repoURL))
	send(m, "y", "y")
	add := []string{"source", "add", "--url", repoURL, "--fingerprint", fingerprint, "--expect-effect", effectExample,
		"--yes", "--output", "json", "--", emptyDir}
	showsCommand(t, m, add)
	send(m, "y")
	wantCommands(t, m, f, inspectArgs(emptyDir), inspect, probeArgs(repoURL), add)
	untouched(t, b)
	contains(t, m, "The stack folder "+emptyDir+" is bound.")
}

// An empty source has a repository and no stack; the Stacks area lists it without a failure.
func TestFolderListShowsAnEmptySourceWithoutStacks(t *testing.T) {
	b := foldersBackend()
	b.status.Engine.Sources = append(b.status.Engine.Sources,
		control.SourceStatus{ID: "srv-empty-example", Path: emptyDir, Kind: control.SourceKindLocal, LastPoll: at(30, 14, 20), Head: commitB})
	m := newSettingsModel(t, b)
	send(m, toFolders...)
	onFolder(t, m, emptyDir)
	contains(t, m, emptyDir, "local")
	if toldFailure(m) != "" {
		t.Fatalf("failure %q", toldFailure(m))
	}
}

func TestGoldenStacksAddEmpty(t *testing.T) {
	goldenScreens(t, "stacks.add.empty", settingsRows, emptyBackend, addKeys(emptyDir)...)
}

func TestGoldenSudoFolderEmpty(t *testing.T) {
	replies := func(t *testing.T, b *fakeBackend) map[string]string {
		withEmptyDir(b)
		return map[string]string{"source inspect": inspectJSON(t, b.inspects[emptyDir], true, nil)}
	}
	goldenSudoFolder(t, "stacks.sudo.empty", replies, func(m *Model, _ *fakeRoot) { send(m, addKeys(emptyDir)...) })
}
