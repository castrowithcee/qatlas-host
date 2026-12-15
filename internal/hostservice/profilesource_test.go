package hostservice

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/hostkey"
	"github.com/castrowithcee/qatlas-host/internal/hostkey/hostkeytest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const (
	webProfile  = "format: 1\nupdates:\n  automatic: true\n"
	webProfile2 = "format: 1\nupdates:\n  automatic: false\n"
)

// profileOrigin is a repository a person commits to. As a remote it is reached through git, which here copies it and
// looks at the files the service hands to ssh.
type profileOrigin struct {
	t   *testing.T
	dir string
	// fail, when set, is what the next calls of the server answer.
	fail atomic.Pointer[error]
	// clones and fetches count the calls.
	clones, fetches atomic.Int32
}

func newProfileOrigin(t *testing.T) *profileOrigin {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	o := &profileOrigin{t: t, dir: filepath.Join(t.TempDir(), "profiles")}
	if err := os.Mkdir(o.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	o.git(o.dir, "init", "-q", "-b", "main")
	o.commit(map[string]string{"web.yaml": webProfile, "README.md": "x\n"})
	return o
}

func (o *profileOrigin) git(dir string, args ...string) string {
	o.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	mail := "demo" + string(rune('@')) + "example.test"
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Demo", "GIT_AUTHOR_EMAIL=" + mail, "GIT_COMMITTER_NAME=Demo", "GIT_COMMITTER_EMAIL=" + mail,
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		o.t.Errorf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the files, removes those whose text is empty, and returns the commit.
func (o *profileOrigin) commit(files map[string]string) string {
	o.t.Helper()
	for name, text := range files {
		path := filepath.Join(o.dir, name)
		if text == "" {
			_ = os.Remove(path)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			o.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			o.t.Fatal(err)
		}
	}
	o.git(o.dir, "add", "-A")
	o.git(o.dir, "commit", "-q", "-m", "change")
	return o.git(o.dir, "rev-parse", "HEAD")
}

// reach is one call of the server: it needs the deploy key in a private file and the confirmed host key.
func (o *profileOrigin) reach(cfg gitrepo.Config) error {
	if fi, err := os.Stat(cfg.KeyFile); err != nil || fi.Mode().Perm() != 0o600 {
		o.t.Errorf("no private key file during the call: %v", err)
	}
	if _, err := os.Stat(cfg.KnownHosts); err != nil {
		o.t.Errorf("no confirmed host key during the call: %v", err)
	}
	if e := o.fail.Load(); e != nil {
		return *e
	}
	return nil
}

// remoteCopy is the copy the service made, whose server is the origin.
type remoteCopy struct {
	*gitrepo.Repo
	o   *profileOrigin
	cfg gitrepo.Config
	dir string
}

func (r remoteCopy) RemoteURL(context.Context) (string, error) {
	url, err := os.ReadFile(filepath.Join(r.dir, ".git", "demo-url"))
	return string(url), err
}

func (r remoteCopy) Fetch(context.Context) error {
	r.o.fetches.Add(1)
	if err := r.o.reach(r.cfg); err != nil {
		return err
	}
	r.o.git(r.dir, "fetch", "-q", "origin", "+refs/heads/main:refs/remotes/origin/main")
	return nil
}

func (o *profileOrigin) asRemote() profileGit {
	return profileGit{
		open: func(cfg gitrepo.Config, dir string) (profileRepo, error) {
			r, err := gitrepo.Open(cfg, dir)
			if err != nil || cfg.Local {
				return r, err
			}
			return remoteCopy{r, o, cfg, dir}, nil
		},
		clone: func(_ context.Context, cfg gitrepo.Config, url, dir string) error {
			o.clones.Add(1)
			if err := o.reach(cfg); err != nil {
				return err
			}
			o.git(filepath.Dir(dir), "clone", "-q", o.dir, dir)
			return os.WriteFile(filepath.Join(dir, ".git", "demo-url"), []byte(url), 0o600)
		},
	}
}

func root(net.Conn) (uint32, error) { return 0, nil }

func (e env) source(t *testing.T) control.ProfileSourceResult {
	t.Helper()
	var res control.ProfileSourceResult
	if err := e.do(control.ProfileSourceCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func (e env) fetchSource(t *testing.T) control.ProfileSourceResult {
	t.Helper()
	var res control.ProfileSourceResult
	if err := e.do(control.ProfileSourceFetchCommand, nil, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func (e env) setSource(t *testing.T, a control.ProfileSourceSetArgs) control.ProfileSourceResult {
	t.Helper()
	var res control.ProfileSourceResult
	if err := e.do(control.ProfileSourceSetCommand, a, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func noKeyFile(t *testing.T, state string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(state, profileSourceDir, "key")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the deploy key is still in its file: %v", err)
	}
}

func TestWithoutAProfileSourceNothingIsReadOrWritten(t *testing.T) {
	ticks := make(chan time.Time)
	var state string
	e := startCfg(t, root, func(dir string, c *Config) {
		state = dir
		c.profileTicker = func(time.Duration) (<-chan time.Time, func()) { return ticks, func() {} }
	})
	ticks <- time.Now()
	ticks <- time.Now() // taken only after the look the first one started
	if res := e.source(t); res.Set || len(res.Files) != 0 || len(res.Layers) != 0 {
		t.Fatalf("%+v", res)
	}
	wantCode(t, e.do(control.ProfileSourceFetchCommand, nil, nil), control.CodeNoProfileSource)
	wantCode(t, e.do(control.ProfileSourceRemoveCommand, nil, nil), control.CodeNoProfileSource)
	if left, _ := filepath.Glob(filepath.Join(state, "profile-source*")); len(left) != 0 {
		t.Errorf("a host without a source has %v", left)
	}
}

// mixedOrigin holds files that fit, files that do not and files whose name or kind keeps them out.
func mixedOrigin(t *testing.T) (o *profileOrigin, commit string) {
	t.Helper()
	o = newProfileOrigin(t)
	if err := os.Symlink("web.yaml", filepath.Join(o.dir, "link.yaml")); err != nil {
		t.Fatal(err)
	}
	return o, o.commit(map[string]string{
		"hosts/db.yml":  "format: 1\nrecipes:\n  - demo-tool\n",
		"compose.yaml":  "services:\n  demo: demo-secret-value\n",
		"big.yaml":      "format: 1\n#" + strings.Repeat("x", profile.MaxBytes) + "\n",
		"with gap.yaml": webProfile,
	})
}

func TestProfileSourceListsWhatFitsAndLeavesOutLinks(t *testing.T) {
	o, commit := mixedOrigin(t)
	e := start(t, 0)
	res := e.setSource(t, control.ProfileSourceSetArgs{Source: o.dir})
	if !res.Set || !res.Local || res.PublicKey != "" || res.Error != "" || res.Commit != commit || res.FetchedAt == nil || res.Skipped != 2 {
		t.Fatalf("%+v", res)
	}
	fits := map[string]bool{"big.yaml": false, "compose.yaml": false, "hosts/db.yml": true, "web.yaml": true}
	if len(res.Files) != len(fits) {
		t.Fatalf("files %+v", res.Files)
	}
	for _, f := range res.Files {
		if want, ok := fits[f.Path]; !ok || f.Fits != want || (f.Problem == "") != want || strings.Contains(f.Problem, "demo-secret-value") {
			t.Errorf("%+v", f)
		}
	}
}

func TestProfileSourceNeverAnswersAFileThatDoesNotFit(t *testing.T) {
	o, _ := mixedOrigin(t)
	e := start(t, 0)
	e.setSource(t, control.ProfileSourceSetArgs{Source: o.dir})
	var file control.ProfileSourceFileResult
	if err := e.do(control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: "compose.yaml"}, &file); err != nil || file.Content != "" || file.Fits || file.Problem == "" {
		t.Fatalf("%+v %v", file, err)
	}
	for _, p := range []string{"link.yaml", "README.md", "../profiles/web.yaml", "with gap.yaml"} {
		wantCode(t, e.do(control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: p}, nil), control.CodeNotFound)
	}
}

func TestLocalProfileSourceIsReadAtTheCommitAndStaysAsItIs(t *testing.T) {
	o, commit := mixedOrigin(t)
	e := start(t, 0)
	e.setSource(t, control.ProfileSourceSetArgs{Source: o.dir})
	// What is not committed yet does not count.
	if err := os.WriteFile(filepath.Join(o.dir, "web.yaml"), []byte(webProfile2), 0o644); err != nil {
		t.Fatal(err)
	}
	before := o.git(o.dir, "status", "--porcelain", "--ignored")
	if res := e.fetchSource(t); res.Error != "" || res.Commit != commit {
		t.Fatalf("%+v", res)
	}
	var file control.ProfileSourceFileResult
	if err := e.do(control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: "web.yaml", Commit: commit[:12]}, &file); err != nil ||
		file.Content != webProfile || file.Commit != commit {
		t.Fatalf("%+v %v", file, err)
	}
	if after := o.git(o.dir, "status", "--porcelain", "--ignored"); after != before || o.git(o.dir, "rev-parse", "HEAD") != commit {
		t.Errorf("the repository changed: %q, before %q", after, before)
	}
	if _, err := os.Stat(filepath.Join(e.stateDir, profileSourceDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a local source was copied: %v", err)
	}
}

func TestProfileSourceRefusesWhatItCannotUse(t *testing.T) {
	e := start(t, 0)
	plain := t.TempDir()
	for _, a := range []control.ProfileSourceSetArgs{{}, {Source: "relative/path"}, {Source: "https://git.example.test/demo.git"}, {Source: "/srv/../srv/demo"},
		{Source: "/srv/demo;id"}, {Source: plain}, {Source: plain + "/missing"}, {Source: plain, Fingerprint: "SHA256:demo"}} {
		wantCode(t, e.do(control.ProfileSourceSetCommand, a, nil), control.CodeInvalid)
	}
	if res := e.source(t); res.Set {
		t.Fatalf("%+v", res)
	}
}

func TestUnreadableLocalProfileSourceSaysWhatToDo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	o := newProfileOrigin(t)
	e := start(t, 0)
	e.setSource(t, control.ProfileSourceSetArgs{Source: o.dir})
	home := filepath.Dir(o.dir)
	for closed, hint := range map[string]string{home: "setfacl -m u:qhost:x " + home, filepath.Join(o.dir, ".git", "objects"): "setfacl -R -m u:qhost:rX " + o.dir} {
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		res := e.fetchSource(t)
		fi, err := os.Stat(closed)
		if cerr := os.Chmod(closed, 0o755); cerr != nil || err != nil || fi.Mode().Perm() != 0 {
			t.Fatalf("the permissions changed: %v %v %v", fi, err, cerr)
		}
		if !strings.Contains(res.Error, hint) || res.Commit == "" {
			t.Errorf("%s: %+v", closed, res)
		}
	}
	if res := e.fetchSource(t); res.Error != "" {
		t.Errorf("readable again: %s", res.Error)
	}
}

// remoteSource starts a host whose one Git server has the repository o.
func remoteSource(t *testing.T, h *vaultHost, o *profileOrigin) env {
	t.Helper()
	e := startCfg(t, func(net.Conn) (uint32, error) { return h.peer.Load(), nil }, func(_ string, c *Config) {
		c.StateDir, c.CredentialsDir, c.vaultWorkFactor, c.notifySender = h.state, h.creds, 10, h.sender
		c.profileGit = o.asRemote()
	})
	e.stateDir = h.state
	h.logs = append(h.logs, e.logs)
	return e
}

func (e env) probeSource(t *testing.T, srv *hostkeytest.Server) control.RepoProbeResult {
	t.Helper()
	var probe control.RepoProbeResult
	if err := e.do(control.ProfileSourceProbeCommand, control.RepoProbeArgs{URL: srv.URL()}, &probe); err != nil || probe.Fingerprint != srv.Key().Fingerprint {
		t.Fatalf("%+v %v", probe, err)
	}
	return probe
}

func TestRemoteProfileSourceIsClonedOnceAndThenFetched(t *testing.T) {
	o, srv, h := newProfileOrigin(t), hostkeytest.Start(t), newVaultHost(t)
	e := remoteSource(t, h, o)
	set := e.setSource(t, control.ProfileSourceSetArgs{Source: srv.URL(), Fingerprint: srv.Key().Fingerprint})
	if !strings.HasPrefix(set.PublicKey, "ssh-ed25519 ") || set.HostKey != srv.Key().Fingerprint || set.CheckedAt != nil || o.clones.Load() != 0 {
		t.Fatalf("a key no platform knows yet was used: %+v", set)
	}
	if first := e.fetchSource(t); first.Error != "" || len(first.Files) != 1 || o.clones.Load() != 1 {
		t.Fatalf("%+v", first)
	}
	noKeyFile(t, e.stateDir)
	next := o.commit(map[string]string{"db.yaml": webProfile2})
	if res := e.fetchSource(t); res.Commit != next || len(res.Files) != 2 || o.clones.Load() != 1 || o.fetches.Load() != 1 {
		t.Fatalf("%+v, clones %d, fetches %d", res, o.clones.Load(), o.fetches.Load())
	}
	noKeyFile(t, e.stateDir)
}

func TestRemoteProfileSourceNeedsAConfirmedHostKey(t *testing.T) {
	o, srv, h := newProfileOrigin(t), hostkeytest.Start(t), newVaultHost(t)
	e := remoteSource(t, h, o)
	args := control.ProfileSourceSetArgs{Source: srv.URL()}
	wantCode(t, e.do(control.ProfileSourceSetCommand, args, nil), control.CodeHostKey)
	if e.source(t).Set || e.probeSource(t, srv).Pinned {
		t.Fatal("an unconfirmed host key was stored")
	}
	args.Fingerprint = srv.Key().Fingerprint
	set := e.setSource(t, args)
	if !e.probeSource(t, srv).Pinned {
		t.Fatal("the confirmed host key is not stored")
	}
	// Another host key needs a new confirmation, and the probe names both.
	srv.Rekey(t)
	if probe := e.probeSource(t, srv); !probe.Changed || probe.PinnedFingerprint != set.HostKey {
		t.Fatalf("%+v", probe)
	}
	wantCode(t, e.do(control.ProfileSourceSetCommand, args, nil), control.CodeHostKey)
	args.Fingerprint = srv.Key().Fingerprint
	if res := e.setSource(t, args); res.HostKey != args.Fingerprint || res.PublicKey != set.PublicKey {
		t.Fatalf("%+v", res)
	}
}

func TestProfileSourceKeepsItsKeyForOneRepositoryOnly(t *testing.T) {
	o, srv, h := newProfileOrigin(t), hostkeytest.Start(t), newVaultHost(t)
	e := remoteSource(t, h, o)
	args := control.ProfileSourceSetArgs{Source: srv.URL(), Fingerprint: srv.Key().Fingerprint}
	set := e.setSource(t, args)
	fetched := e.fetchSource(t)
	if again := e.setSource(t, args); again.PublicKey != set.PublicKey || again.Commit != fetched.Commit {
		t.Fatalf("set again: %+v", again)
	}
	args.Source = strings.Replace(srv.URL(), "stacks.git", "other.git", 1)
	if res := e.setSource(t, args); res.PublicKey == set.PublicKey || res.Commit != "" {
		t.Fatalf("another repository: %+v", res)
	}
	if err := e.do(control.ProfileSourceRemoveCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(e.stateDir, "profile-source*")); len(left) != 0 || e.source(t).Set {
		t.Errorf("after the removal: %v", left)
	}
	if _, err := os.Stat(filepath.Join(e.stateDir, "credentials", profileSourceKey)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the deploy key is still stored: %v", err)
	}
}

func TestFailedFetchKeepsTheLastStateAndLeavesNoKey(t *testing.T) {
	o, srv, h := newProfileOrigin(t), hostkeytest.Start(t), newVaultHost(t)
	e := remoteSource(t, h, o)
	e.setSource(t, control.ProfileSourceSetArgs{Source: srv.URL(), Fingerprint: srv.Key().Fingerprint})
	good := e.fetchSource(t)
	down := errors.New("fetch failed: git: Permission denied (publickey).\x1b[2J")
	o.fail.Store(&down)
	o.commit(map[string]string{"web.yaml": webProfile2})
	res := e.fetchSource(t)
	if !strings.Contains(res.Error, "profile source key") || strings.Contains(res.Error, "\x1b") || res.Commit != good.Commit || len(res.Files) != 1 || res.CheckedAt == nil {
		t.Fatalf("%+v", res)
	}
	noKeyFile(t, e.stateDir)
	var file control.ProfileSourceFileResult
	if err := e.do(control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: "web.yaml"}, &file); err != nil || file.Content != webProfile {
		t.Fatalf("the last state cannot be read: %+v %v", file, err)
	}
	// The state outlives a restart, which also removes a key that an aborted fetch left.
	e.stop()
	if err := os.WriteFile(filepath.Join(h.state, profileSourceDir, "key"), []byte("demo"), 0o600); err != nil {
		t.Fatal(err)
	}
	e = remoteSource(t, h, o)
	if after := e.source(t); after.Commit != good.Commit || after.Error != res.Error {
		t.Fatalf("%+v", after)
	}
	noKeyFile(t, e.stateDir)
}

func TestLockedVaultIsTheErrorOfTheFetch(t *testing.T) {
	o, srv, h := newProfileOrigin(t), hostkeytest.Start(t), newVaultHost(t)
	e := remoteSource(t, h, o)
	e.setSource(t, control.ProfileSourceSetArgs{Source: srv.URL(), Fingerprint: srv.Key().Fingerprint})
	good := e.fetchSource(t)
	seed, err := os.ReadFile(filepath.Join(h.state, "credentials", profileSourceKey))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.do(control.VaultSetupCommand, control.VaultSetupArgs{Passphrase: "demo passphrase for a test", Strict: true}, nil); err != nil {
		t.Fatal(err)
	}
	h.noSecretAnywhere(string(seed))
	if res := e.fetchSource(t); res.Error != "" {
		t.Fatalf("with the open vault: %s", res.Error)
	}
	e.stop()
	e = remoteSource(t, h, o)
	res := e.fetchSource(t)
	if !strings.Contains(res.Error, "vault unlock") || res.Commit != good.Commit {
		t.Fatalf("%+v", res)
	}
	noKeyFile(t, e.stateDir)
	// The key stays in the locked vault, so the source cannot be removed or replaced without it.
	wantCode(t, e.do(control.ProfileSourceRemoveCommand, nil, nil), control.CodeVaultLocked)
	wantCode(t, e.do(control.ProfileSourceSetCommand, control.ProfileSourceSetArgs{Source: o.dir}, nil), control.CodeVaultLocked)
	if now := e.source(t); now.Source != srv.URL() {
		t.Fatalf("%+v", now)
	}
}

func TestNewStateShowsAsDeviationOfTheLayer(t *testing.T) {
	o := newProfileOrigin(t)
	var layers string
	e := startCfg(t, root, func(_ string, c *Config) { layers = c.profileDir })
	first := e.setSource(t, control.ProfileSourceSetArgs{Source: o.dir}).Commit
	take := func(l profile.Layer, o profile.Origin, text string) {
		if err := os.MkdirAll(layers, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(os.WriteFile(filepath.Join(layers, l.File()), []byte(text), 0o640),
			os.WriteFile(filepath.Join(layers, l.OriginFile()), o.Encode(), 0o640)); err != nil {
			t.Fatal(err)
		}
	}
	take(profile.LayerRole, profile.Origin{Path: "web.yaml", Commit: first}, webProfile)
	want := func(state string) {
		t.Helper()
		res := e.source(t)
		if len(res.Layers) != 1 || res.Layers[0].State != state || res.Layers[0].Commit != first || res.Layers[0].Layer != "role" {
			t.Fatalf("%+v, want %s", res.Layers, state)
		}
	}
	want(control.ProfileLayerCurrent)
	o.commit(map[string]string{"db.yaml": webProfile})
	e.fetchSource(t)
	want(control.ProfileLayerCurrent) // the commit changed another file
	o.commit(map[string]string{"web.yaml": webProfile2})
	want(control.ProfileLayerCurrent) // nothing was fetched yet
	e.fetchSource(t)
	want(control.ProfileLayerNewer)
	if data, _ := os.ReadFile(filepath.Join(layers, "role.yaml")); string(data) != webProfile {
		t.Errorf("a new state had an effect: %q", data)
	}
	// The commit that was shown is not the last state any more.
	wantCode(t, e.do(control.ProfileSourceFileCommand, control.ProfileSourceFileArgs{Path: "web.yaml", Commit: first}, nil), control.CodeHeadMoved)
	o.commit(map[string]string{"web.yaml": ""})
	e.fetchSource(t)
	want(control.ProfileLayerGone)
	if err := os.WriteFile(filepath.Join(layers, profile.LayerBase.OriginFile()), []byte(`{"schema":2}`), 0o640); err != nil {
		t.Fatal(err)
	}
	if res := e.source(t); len(res.Layers) != 2 || res.Layers[0].State != control.ProfileLayerUnknown || !strings.Contains(res.Layers[0].Problem, "newer") {
		t.Fatalf("%+v", res.Layers)
	}
}

func TestProfileSourceIsReadAfterTheStartAndThenEveryHour(t *testing.T) {
	o := newProfileOrigin(t)
	ticks := make(chan time.Time)
	var clock atomic.Int64
	e := startCfg(t, root, func(_ string, c *Config) {
		c.profileTicker = func(time.Duration) (<-chan time.Time, func()) { return ticks, func() {} }
		c.Now = func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC).Add(time.Duration(clock.Load())) }
	})
	e.setSource(t, control.ProfileSourceSetArgs{Source: o.dir})
	next := o.commit(map[string]string{"db.yaml": webProfile})
	tick := func(after time.Duration) string {
		clock.Add(int64(after))
		ticks <- time.Time{}
		ticks <- time.Time{} // taken only after the look the first one started
		return e.source(t).Commit
	}
	if got := tick(59 * time.Minute); got == next {
		t.Fatal("the source was read before the hour was over")
	}
	if got := tick(time.Minute); got != next {
		t.Fatalf("commit %s, want %s", got, next)
	}
}

func TestProfileSourceFileOfAnotherFormatIsNeverReplaced(t *testing.T) {
	const doc = `{"schema":2,"source":"/srv/demo"}`
	var path string
	e := startCfg(t, root, func(dir string, c *Config) {
		path = filepath.Join(dir, profileSourceFile)
		if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(path, []byte(doc), 0o600)); err != nil {
			t.Fatal(err)
		}
	})
	for command, args := range map[string]any{control.ProfileSourceCommand: nil, control.ProfileSourceFetchCommand: nil, control.ProfileSourceRemoveCommand: nil,
		control.ProfileSourceSetCommand: control.ProfileSourceSetArgs{Source: "/srv/demo"}} {
		err := e.do(command, args, nil)
		wantCode(t, err, control.CodeInternal)
		if !strings.Contains(err.Error(), path) {
			t.Errorf("%s does not name the file: %v", command, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != doc {
		t.Fatalf("the file changed: %s", got)
	}
	if errs := StateRefusals(e.stateDir); len(errs) != 1 || !strings.Contains(errs[0].Error(), path) {
		t.Errorf("refusals %v", errs)
	}
}

func TestStoppingServiceEndsAFetchAndKeepsTheState(t *testing.T) {
	o := newProfileOrigin(t)
	started := make(chan struct{})
	e := startCfg(t, root, func(_ string, c *Config) {
		c.profileProbe = func(context.Context, string, string) (hostkey.Key, error) {
			return hostkey.Key{}, hostkey.ErrUnreachable
		}
		c.profileGit = profileGit{
			open:  func(cfg gitrepo.Config, dir string) (profileRepo, error) { return waitingRepo{started: started}, nil },
			clone: func(context.Context, gitrepo.Config, string, string) error { return nil },
		}
	})
	go func() { _ = e.do(control.ProfileSourceSetCommand, control.ProfileSourceSetArgs{Source: o.dir}, nil) }()
	<-started
	done := make(chan struct{})
	go func() { e.stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(testwait.Scale(10 * time.Second)):
		t.Fatal("the service waits for the repository")
	}
	if data, err := os.ReadFile(filepath.Join(e.stateDir, profileSourceFile)); err != nil || strings.Contains(string(data), `"error"`) {
		t.Errorf("the stop was stored as an error of the source: %s %v", data, err)
	}
}

// waitingRepo never answers before its context ends.
type waitingRepo struct {
	profileRepo
	started chan struct{}
}

func (r waitingRepo) RemoteHead(ctx context.Context) (string, error) {
	close(r.started)
	<-ctx.Done()
	return "", ctx.Err()
}
