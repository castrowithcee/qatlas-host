package hostchange

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

// fakeDeploys stands for the deploy services of this host.
type fakeDeploys struct {
	calls    []string
	setsUp   bool
	bound    []string
	notReady map[string]error
	failBind map[string]error
}

func (f *fakeDeploys) Ready(_ context.Context, engine string) error { return f.notReady[engine] }
func (f *fakeDeploys) Owner(string) (int, int, error)               { return os.Getuid(), os.Getgid(), nil }
func (f *fakeDeploys) CheckState(string) error                      { return nil }
func (f *fakeDeploys) Stop(_ context.Context, engine string) error {
	f.calls = append(f.calls, "stop "+engine)
	return nil
}
func (f *fakeDeploys) Start(_ context.Context, engine string) (bool, error) {
	f.calls = append(f.calls, "start "+engine)
	return f.setsUp, nil
}
func (f *fakeDeploys) Bound(_ context.Context, engine, p string) (bool, error) {
	return slices.Contains(f.bound, engine+":"+p), nil
}
func (f *fakeDeploys) Bind(_ context.Context, engine string, s DeploySource) error {
	f.calls = append(f.calls, "bind "+engine+":"+s.Path+" "+s.URL)
	if err := f.failBind[s.Path]; err != nil {
		return err
	}
	f.bound = append(f.bound, engine+":"+s.Path)
	return nil
}

const bobEngines = `{"format":1,"engines":[{"user":"bob","uid_map":[{"inside":0,"outside":1000,"count":1}],"gid_map":[{"inside":0,"outside":1000,"count":1}],` +
	`"volumes":"/home/bob/volumes","stacks":[]}]}`

func newDeployWorld(t *testing.T) (*servicesWorld, *fakeDeploys) {
	t.Helper()
	w := newServicesWorld(t, map[string]string{
		"/var/lib/qhost-deploy/notify.json":            "old channels",
		"/var/lib/qhost-deploy/window.json":            "old window",
		"/var/lib/qhost-deploy/credentials/registry":   "made-up",
		"/var/lib/qhost-deploy/deploy-key-srv-own":     "made-up key",
		"/var/lib/qhost-deploy/grants.json":            "{}",
		"/var/lib/qhost-deploy/runtime.db":             "history",
		"/var/lib/qhost-deploy/dumps/shop/db.sql":      "dump",
		"/var/lib/qhost-deploy/sources/srv-own/deploy": "runs",
		"/var/lib/qhost-deploy/notify-logos/evil->":    "/etc/shadow",
		"/var/lib/qhost-deploy-bob/notify.json":        "channels of bob",
		"/var/cache/qhost-backup/host/engines.json":    bobEngines,
		"/var/lib/qhost-deploy/sources.json": `{"version":2,"sources":[{"path":"/srv/own","kind":"remote","url":"git` + atSign + `git.example.org:own.git","key":"deploy-key-srv-own"},` +
			`{"path":"/srv/first","kind":"remote","url":"git` + atSign + `git.example.org:first.git","key":"deploy-key"},{"path":"/srv/local","kind":"local"},` +
			`{"path":"/srv/gone","kind":"local"},{"path":"/srv/evil","kind":"remote","url":"--upload-pack=x"},{"path":"/srv/../etc","kind":"local"}]}`,
	})
	for _, d := range []string{"/srv/own", "/srv/first", "/srv/local", "/srv/evil"} {
		if err := os.MkdirAll(path.Join(w.root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.write(t, "/var/lib/qhost-deploy/window.json", "window here")
	old, f := deployRestorer, &fakeDeploys{}
	t.Cleanup(func() { deployRestorer = old })
	SetDeployRestore(f)
	return w, f
}

func deployStep(t *testing.T, entries ...string) map[string]RestoreOutcome {
	t.Helper()
	plan, err := planBackupRestoreDeploy(append([]string{"disk", "0123abcd"}, entries...), nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := runRestoreDeployStep(context.Background(), plan.Commands[0])
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RestoreOutcome{}
	for _, o := range ParseRestoreOutcomes(out) {
		got[o.ID] = o
	}
	return got
}

func TestRestoreDeployAddsTheStateBeforeItBindsTheSourcesStopped(t *testing.T) {
	_, f := newDeployWorld(t)
	f.failBind = map[string]error{"/srv/local": errors.New("the folder is no repository")}
	entries := []string{"engine:system", "engine:rootless:bob", "source:system:/srv/own", "source:system:/srv/first", "source:system:/srv/local", "source:system:/srv/evil"}
	got := deployStep(t, entries...)
	for id, want := range map[string]string{"engine:system": RestoreApplied, "engine:rootless:bob": RestoreApplied, "source:system:/srv/own": RestoreApplied,
		"source:system:/srv/first": RestoreApplied, "source:system:/srv/local": RestoreSkipped, "source:system:/srv/evil": RestoreSkipped} {
		if got[id].Status != want {
			t.Errorf("%s: %+v, want %s", id, got[id], want)
		}
	}
	// The first source is the one of the default key, and the state of an engine is in place before anything is bound.
	want := []string{"stop system", "start system", "stop rootless:bob", "start rootless:bob", "bind system:/srv/first git" + atSign + "git.example.org:first.git",
		"bind system:/srv/own git" + atSign + "git.example.org:own.git", "bind system:/srv/local "}
	if !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}
	for p, content := range map[string]string{"notify.json": "old channels", "window.json": "window here", "credentials/registry": "made-up", "deploy-key-srv-own": "made-up key",
		"grants.json": "", "runtime.db": "", "sources.json": "", "dumps/shop/db.sql": "", "sources/srv-own/deploy": "", "notify-logos/evil": ""} {
		if data, _ := hostFile("/var/lib/qhost-deploy/" + p); string(data) != content {
			t.Errorf("%s holds %q, want %q", p, data, content)
		}
	}
	if r := got["engine:system"].Reason; !strings.Contains(r, "/var/lib/qhost-deploy/window.json") {
		t.Errorf("the file that stays is not named: %q", r)
	}

	f.calls = nil
	again := deployStep(t, entries[:4]...)
	for id, o := range again {
		if o.Status != RestorePresent {
			t.Errorf("a second run: %s %+v", id, o)
		}
	}
	if slices.ContainsFunc(f.calls, func(c string) bool { return strings.HasPrefix(c, "stop") || strings.HasPrefix(c, "bind") }) {
		t.Errorf("a second run stopped or bound: %q", f.calls)
	}
}

func TestCheckRestoreDeployNamesWhatCannotComeBack(t *testing.T) {
	_, f := newDeployWorld(t)
	f.notReady = map[string]error{"rootless:bob": errors.New("the user bob does not exist")}
	f.bound = []string{"system:/srv/own"}
	checks, err := CheckRestoreDeploy(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]RestoreCheck{}
	for _, c := range checks {
		byName[c.ID] = c
	}
	for id, want := range map[string]string{"engine:rootless:bob": "does not exist", "source:system:/srv/gone": "restore-data", "source:system:/srv/evil": "not usable",
		"source:system:/srv/../etc": "does not take", "rights": "grants.json"} {
		if !strings.Contains(byName[id].Problem, want) {
			t.Errorf("%s: %+v does not say %q", id, byName[id], want)
		}
	}
	if c := byName["source:system:/srv/own"]; !c.Present || c.Problem != "" {
		t.Errorf("%+v", c)
	}
	if c := byName["source:system:/srv/first"]; c.Present || c.Problem != "" || !strings.Contains(strings.Join(c.Notes, " "), "stopped") {
		t.Errorf("%+v", c)
	}
	for _, bad := range []string{"engine:other", "engine:rootless:../x", "source:system:/srv/../etc", "source:rootless:Bad User:/srv/a", "system", "source:system"} {
		if _, err := restoreDeployEntries([]string{bad}); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}
