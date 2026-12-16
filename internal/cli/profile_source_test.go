package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const takenProfile = "format: 1\nupdates:\n  automatic: true\n"

var sourceCommit = strings.Repeat("0a", 20)

// demoSource answers the file web.yaml at sourceCommit, as the host service would.
func demoSource(raw json.RawMessage) any {
	var a control.ProfileSourceFileArgs
	_ = json.Unmarshal(raw, &a)
	switch {
	case !strings.HasPrefix(sourceCommit, a.Commit):
		return control.NewError(control.CodeHeadMoved, "the state moved")
	case a.Path == "compose.yaml":
		return control.ProfileSourceFileResult{Path: a.Path, Commit: sourceCommit, Problem: "no format version"}
	}
	return control.ProfileSourceFileResult{Path: a.Path, Commit: sourceCommit, Fits: true, Content: takenProfile}
}

// takeFixture is a host whose root actions and profile folder lie in a temporary root.
func takeFixture(t *testing.T) (dir string, f *changeFixture) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc", "qhost"), 0o750); err != nil {
		t.Fatal(err)
	}
	f = newChangeFixture(t, 0)
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterProfileActions(reg, hostchange.ProfileHost{Root: root}); err != nil {
		t.Fatal(err)
	}
	changeEnv.registry = func() *hostchange.Registry { return reg }
	changeEnv.exec = hostchange.SystemExecutor{}
	old := profileDir
	t.Cleanup(func() { profileDir = old })
	dir = filepath.Join(root, profile.Dir)
	profileDir = func() string { return dir }
	return dir, f
}

func takeFile(t *testing.T, args ...string) (int, string) {
	t.Helper()
	code, out, errOut := run(t, append([]string{"profile", "source", "take"}, args...)...)
	return code, out + errOut
}

func TestProfileSourceTakeNeedsTheCommitThatWasShown(t *testing.T) {
	dir, f := takeFixture(t)
	startFakeHostService(t, fakeHandlers{control.ProfileSourceFileCommand: demoSource})
	code, text := takeFile(t, "role", "web.yaml")
	for _, want := range []string{"+  automatic: true", "--commit " + sourceCommit + " --confirm", "These commands run as root", "role.origin.json"} {
		if code != 2 || !strings.Contains(text, want) {
			t.Errorf("code %d, the preview lacks %q:\n%s", code, want, text)
		}
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"without the commit":        {[]string{"role", "web.yaml", "--confirm"}, "--commit"},
		"another commit":            {[]string{"role", "web.yaml", "--commit", strings.Repeat("1b", 20), "--confirm"}, "moved"},
		"a file that does not fit":  {[]string{"role", "compose.yaml", "--commit", sourceCommit, "--confirm"}, "does not fit"},
		"a layer that is not there": {[]string{"top", "web.yaml", "--commit", sourceCommit, "--confirm"}, "unknown layer"},
	} {
		if code, text := takeFile(t, c.args...); code == 0 || !strings.Contains(text, c.want) {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) || len(f.audited) != 0 {
		t.Fatalf("something was written before the confirmation: %v", err)
	}
}

func TestProfileSourceTakeRecordsTheOriginThatShowNames(t *testing.T) {
	dir, _ := takeFixture(t)
	startFakeHostService(t, fakeHandlers{control.ProfileSourceFileCommand: demoSource})
	if code, text := takeFile(t, "role", "web.yaml", "--commit", sourceCommit[:12], "--confirm"); code != 0 {
		t.Fatalf("take: %d %s", code, text)
	}
	if o, ok, err := profile.ReadOrigin(dir, profile.LayerRole); !ok || err != nil || o != (profile.Origin{Path: "web.yaml", Commit: sourceCommit}) {
		t.Errorf("origin %+v %v %v", o, ok, err)
	}
	var rows []map[string]any
	_, out, errOut := run(t, "profile", "show", "--output", "json")
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 || rows[0]["source_commit"] != sourceCommit || rows[0]["source_file"] != "web.yaml" ||
		rows[0]["block"] != "updates" || rows[0]["layer"] != "role" {
		t.Errorf("show: %v %s %s", err, out, errOut)
	}
	if code, out, _ := run(t, "profile", "source", "show", "web.yaml", "--layer", "role"); code != 0 || !strings.Contains(out, "no difference") {
		t.Errorf("difference: %d %s", code, out)
	}
}

func TestProfileSourceChangesNeedRoot(t *testing.T) {
	newChangeFixture(t, 1000)
	svc := startFakeHostService(t, fakeHandlers{})
	for _, args := range [][]string{{"set", "/srv/demo"}, {"remove"}, {"probe", "ssh://git.example.test/demo.git"}, {"take", "role", "web.yaml"}} {
		if code, _, errOut := run(t, append([]string{"profile", "source"}, args...)...); code == 0 || !strings.Contains(errOut, "must run as root") {
			t.Errorf("%v: %d %s", args, code, errOut)
		}
	}
	if len(svc.calls) != 0 {
		t.Errorf("calls %v", svc.calls)
	}
}

func TestProfileSourceSetShowsAndConfirmsTheHostKey(t *testing.T) {
	newChangeFixture(t, 0)
	probe := control.RepoProbeResult{Host: "git.example.test", Port: "22", KeyType: "ssh-ed25519", Fingerprint: "SHA256:demo-new"}
	svc := startFakeHostService(t, fakeHandlers{
		control.ProfileSourceProbeCommand: func(json.RawMessage) any { return probe },
		control.ProfileSourceSetCommand: func(raw json.RawMessage) any {
			var a control.ProfileSourceSetArgs
			_ = json.Unmarshal(raw, &a)
			return control.ProfileSourceResult{Set: true, Source: a.Source, PublicKey: "ssh-ed25519 demo", HostKey: a.Fingerprint}
		},
	})
	url := "ssh://git.example.test/demo.git"
	if code, _, errOut := run(t, "profile", "source", "set", url); code != 2 || !strings.Contains(errOut, "--fingerprint SHA256:demo-new --confirm") {
		t.Errorf("preview: %d %s", code, errOut)
	}
	if code, _, errOut := run(t, "profile", "source", "set", url, "--fingerprint", "SHA256:demo-other", "--confirm"); code == 0 || !strings.Contains(errOut, "not the expected") {
		t.Errorf("wrong fingerprint: %d %s", code, errOut)
	}
	probe.Changed, probe.PinnedFingerprint = true, "SHA256:demo-old"
	if code, _, errOut := run(t, "profile", "source", "set", url, "--confirm"); code == 0 || !strings.Contains(errOut, "changed") || !strings.Contains(errOut, "SHA256:demo-old") {
		t.Errorf("changed host key: %d %s", code, errOut)
	}
	if svc.count(control.ProfileSourceSetCommand) != 0 {
		t.Fatal("a source was set without the confirmed host key")
	}
	code, out, errOut := run(t, "profile", "source", "set", url, "--fingerprint", "SHA256:demo-new", "--confirm")
	if code != 0 || !strings.Contains(out, "ssh-ed25519 demo") || !strings.Contains(out, "profile source fetch") {
		t.Errorf("set: %d %s %s", code, out, errOut)
	}
	if code, _, errOut := run(t, "profile", "source", "set", "/srv/profiles"); code != 2 || !strings.Contains(errOut, "/srv/profiles") {
		t.Errorf("folder preview: %d %s", code, errOut)
	}
}

func TestProfileSourceProbePrintsTheHostKeyAndTheConfirmedOne(t *testing.T) {
	newChangeFixture(t, 0)
	probe := control.RepoProbeResult{Host: "git.example.test", Port: "22", KeyType: "ssh-ed25519", Fingerprint: "SHA256:demo-new",
		Changed: true, PinnedFingerprint: "SHA256:demo-old"}
	svc := startFakeHostService(t, fakeHandlers{control.ProfileSourceProbeCommand: func(json.RawMessage) any { return probe }})
	_, out, errOut := run(t, "profile", "source", "probe", "ssh://git.example.test/demo.git", "--output", "json")
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["fingerprint"] != "SHA256:demo-new" || got["changed"] != true || got["pinned_fingerprint"] != "SHA256:demo-old" {
		t.Errorf("probe: %v %s %s", err, out, errOut)
	}
	if code, _, _ := run(t, "profile", "source", "probe", "/srv/profiles"); code == 0 || svc.count(control.ProfileSourceProbeCommand) != 1 {
		t.Errorf("a folder was probed: %d", code)
	}
}

func TestProfileSourceStatusNamesFilesLayersAndTheError(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	res := control.ProfileSourceResult{Set: true, Source: "/srv/demo", Local: true, Commit: sourceCommit, FetchedAt: &at, CheckedAt: &at, Error: "demo\x1b[2Jfailure",
		Files:  []control.ProfileSourceFile{{Path: "web.yaml", Fits: true}, {Path: "db.yaml", Problem: "no format version"}},
		Layers: []control.ProfileSourceLayer{{Layer: "role", Path: "web.yaml", Commit: strings.Repeat("1b", 20), State: control.ProfileLayerNewer}}}
	answer := func(json.RawMessage) any { return res }
	startFakeHostService(t, fakeHandlers{control.ProfileSourceCommand: answer, control.ProfileSourceFetchCommand: answer})
	code, out, _ := run(t, "profile", "source", "status")
	for _, want := range []string{sourceCommit, "does not fit: no format version", "new-state-available (web.yaml at 1b1b", "show web.yaml --layer role", "2030-01-02T03:04:05Z"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("code %d, status lacks %q:\n%s", code, want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Errorf("a control character reached the terminal: %q", out)
	}
	_, out, _ = run(t, "profile", "source", "status", "--output", "json")
	var doc struct {
		Commit string
		Files  []struct {
			Path string
			Fits bool
		}
		Layers []struct{ Layer, State string }
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Files) != 2 || len(doc.Layers) != 1 || doc.Layers[0].State != control.ProfileLayerNewer {
		t.Errorf("%v\n%s", err, out)
	}
	if code, out, errOut := run(t, "profile", "source", "fetch"); code != 1 || !strings.Contains(out, sourceCommit) || !strings.Contains(errOut, "cannot be read") {
		t.Errorf("fetch: %d %s %s", code, out, errOut)
	}
	if code, _, errOut := run(t, "profile", "source", "key"); code == 0 || !strings.Contains(errOut, "no key") {
		t.Errorf("key of a folder: %d %s", code, errOut)
	}
}
