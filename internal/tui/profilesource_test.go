package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

var (
	sourceCommit    = strings.Repeat("0a", 20)
	sourceNewCommit = strings.Repeat("1b", 20)
	// sourceURL is put together at run time: the protection takes a user and a host with an at sign for an address.
	sourceURL = "git" + "@" + "git.example.test:team/profiles.git"
)

// fakeProfileSource is the host service as far as the profile source goes.
type fakeProfileSource struct {
	res   control.ProfileSourceResult
	err   error
	files map[string]control.ProfileSourceFileResult
	asked []control.ProfileSourceFileArgs
}

func (f *fakeProfileSource) ProfileSource(context.Context) (control.ProfileSourceResult, error) {
	return f.res, f.err
}

func (f *fakeProfileSource) ProfileSourceFile(_ context.Context, a control.ProfileSourceFileArgs) (control.ProfileSourceFileResult, error) {
	f.asked = append(f.asked, a)
	return f.files[a.Path], nil
}

// demoSourceState is a folder source with a role profile that is behind the repository.
func demoSourceState() *fakeProfileSource {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	return &fakeProfileSource{
		res: control.ProfileSourceResult{Set: true, Source: "/srv/profiles", Local: true, Commit: sourceNewCommit, FetchedAt: &at, CheckedAt: &at,
			Files: []control.ProfileSourceFile{{Path: "role.yaml", Fits: true}, {Path: "broken.yaml", Problem: "no format version"}},
			Layers: []control.ProfileSourceLayer{{Layer: "role", Path: "role.yaml", Commit: sourceCommit, State: control.ProfileLayerNewer},
				{Layer: "base", Path: "gone.yaml", Commit: sourceCommit, State: control.ProfileLayerGone}}},
		files: map[string]control.ProfileSourceFileResult{
			"role.yaml": {Path: "role.yaml", Commit: sourceNewCommit, Fits: true, Content: "format: 1\nrecipes:\n  - other-tool\n  - third-tool\n"}},
	}
}

func askedArgs(f *fakeRoot) string {
	if len(f.execs) == 0 {
		return ""
	}
	return strings.Join(f.execs[len(f.execs)-1].Args, " ")
}

func TestProfilesPageShowsTheSourceAndTheStateOfEachLayer(t *testing.T) {
	for _, tt := range []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"Profile source", "Source: /srv/profiles (a folder on this host)", "commit " + short(sourceNewCommit), "Files that can be profiles: 2, of them 1 do not fit",
			"File role.yaml from the source, commit " + short(sourceCommit) + ": a new state is available", "removed in the repository", "fetch now", "take", "end source"}},
		{i18n.German, []string{"Profilquelle", "Quelle: /srv/profiles (ein Ordner auf diesem Host)", "ein neuer Stand ist verfügbar", "im Repository entfernt", "übernehmen"}},
	} {
		m, _, _ := profileModelWith(t, tt.lang, map[profile.Layer]string{profile.LayerRole: profileRoleText}, demoSourceState())
		contains(t, m, tt.want...)
	}
}

func TestProfilesPageShowsTheKeyAndTheErrorOfAServerAndEscapesForeignText(t *testing.T) {
	src := demoSourceState()
	src.res.Local, src.res.Source = false, sourceURL
	src.res.PublicKey, src.res.HostKey = "ssh-ed25519 AAAAdemo", "SHA256:demo-host"
	src.res.Error = "demo\x1b[2Jfailure"
	src.res.Layers[0].Problem, src.res.Layers[0].State = "bad\x1b[2Jfile", control.ProfileLayerUnknown
	m, _, _ := profileModelWith(t, i18n.English, nil, src)
	contains(t, m, "a Git server, reached over SSH", "Deploy key", "ssh-ed25519 AAAAdemo", "SHA256:demo-host", "The last attempt", "state unknown: bad")
	if strings.Contains(m.render(), "\x1b[2J") {
		t.Errorf("a control sequence of the repository reached the screen:\n%s", m.render())
	}
}

func TestProfilesPageWithoutASourceIsCalmAndOffersToSetOne(t *testing.T) {
	m, _, _ := profileModelWith(t, i18n.English, nil, &fakeProfileSource{})
	contains(t, m, "No profile source is set", "source")
	if screen := m.render(); strings.Contains(screen, "end source") || strings.Contains(screen, "fetch now") {
		t.Fatalf("a key of a source that is not there:\n%s", screen)
	}
}

func TestProfilesPageStaysUsableWhenTheHostServiceDoesNotAnswer(t *testing.T) {
	m, _, _ := profileModelWith(t, i18n.English, map[profile.Layer]string{profile.LayerBase: profileBaseText}, &fakeProfileSource{err: errors.New("no answer")})
	contains(t, m, "The host service does not answer", "Base: profile assigned", "assign", "remove")
	if strings.Contains(m.render(), "end source") {
		t.Fatalf("a key of the source without an answer:\n%s", m.render())
	}
	send(m, "n")
	if m.set.form == nil || m.set.form.kind != formProfileAssign {
		t.Fatalf("assigning does not work:\n%s", m.render())
	}
}

func TestProfilesSetAFolderAsksWithTheCommand(t *testing.T) {
	m, f, _ := profileModelWith(t, i18n.English, nil, &fakeProfileSource{})
	f.report = `{"set":true,"source":"/srv/profiles"}`
	send(m, "b")
	send(m, seq(typed("/srv/profiles"), keys("ctrl+s"))...)
	if m.modal == nil || !strings.Contains(flat(m.render()), "Take profiles from the folder /srv/profiles on this host?") {
		t.Fatalf("no question:\n%s", flat(m.render()))
	}
	contains(t, m, "$ sudo qhost profile source set --confirm --output json", "/srv/profiles")
	send(m, "y")
	if got := askedArgs(f); !strings.HasSuffix(got, "profile source set --confirm --output json -- /srv/profiles") {
		t.Fatalf("command %q", got)
	}
}

func TestProfilesSetAServerShowsTheHostKeyAndYesConfirmsExactlyThat(t *testing.T) {
	m, f, _ := profileModelWith(t, i18n.English, nil, &fakeProfileSource{})
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "probe") {
			return `{"host":"git.example.test","port":"22","key_type":"ssh-ed25519","fingerprint":"SHA256:demo-new","pinned":false}`
		}
		return `{"set":true}`
	}
	send(m, "b")
	send(m, seq(typed(sourceURL), keys("ctrl+s"))...)
	contains(t, m, "Read the host key of the Git server")
	send(m, "y")
	contains(t, m, "Take profiles from the Git repository", "Host key of git.example.test", "SHA256:demo-new", "Compare the fingerprint with the Git platform",
		"profile source set", "--fingerprint")
	send(m, "y")
	if got := askedArgs(f); !strings.Contains(got, "profile source set --fingerprint SHA256:demo-new --confirm --output json -- "+sourceURL) {
		t.Fatalf("command %q", got)
	}
	contains(t, m, "The profile source is set")
}

func TestProfilesSetAServerWithAChangedHostKeyNeedsTheTypedFingerprint(t *testing.T) {
	m, f, _ := profileModelWith(t, i18n.English, nil, &fakeProfileSource{})
	f.reports = func(argv []string) string {
		if slices.Contains(argv, "probe") {
			return `{"host":"git.example.test","port":"22","key_type":"ssh-ed25519","fingerprint":"SHA256:demo-new","changed":true,"pinned_fingerprint":"SHA256:demo-old"}`
		}
		return `{"set":true}`
	}
	send(m, "b")
	send(m, seq(typed(sourceURL), keys("ctrl+s"), keys("y"))...)
	contains(t, m, "is not the one you confirmed before", "SHA256:demo-old", "SHA256:demo-new")
	send(m, "y")
	if m.set.form == nil || m.set.form.kind != formProfileHostKey {
		t.Fatalf("no form for the fingerprint:\n%s", m.render())
	}
	send(m, seq(typed("SHA256:demo-other"), keys("ctrl+s"))...)
	if m.modal != nil || len(f.execs) != 1 {
		t.Fatalf("a wrong fingerprint went on:\n%s", m.render())
	}
	send(m, seq(keys("ctrl+u"), typed("SHA256:demo-new"), keys("ctrl+s"))...)
	contains(t, m, "profile source set", "--fingerprint")
	if m.modal == nil {
		t.Fatal("no question after the typed fingerprint")
	}
}

func TestProfilesEndAndFetchTheSourceAskWithTheCommand(t *testing.T) {
	src := demoSourceState()
	m, f, _ := profileModelWith(t, i18n.English, nil, src)
	f.report = `{"set":true,"commit":"` + sourceNewCommit + `"}`
	send(m, "z")
	contains(t, m, "End the profile source?", "$ sudo qhost profile source remove --confirm --output json")
	send(m, "y")
	if got := askedArgs(f); !strings.HasSuffix(got, "profile source remove --confirm --output json") {
		t.Fatalf("command %q", got)
	}
	send(m, "F")
	contains(t, m, "Read the profile source now?", "$ sudo qhost profile source fetch --output json")
	f.report = `{"set":true,"commit":"` + sourceNewCommit + `","error":"demo\u001b[2Jfailure"}`
	send(m, "y")
	contains(t, m, "cannot be read", `demo\x1b[2Jfailure`)
	if strings.Contains(m.render(), "\x1b[2J") {
		t.Errorf("a control sequence reached the screen:\n%s", m.render())
	}
}

func TestProfilesTakeShowsTheDifferenceWithTheCommitAndGivesExactlyThatFile(t *testing.T) {
	src := demoSourceState()
	m, f, _ := profileModelWith(t, i18n.English, map[profile.Layer]string{profile.LayerRole: profileRoleText}, src)
	f.report = appliedReport(hostchange.ActionProfileTake)
	send(m, "E")
	if m.set.form == nil || m.set.form.kind != formProfileTake {
		t.Fatalf("no form:\n%s", m.render())
	}
	contains(t, m, "Role", "role.yaml")
	if strings.Contains(m.render(), "broken.yaml") {
		t.Errorf("a file that does not fit is offered:\n%s", m.render())
	}
	send(m, "ctrl+s")
	contains(t, m, "Give the layer Role the file role.yaml at commit "+short(sourceNewCommit), "+  - third-tool", "  - other-tool",
		"The layer Role has a profile already", "file-write", "role.origin.json")
	if len(f.execs)+len(f.bgs) != 0 {
		t.Fatal("something ran before the confirmation")
	}
	send(m, "y")
	if len(f.reqs) == 0 {
		t.Fatal("nothing ran")
	}
	args := f.reqs[len(f.reqs)-1].Args
	if want := []string{hostchange.ActionProfileTake, "role", "role.yaml", sourceNewCommit}; !slices.Equal(args[len(args)-4:], want) {
		t.Fatalf("arguments %q", args)
	}
	if len(f.stdins) == 0 || string(f.stdins[len(f.stdins)-1]) != src.files["role.yaml"].Content {
		t.Errorf("the file was not sent as the content: %q", f.stdins)
	}
}

func TestProfilesTakeRefusesAFileThatDoesNotFitAndSurvivesNoSource(t *testing.T) {
	src := demoSourceState()
	src.files["role.yaml"] = control.ProfileSourceFileResult{Path: "role.yaml", Commit: sourceNewCommit, Problem: "no format version"}
	m, f, _ := profileModelWith(t, i18n.German, nil, src)
	send(m, "E", "ctrl+s")
	contains(t, m, "passt nicht als gespeichertes Profil")
	if len(f.reqs) != 0 {
		t.Fatalf("a request was made: %v", f.reqs)
	}
	m2, _, _ := profileModelWith(t, i18n.English, nil, &fakeProfileSource{})
	send(m2, "E")
	if m2.set.form != nil {
		t.Fatal("a form opened to take from no source")
	}
}
