package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/dbdump"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// simGit opens real repositories in temporary folders and plays their remote: a push moves only the remembered
// branch, as with a real one.
type simGit struct {
	Git
	mu       sync.Mutex
	remote   map[string]string
	pushErrs []error
	fetchErr error
	// open, when set, opens the repositories instead.
	open func(cfg gitrepo.Config, dir string) (WorkingCopy, error)
}

type simCopy struct {
	*gitrepo.Repo
	g     *simGit
	dir   string
	local bool
}

func (g *simGit) Open(cfg gitrepo.Config, dir string) (WorkingCopy, error) {
	if g.open != nil {
		return g.open(cfg, dir)
	}
	r, err := gitrepo.Open(gitrepo.Config{Local: true}, dir)
	return &simCopy{Repo: r, g: g, dir: dir, local: cfg.Local}, err
}

func (c *simCopy) Fetch(context.Context) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	return c.g.fetchErr
}

func (c *simCopy) RemoteHead(ctx context.Context) (string, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	if r := c.g.remote[c.dir]; r != "" && !c.local {
		return r, nil
	}
	return c.Repo.RemoteHead(ctx)
}

func (c *simCopy) Push(ctx context.Context, commit string) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()
	if len(c.g.pushErrs) > 0 {
		err := c.g.pushErrs[0]
		c.g.pushErrs = c.g.pushErrs[1:]
		return err
	}
	if c.local {
		return c.Repo.Push(ctx, commit)
	}
	c.g.remote[c.dir] = commit
	return nil
}

// simEngine is the container engine: the parts of one project.
type simEngine struct {
	Docker
	parts    compose.ProjectParts
	external []string
	proxy    bool
	noteFor  int // how often the proxy is still connected
	fail     map[string]error
	removed  []string
	details  map[string]docker.Details
	dirs     []string // the folders ProjectParts was asked for
}

func (e *simEngine) ProjectParts(_ context.Context, _, dir string, _ compose.Logger) (compose.ProjectParts, error) {
	e.dirs = append(e.dirs, dir)
	return e.parts, e.fail["parts"]
}

func (e *simEngine) ExternalNames(context.Context, stacks.Stack, compose.Logger) (v, n []string, err error) {
	return e.external, nil, e.fail["external"]
}

func (e *simEngine) HasProxyNetwork(context.Context, string, compose.Logger) (bool, error) {
	return e.proxy, nil
}

func (e *simEngine) RemoveContainers(_ context.Context, ids []string, _ compose.Logger) error {
	if e.fail["containers"] != nil {
		return e.fail["containers"]
	}
	e.removed = append(e.removed, ids...)
	e.parts.Containers = nil
	return nil
}

func (e *simEngine) RemoveVolumes(_ context.Context, names []string, _ compose.Logger) error {
	if e.fail["volumes"] != nil {
		return e.fail["volumes"]
	}
	e.removed = append(e.removed, names...)
	e.parts.Volumes = slices.DeleteFunc(e.parts.Volumes, func(o compose.ProjectObject) bool { return slices.Contains(names, o.Name) })
	return nil
}

func (e *simEngine) RemoveNetworks(_ context.Context, names []string, _ compose.Logger) error {
	e.removed = append(e.removed, names...)
	e.parts.Networks = nil
	return nil
}

func (e *simEngine) ForgetLabels(_ context.Context, st stacks.Stack, _ compose.Logger) error {
	if st.Dir != "/" {
		return errors.New("the call starts in a folder that may be gone")
	}
	return nil
}

func (e *simEngine) RemoveProxyNetwork(_ context.Context, st stacks.Stack, _ compose.Logger) (bool, string, error) {
	if st.Dir != "/" {
		return false, "", errors.New("the call starts in a folder that may be gone")
	}
	if e.noteFor > 0 {
		e.noteFor--
		return true, "the proxy is still connected", nil
	}
	e.proxy = false
	return true, "", nil
}

func (e *simEngine) List(context.Context) ([]docker.Container, error) {
	var out []docker.Container
	for _, c := range e.parts.Containers {
		out = append(out, docker.Container{ID: c.ID, Name: c.Name, State: "running"})
	}
	if d, ok := e.details["other"]; ok {
		out = append(out, d.Container)
	}
	return out, nil
}

func (e *simEngine) Inspect(_ context.Context, ref string) (docker.Details, error) {
	return e.details[ref], nil
}

type removeRig struct {
	*removeService
	t      *testing.T
	ctx    context.Context
	root   string
	dir    string
	git    *simGit
	docker *simEngine
	mounts []string
	conf   sourcesConfig
}

func gitAt(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Demo", "GIT_AUTHOR_EMAIL=demo@example.test", "GIT_COMMITTER_NAME=Demo", "GIT_COMMITTER_EMAIL=demo@example.test"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

const shopVolumes = "volumes:\n  db: {}\n  media:\n    external: true\n"

const shopCompose = shopVolumes + "services:\n  web:\n    image: registry.example.test/demo/shop:1.0.0\n    ports:\n      - \"8080:80\"\n"

// shopFiles are the versioned files of a source with the stack shop and another one that names it as its source.
func shopFiles() map[string]string {
	return map[string]string{
		".gitignore": "data/\nsecrets.env\n", "shop/compose.yaml": shopCompose, "shop/.env": "A=1\n", "shop/qhost.yaml": "old\n",
		".qatlas/qhost/shop.yaml": "version: 2\nupdate:\n  mode: manual\n",
		"blog/compose.yaml":       "services:\n  app:\n    image: registry.example.test/demo/blog:1.0.0\n",
		".qatlas/qhost/blog.yaml": "version: 2\nupdate:\n  mode: manual\n  promote_source: shop\n",
	}
}

func newRemoveRig(t *testing.T, kind string, files map[string]string) *removeRig {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r := &removeRig{t: t, ctx: context.Background(), root: t.TempDir(), git: &simGit{remote: map[string]string{}}}
	r.docker = &simEngine{fail: map[string]error{}, details: map[string]docker.Details{}}
	r.dir = r.addSource(kind, "stacks", files)
	r.restart()
	return r
}

func (r *removeRig) addSource(kind, name string, files map[string]string) string {
	r.t.Helper()
	dir := filepath.Join(r.root, name)
	for p, body := range files {
		put(r.t, filepath.Join(dir, p), body)
	}
	gitAt(r.t, dir, "init", "-q", "-b", "main")
	gitAt(r.t, dir, "add", "-A")
	gitAt(r.t, dir, "commit", "-q", "-m", "start")
	c := sourceConfig{ID: sourceID(dir), Path: dir, Kind: kind}
	if kind == kindRemote {
		c.URL, c.Key = exampleURL, credentials.SourceKey(c.ID)
		r.git.remote[dir] = gitAt(r.t, dir, "rev-parse", "HEAD")
	}
	r.conf.Version = sourcesVersion
	r.conf.Sources = append(r.conf.Sources, c)
	return dir
}

// restart opens everything again from what is on disk, as a start of the service does.
func (r *removeRig) restart() {
	r.t.Helper()
	state := filepath.Join(r.root, "state")
	data, err := json.Marshal(r.conf)
	if err != nil {
		r.t.Fatal(err)
	}
	put(r.t, filepath.Join(state, sourcesFile), string(data))
	keys, err := credentials.Open(state, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	set, err := openSources(state, keys, r.git, engine.Config{LockWait: 2 * time.Second}, log)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, src := range set.sources() {
		r.t.Cleanup(src.eng.Close)
	}
	g, err := grants.Open(state)
	if err != nil {
		r.t.Fatal(err)
	}
	all := &redact.Redactor{}
	r.removeService = &removeService{
		eng: set, engine: r.docker, docker: r.docker, joins: appnet.Open(state), records: removalRecords{state},
		dumps: dbdump.Store{Dir: filepath.Join(state, dumpDirName)}, dumping: &sync.Mutex{},
		backups: backup.NewManager(filepath.Join(state, "backups"), state, ""), grants: g, secrets: &secretBook{all: all},
		log: log, now: time.Now, mounts: func() ([]string, error) { return r.mounts, nil },
		networkWait: 2 * time.Second, networkPoll: time.Millisecond,
	}
}

func (r *removeRig) state(rel string) string { return filepath.Join(r.root, "state", rel) }

// history gives the stack a deployed commit and a run, as a service that ran for a while has them.
func (r *removeRig) history(name string) {
	r.t.Helper()
	c := gitAt(r.t, r.dir, "rev-parse", "HEAD")
	run := `{"id":"20300102T030405Z-0123abcd","stack":"` + name + `","commit":"` + c + `","trigger":"manual","started":"2030-01-02T03:04:05Z","duration":1,"result":"succeeded"}`
	put(r.t, r.state(filepath.Join(sourcesDir, sourceID(r.dir), "deploy", "state.json")),
		`{"schema":4,"stacks":{"`+name+`":{"deployed":"`+c+`","last_run":`+run+`}},"runs":[`+run+`]}`)
	put(r.t, r.state(filepath.Join(sourcesDir, sourceID(r.dir), "deploy", "runs", "20300102T030405Z-0123abcd.log")), "log\n")
}

// running gives the stack a container, a volume and a network of its own and all that a service keeps for it.
func (r *removeRig) running() {
	r.t.Helper()
	dir := filepath.Join(r.dir, "shop")
	r.docker.parts = compose.ProjectParts{
		Containers: []compose.ProjectContainer{{ID: "id1", Name: "shop-web-1", Project: "shop", WorkingDir: dir}},
		Volumes:    []compose.ProjectObject{{Name: "shop_db"}, {Name: "media"}, {Name: "shop_shared", Users: []string{"blog-app-1"}}},
		Networks:   []compose.ProjectObject{{Name: "shop_default"}},
	}
	r.docker.external, r.docker.proxy = []string{"media"}, true
	anon := strings.Repeat("ab", 32)
	r.docker.details["id1"] = docker.Details{Container: docker.Container{ID: "id1", Name: "shop-web-1"},
		Ports: []docker.Port{{PublicPort: 8080, Protocol: "tcp"}, {PublicPort: 5353, Protocol: "udp"}, {PublicPort: 9000, Protocol: "tcp", HostIP: "127.0.0.1"}},
		Mounts: []docker.Mount{{Type: "volume", Name: anon}, {Type: "volume", Name: "shop_db"}, {Type: "volume", Name: "media"},
			{Type: "bind", Source: "/srv/media"}, {Type: "bind", Source: dir + "/data"}}}
	put(r.t, filepath.Join(dir, "data", "db", "file"), "rows")
	put(r.t, filepath.Join(dir, "secrets.env"), "TOKEN=invented-value-1\n")
	put(r.t, r.state("backups/shop/20300102T030405Z-0123abcd/backup.json"), "{}")
	put(r.t, r.state("backups/blog/20300102T030405Z-0123abcd/backup.json"), "{}")
	put(r.t, r.state("dumps/shop/db.sql"), "dump")
	put(r.t, r.state("dumps/blog/db.sql"), "dump")
	put(r.t, r.state("restore/shop/db.sql"), "dump")
	if err := r.joins.Set(stacks.Stack{Name: "shop", Folder: "shop", Dir: dir, ComposeFiles: []string{"compose.yaml"}}, "web"); err != nil {
		r.t.Fatal(err)
	}
	for _, g := range [][2]string{{control.GrantActionStackRestart, "shop"}, {control.GrantActionUpdateCheck, "shop"}, {control.GrantActionStackRestart, "blog"}} {
		if _, _, err := r.grants.Upsert(control.Grant{User: "example-admin", UID: 4100, Action: g[0], Stack: g[1]}); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *removeRig) getPlan() control.StackRemovePlan {
	r.t.Helper()
	res, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop"}`))
	if err != nil {
		r.t.Fatalf("plan: %v", err)
	}
	return res.(control.StackRemovePlan)
}

func (r *removeRig) removeBy(p control.StackRemovePlan, finish bool) (*control.StackRemoveResult, error) {
	raw, _ := json.Marshal(control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Fingerprint: p.Fingerprint, Finish: finish})
	res, err := r.handleRemove(r.ctx, raw)
	if err != nil {
		return nil, err
	}
	return res.(*control.StackRemoveResult), nil
}

// mustRemove plans and removes, and wants every part done.
func (r *removeRig) mustRemove(finish bool) *control.StackRemoveResult {
	r.t.Helper()
	res, err := r.removeBy(r.getPlan(), finish)
	if err != nil || !res.Complete {
		r.t.Fatalf("remove = %+v, %v", res, err)
	}
	return res
}

func partState(res *control.StackRemoveResult, part string) string {
	for _, p := range res.Parts {
		if p.Part == part {
			return p.State
		}
	}
	return ""
}

func (r *removeRig) wantGone(paths ...string) {
	r.t.Helper()
	for _, p := range paths {
		if exists(p) {
			r.t.Errorf("%s is still there", p)
		}
	}
}

func (r *removeRig) wantThere(paths ...string) {
	r.t.Helper()
	for _, p := range paths {
		if !exists(p) {
			r.t.Errorf("%s is gone", p)
		}
	}
}

func (r *removeRig) wantCode(err error, code, text string) {
	r.t.Helper()
	var ce *control.Error
	if !errors.As(err, &ce) || ce.Code != code || !strings.Contains(ce.Message, text) {
		r.t.Fatalf("error = %v, want %s with %q", err, code, text)
	}
}

// removed checks the end of every complete removal of shop: nothing of it is left, its history is, and the other
// stack and the branch are as they should be.
func (r *removeRig) removed() {
	r.t.Helper()
	r.wantGone(filepath.Join(r.dir, "shop"), filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"), r.state("backups/shop"), r.state("dumps/shop"), r.state("restore/shop"))
	r.wantThere(filepath.Join(r.dir, "blog/compose.yaml"), filepath.Join(r.dir, ".git"), r.state("backups/blog"), r.state("dumps/blog"))
	if kept, err := r.joins.Kept(bareStack(r.eng.sources()[0], "shop", "shop")); kept || err != nil {
		r.t.Errorf("the join is kept: %v, %v", kept, err)
	}
	if got := gitAt(r.t, r.dir, "status", "--porcelain"); got != "" {
		r.t.Errorf("status = %q", got)
	}
	if r.git.remote[r.dir] != "" && r.git.remote[r.dir] != gitAt(r.t, r.dir, "rev-parse", "HEAD") {
		r.t.Error("the working copy did not follow the branch")
	}
	if len(r.docker.parts.Containers)+len(r.docker.parts.Networks) != 0 || r.docker.proxy {
		r.t.Errorf("the engine still has %+v", r.docker.parts)
	}
}

// fullRig is a source whose stack shop has everything a removal has to find, uncommitted changes and a link included.
func fullRig(t *testing.T) (r *removeRig, outside string) {
	t.Helper()
	r = newRemoveRig(t, kindRemote, shopFiles())
	r.history("shop")
	r.restart()
	r.running()
	outside = filepath.Join(r.root, "outside")
	put(t, filepath.Join(outside, "keep"), "x")
	if err := os.Symlink(outside, filepath.Join(r.dir, "shop", "data", "link")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(r.dir, "shop", ".env"), "A=2\n")
	put(t, filepath.Join(r.dir, "shop", "notes.txt"), "x")
	return r, outside
}

func TestRemovePlanNamesWhatGoesAndWhatStays(t *testing.T) {
	r, _ := fullRig(t)
	p := r.getPlan()
	if !p.Listed || p.Nothing || len(p.Blocked) != 0 || p.Folder != filepath.Join(r.dir, "shop") || p.Commit == nil || p.Commit.Remote != exampleURL {
		t.Fatalf("plan = %+v", p)
	}
	var changes, ports, kept []string
	for _, c := range p.Changes {
		changes = append(changes, c.Kind+" "+c.Path)
	}
	for _, o := range p.Ports {
		ports = append(ports, fmt.Sprintf("%d/%s", o.From, o.Protocol))
	}
	for _, k := range p.Keeps {
		kept = append(kept, strings.TrimSpace(k.Kind+" "+k.Name))
	}
	for what, l := range map[string][2][]string{
		"entries":    {p.Entries, {".env", "compose.yaml", "data", "notes.txt", "qhost.yaml", "secrets.env"}},
		"changes":    {changes, {"modified shop/.env", "new shop/notes.txt"}},
		"paths":      {p.Commit.Paths, {"shop/", ".qatlas/qhost/shop.yaml"}},
		"containers": {p.Containers, {"shop-web-1"}},
		"volumes":    {p.Volumes, {"shop_db"}},
		"anonymous":  {p.AnonymousVolumes, {strings.Repeat("ab", 32)}},
		"networks":   {p.Networks, {"shop_default"}},
		"state":      {{p.Settings, p.ProxyNetwork, fmt.Sprint(p.Backups, p.Dumps)}, {".qatlas/qhost/shop.yaml", "qhost-proxy-shop", "1 true"}},
		"grants":     {p.Grants, {"example-admin stack.restart", "example-admin update.check"}},
		"references": {p.PromoteRefs, {"blog"}},
		"ports":      {ports, {"5353/udp", "8080/tcp"}},
		"keeps":      {kept, {"bind-mount /srv/media", "volume media", "volume shop_shared", "runs", "git-history", "backup-targets", "images"}},
	} {
		if !slices.Equal(l[0], l[1]) {
			t.Errorf("%s = %q, want %q", what, l[0], l[1])
		}
	}
}

func TestRemovePlanHoldsNoSecretAndChangesNothing(t *testing.T) {
	r, _ := fullRig(t)
	if data, err := json.Marshal(r.getPlan()); err != nil || strings.Contains(string(data), "invented-value-1") {
		t.Fatalf("the plan holds a secret: %s, %v", data, err)
	}
	if len(r.docker.removed) != 0 || exists(r.state("removals")) || !exists(filepath.Join(r.dir, "shop/data/db/file")) {
		t.Error("the plan changed something")
	}
}

func TestRemoveTakesEverythingOfTheStackAndNothingElse(t *testing.T) {
	r, outside := fullRig(t)
	put(t, filepath.Join(r.dir, "notes", "local.txt"), "x")
	head := gitAt(t, r.dir, "rev-parse", "HEAD")
	res := r.mustRemove(false)
	if got := gitAt(t, r.dir, "diff", "--name-only", head, res.Commit); got != ".qatlas/qhost/shop.yaml\nshop/.env\nshop/compose.yaml\nshop/qhost.yaml" {
		t.Errorf("the commit changes %q", got)
	}
	if !slices.Equal(r.docker.removed, []string{"id1", "shop_db", "shop_default"}) {
		t.Errorf("removed on the engine = %v", r.docker.removed)
	}
	r.wantThere(filepath.Join(outside, "keep"), filepath.Join(r.dir, "notes", "local.txt"))
	if list, err := r.grants.List(); err != nil || len(list) != 1 || list[0].Stack != "blog" {
		t.Errorf("grants = %v, %v", list, err)
	}
	if body, _ := os.ReadFile(filepath.Join(r.dir, ".qatlas/qhost/blog.yaml")); strings.Contains(string(body), "promote_source") {
		t.Errorf("blog still names the stack: %s", body)
	}
	if err := os.RemoveAll(filepath.Join(r.dir, "notes")); err != nil {
		t.Fatal(err)
	}
	r.removed()
}

// entry is the state of shop, which must say that it is removed and keep its last run.
func (r *removeRig) entry() engine.StackState {
	r.t.Helper()
	st, ok, err := r.eng.sources()[0].eng.Stack("shop")
	if err != nil || !ok || !st.Removed || st.Deployed != "" || st.LastRun == nil || st.Stopped != nil {
		r.t.Fatalf("entry = %+v, %v, %v", st, ok, err)
	}
	return st
}

func TestRemoveKeepsTheHistory(t *testing.T) {
	r, _ := fullRig(t)
	r.mustRemove(false)
	r.entry()
	eng := r.eng.sources()[0].eng
	if runs, err := eng.Runs("shop"); err != nil || len(runs) != 1 {
		t.Errorf("runs = %v, %v", runs, err)
	}
	if text, err := eng.Log("20300102T030405Z-0123abcd"); err != nil || text == "" {
		t.Errorf("log = %q, %v", text, err)
	}

}

func TestRemoveRemembersThePortsUntilTheCallerIsDone(t *testing.T) {
	r, _ := fullRig(t)
	r.mustRemove(false)
	if p := r.getPlan(); !p.Resumed || p.Nothing || p.Folder != "" || p.Commit != nil || len(p.Ports) != 2 {
		t.Fatalf("plan before the end = %+v", p)
	}
	r.mustRemove(true)
	if _, err := r.eng.sources()[0].eng.Poll(r.ctx); err != nil {
		t.Fatal(err)
	}
	if st := r.entry(); len(st.Findings) != 1 || strings.Contains(st.Findings[0].Detail, "nothing is stopped") {
		t.Errorf("findings = %+v", st.Findings)
	}
	// The external volume has the label of the project and is still not taken for the stack's.
	if p := r.getPlan(); !p.Nothing || p.Resumed {
		t.Errorf("plan after the end = %+v", p)
	}
}

func TestRemoveChangesNothingWhenThePushFails(t *testing.T) {
	r := newRemoveRig(t, kindRemote, shopFiles())
	r.history("shop")
	r.restart()
	r.running()
	for _, c := range []struct {
		errs []error
		code string
		rec  bool
	}{
		{[]error{gitrepo.ErrPushRejected, gitrepo.ErrPushRejected}, control.CodePushRejected, false},
		{[]error{&gitrepo.RemoteRejectedError{Reason: "protected branch"}}, control.CodePushRejected, false},
		{[]error{errors.New("push failed: no route")}, control.CodeRemote, false},
	} {
		r.git.pushErrs = c.errs
		_, err := r.removeBy(r.getPlan(), false)
		r.wantCode(err, c.code, "nothing was removed")
		if len(r.docker.removed) != 0 || exists(r.state("removals/shop.json")) {
			t.Fatalf("%v: removed %v", c.errs, r.docker.removed)
		}
		r.wantThere(filepath.Join(r.dir, "shop/data/db/file"), filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"), r.state("backups/shop"))
		if st, _, _ := r.eng.sources()[0].eng.Stack("shop"); st.Stopped != nil || st.Deployed == "" {
			t.Fatalf("entry = %+v", st)
		}
	}
	r.mustRemove(false)
	r.removed()
}

// The service ends after the commit: the next one brings the working copy to the branch before anybody asks again,
// so the compose files are gone, and the removal still knows what was external and which ports there were.
func TestRemoveGoesOnAfterARestart(t *testing.T) {
	r := newRemoveRig(t, kindRemote, shopFiles())
	r.history("shop")
	r.restart()
	r.interrupted()
}

// A stack that never ran leaves no entry once its folder is gone; the record alone tells what there is to finish.
func TestRemoveOfAStackThatNeverRanGoesOnAfterARestart(t *testing.T) {
	newRemoveRig(t, kindRemote, shopFiles()).interrupted()
}

func (r *removeRig) interrupted() {
	r.t.Helper()
	t := r.t
	r.running()
	r.docker.fail["containers"] = errors.New("the engine is gone")
	res, err := r.removeBy(r.getPlan(), false)
	if err != nil || res.Complete || !res.Halted || partState(res, "containers") != "failed" || partState(res, "folder") != "skipped" {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	r.wantThere(filepath.Join(r.dir, "shop/data/db/file"), r.state("backups/shop"))
	if st, ok, _ := r.eng.sources()[0].eng.Stack("shop"); ok && st.Stopped == nil {
		t.Fatal("the stack may be started again")
	}

	r.docker.fail = map[string]error{}
	r.restart()
	if _, err := r.eng.sources()[0].eng.Poll(r.ctx); err != nil {
		t.Fatal(err)
	}
	r.wantGone(filepath.Join(r.dir, "shop/compose.yaml"))
	p := r.getPlan()
	if p.Listed || !p.Resumed || p.Commit != nil || !slices.Equal(p.Volumes, []string{"shop_db"}) || len(p.Ports) != 2 ||
		!slices.Equal(p.Entries, []string{"data", "secrets.env"}) {
		t.Fatalf("plan = %+v", p)
	}
	r.mustRemove(true)
	r.removed()
	r.wantGone(r.state("removals/shop.json"))
}

// A part that others do not need fails alone, is named, and the next call does only that.
func TestRemoveNamesTheFailedPartAndFinishesIt(t *testing.T) {
	r := newRemoveRig(t, kindRemote, shopFiles())
	r.history("shop")
	r.restart()
	r.running()
	r.docker.fail["volumes"] = errors.New("volume is in use; token invented-value-1")
	r.docker.noteFor = 1
	res, err := r.removeBy(r.getPlan(), false)
	if err != nil || res.Complete || res.Halted || partState(res, "volumes") != "failed" || partState(res, "proxy-network") != "failed" || partState(res, "folder") != "done" {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	for _, p := range res.Parts {
		if strings.Contains(p.Detail, "invented-value-1") {
			t.Fatalf("a secret is in %+v", p)
		}
	}
	r.docker.fail = map[string]error{}
	// The last call waits until the proxy has left the network.
	r.docker.noteFor = 3
	res = r.mustRemove(true)
	if partState(res, "volumes") != "done" || partState(res, "folder") != "nothing" || partState(res, "commit") != "nothing" {
		t.Fatalf("second = %+v", res)
	}
	r.removed()
	r.wantGone(r.state("removals/shop.json"))
}

func TestRemoveRefusesAnotherPlanAndAMissingConfirmation(t *testing.T) {
	r := newRemoveRig(t, kindRemote, shopFiles())
	r.running()
	p := r.getPlan()
	raw, _ := json.Marshal(control.StackRemoveArgs{Stack: "shop", Confirm: "yes", Fingerprint: p.Fingerprint})
	_, err := r.handleRemove(r.ctx, raw)
	r.wantCode(err, control.CodeConfirmation, "cannot be undone")
	raw, _ = json.Marshal(control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Fingerprint: p.Fingerprint})
	_, err = r.handleRemove(withGrant(r.ctx, control.Grant{}), raw)
	r.wantCode(err, control.CodeNotRoot, "only root")

	put(t, filepath.Join(r.dir, "shop", "new.txt"), "x")
	_, err = r.removeBy(p, false)
	r.wantCode(err, control.CodePlanChanged, "nothing was removed")
	r.dumping.Lock()
	_, err = r.removeBy(r.getPlan(), false)
	r.wantCode(err, control.CodeBusy, "dumped")
	r.dumping.Unlock()
	r.rootless = true
	_, err = r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop"}`))
	r.wantCode(err, control.CodeInvalid, "rootless")
	if len(r.docker.removed) != 0 || !exists(filepath.Join(r.dir, "shop/data/db/file")) {
		t.Fatal("a refused removal removed something")
	}
}

// Other work on the stack keeps the removal out, and the removal keeps every start of the stack out.
func TestRemoveAndOtherWorkOnTheStackExcludeEachOther(t *testing.T) {
	r := newRemoveRig(t, kindRemote, shopFiles())
	r.running()
	p := r.getPlan()
	eng := r.eng.sources()[0].eng
	err := eng.WithStack(r.ctx, "blog", "backup", func(context.Context, stacks.Stack, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(r.dir, "shop", "secrets.env")); err != nil {
		t.Fatal(err)
	}
	p = r.getPlan()
	err = eng.WithStack(r.ctx, "shop", "backup", func(context.Context, stacks.Stack, string) error {
		if got := r.getPlan(); len(got.Blocked) != 1 || got.Fingerprint != p.Fingerprint {
			t.Errorf("plan during a backup = %v", got.Blocked)
		}
		_, err := r.removeBy(p, false)
		r.wantCode(err, control.CodeRunActive, "")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rem, err := eng.BeginRemoval(r.ctx, engine.RemovalTarget{Name: "shop", Folder: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.WithStack(r.ctx, "shop", "backup", func(context.Context, stacks.Stack, string) error { return nil }); !errors.Is(err, engine.ErrRunActive) {
		t.Fatalf("work during a removal: %v", err)
	}
	rem.Close()
}

func TestRemoveIsBlockedBeforeAnythingHappens(t *testing.T) {
	other := []compose.ProjectContainer{{ID: "id9", Name: "shop-x-1", Project: "shop", WorkingDir: "/opt/shop"}}
	for name, c := range map[string]struct {
		prepare func(r *removeRig)
		want    string
	}{
		"mount":      {func(r *removeRig) { r.mounts = []string{"/", r.dir, filepath.Join(r.dir, "shop/data/disk")} }, "mounted in the folder"},
		"repository": {func(r *removeRig) { put(r.t, filepath.Join(r.dir, "shop/.git/HEAD"), "x") }, "Git repository of its own"},
		"foreign":    {func(r *removeRig) { r.docker.parts.Elsewhere = other }, "run from another folder"},
		"config":     {func(r *removeRig) { r.docker.fail["external"] = errors.New("missing variable") }, "external"},
		"same name": {func(r *removeRig) {
			r.addSource(kindLocal, "second", map[string]string{"shop/compose.yaml": shopCompose})
			r.restart()
		}, "same name"},
	} {
		r := newRemoveRig(t, kindRemote, shopFiles())
		r.running()
		c.prepare(r)
		p := r.getPlan()
		if len(p.Blocked) != 1 || !strings.Contains(p.Blocked[0], c.want) {
			t.Errorf("%s: blocked = %q", name, p.Blocked)
		}
		_, err := r.removeBy(p, false)
		r.wantCode(err, control.CodeInvalid, c.want)
		if len(r.docker.removed) != 0 || !exists(filepath.Join(r.dir, "shop/data/db/file")) || gitAt(t, r.dir, "rev-list", "--count", r.git.remote[r.dir]) != "1" {
			t.Errorf("%s: something was removed", name)
		}
	}
}

func rootFiles() map[string]string {
	return map[string]string{"compose.yaml": "name: shop\n" + shopCompose, ".gitignore": "data/\n", "conf/app.conf": "x\n",
		".qatlas/qhost/shop.yaml": "version: 2\nupdate:\n  mode: manual\n", ".qatlas/qhost/old.yaml": "version: 2\n"}
}

func TestRemoveOfARootStackLeavesTheSourceBound(t *testing.T) {
	for _, kind := range []string{kindRemote, kindLocal} {
		removeRoot(t, kind)
	}
}

func removeRoot(t *testing.T, kind string) {
	t.Helper()
	r := newRemoveRig(t, kind, rootFiles())
	r.history("shop")
	r.restart()
	put(t, filepath.Join(r.dir, "data/db"), "rows")
	// The sandbox of the service mounts the source itself.
	r.mounts = []string{r.dir}
	p := r.getPlan()
	if !p.Root || p.Folder != r.dir || !slices.Equal(p.Entries, []string{".gitignore", "compose.yaml", "conf", "data"}) || len(p.Blocked) != 0 {
		t.Fatalf("%s: plan = %+v", kind, p)
	}
	if res := r.mustRemove(false); res.Commit == "" || partState(res, "commit") != "done" {
		t.Fatalf("%s: result = %+v", kind, res)
	}
	// What somebody puts there now is not the stack's any more.
	put(t, filepath.Join(r.dir, "README.md"), "new\n")
	r.mustRemove(true)
	left, err := os.ReadDir(r.dir)
	if names := fmt.Sprint(left); err != nil || names != "[d .git/ d .qatlas/ - README.md]" {
		t.Fatalf("%s: left = %v, %v", kind, left, err)
	}
	r.wantThere(filepath.Join(r.dir, ".qatlas/qhost/old.yaml"))
	r.wantGone(filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"))
	if runs, err := r.eng.Runs("shop"); err != nil || len(runs) != 1 || len(r.eng.sources()) != 1 {
		t.Fatalf("%s: runs = %v, %v", kind, runs, err)
	}
	if got := gitAt(t, r.dir, "ls-files"); got != ".qatlas/qhost/old.yaml" {
		t.Fatalf("%s: tracked = %q", kind, got)
	}
}

func TestRemoveOfARootStackRefusesProjectsInItsFolder(t *testing.T) {
	files := rootFiles()
	files["tools/compose.yaml"] = shopCompose
	r := newRemoveRig(t, kindLocal, files)
	if p := r.getPlan(); len(p.Blocked) != 1 || !strings.Contains(p.Blocked[0], "tools") {
		t.Fatalf("blocked = %q", p.Blocked)
	}
}

func TestRemoveInASourceWithoutARemote(t *testing.T) {
	r := newRemoveRig(t, kindLocal, shopFiles())
	r.history("shop")
	r.restart()
	r.running()
	put(t, filepath.Join(r.dir, "shop", ".env"), "A=2\n")
	gitAt(t, r.dir, "add", "shop/.env")
	if p := r.getPlan(); p.Commit == nil || p.Commit.Remote != "" {
		t.Fatalf("commit = %+v", p.Commit)
	}
	r.mustRemove(true)
	r.removed()
}

// A stack whose folder left the repository long ago still has its data, containers and volumes.
func TestRemoveOfAStackThatLeftTheRepository(t *testing.T) {
	r := newRemoveRig(t, kindLocal, shopFiles())
	r.history("shop")
	r.restart()
	r.running()
	gitAt(t, r.dir, "rm", "-r", "-q", "shop")
	gitAt(t, r.dir, "commit", "-q", "-m", "take shop out")
	if _, err := r.eng.sources()[0].eng.Poll(r.ctx); err != nil {
		t.Fatal(err)
	}
	p := r.getPlan()
	if p.Listed || p.Resumed || !slices.Equal(p.Volumes, []string{"shop_db"}) || !slices.Equal(p.Entries, []string{"data", "secrets.env"}) ||
		p.Commit == nil || !slices.Equal(p.Commit.Paths, []string{"shop/", ".qatlas/qhost/shop.yaml"}) {
		t.Fatalf("plan = %+v", p)
	}
	r.mustRemove(true)
	r.removed()

	// Without a word about the volumes in the history, none is taken for the stack's.
	r = newRemoveRig(t, kindLocal, map[string]string{"blog/compose.yaml": "services: {}\n"})
	r.history("shop")
	r.restart()
	r.docker.parts.Volumes = []compose.ProjectObject{{Name: "shop_db"}}
	if p := r.getPlan(); len(p.Volumes) != 0 || !strings.Contains(p.Keeps[0].Reason, "does not tell") {
		t.Fatalf("plan = %+v", p)
	}

	_, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"nope"}`))
	r.wantCode(err, control.CodeNoSuchStack, "")
}

// The folder of a project that got another name belongs to the new one; only the old project goes.
func TestRemoveOfARenamedProjectLeavesTheFolder(t *testing.T) {
	r := newRemoveRig(t, kindLocal, map[string]string{"app/compose.yaml": "name: shop\nservices: {}\n"})
	r.history("shop")
	state := r.state(filepath.Join(sourcesDir, sourceID(r.dir), "deploy", "state.json"))
	body, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	put(t, state, strings.Replace(string(body), `"shop":{`, `"shop":{"folder":"app",`, 1))
	put(t, filepath.Join(r.dir, "app/compose.yaml"), "name: store\nservices: {}\n")
	gitAt(t, r.dir, "commit", "-q", "-a", "-m", "rename")
	r.restart()
	r.docker.parts.Containers = []compose.ProjectContainer{{ID: "id1", Name: "shop-web-1"}}
	r.docker.fail["containers"] = errors.New("busy")
	if p := r.getPlan(); p.Folder != "" || p.Commit != nil || len(p.Containers) != 1 {
		t.Fatalf("plan = %+v", p)
	}
	if res, err := r.removeBy(r.getPlan(), false); err != nil || !res.Halted {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	r.docker.fail = map[string]error{}
	r.mustRemove(true)
	r.wantThere(filepath.Join(r.dir, "app/compose.yaml"))
	if i := slices.IndexFunc(r.docker.dirs, func(d string) bool { return d != filepath.Join(r.dir, "app") }); i >= 0 {
		t.Fatalf("looked for containers of %s", r.docker.dirs[i])
	}
}

// A stack that cannot be read may have another name than its folder, so nothing is guessed.
func TestRemoveRefusesAnUnreadableStackButNotBrokenSettings(t *testing.T) {
	r := newRemoveRig(t, kindLocal, shopFiles())
	put(t, filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"), "version: 2\nupdate:\n  mode: sometimes\n")
	if p := r.getPlan(); len(p.Blocked) != 0 || !p.Listed {
		t.Fatalf("plan = %+v", p)
	}
	put(t, filepath.Join(r.dir, "shop/compose.yaml"), "services: [\n")
	_, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop"}`))
	r.wantCode(err, control.CodeUnreadable, "nothing was removed")
}

func TestMountInfoAndMountsInAFolder(t *testing.T) {
	got, err := parseMountInfo(strings.NewReader("22 1 8:1 / / rw - ext4 /dev/sda1 rw\n23 22 8:2 / /srv/stacks/shop/my\\040disk rw - ext4 /dev/sdb1 rw\n"))
	if err != nil || !slices.Equal(got, []string{"/", "/srv/stacks/shop/my disk"}) {
		t.Fatalf("mounts = %q, %v", got, err)
	}
	if _, err := parseMountInfo(strings.NewReader("broken\n")); err == nil {
		t.Fatal("a broken list was read")
	}
	dir := t.TempDir()
	mounts := []string{"/", dir, dir + "x", dir + "/a"}
	if in, err := mountedIn(mounts, dir, true); err != nil || !slices.Equal(in, []string{dir + "/a"}) {
		t.Fatalf("root = %v, %v", in, err)
	}
	if in, err := mountedIn(mounts, dir, false); err != nil || len(in) != 2 {
		t.Fatalf("folder = %v, %v", in, err)
	}
}
