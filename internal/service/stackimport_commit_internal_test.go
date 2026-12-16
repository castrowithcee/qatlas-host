package service

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// bareRemote is a bare repository as the remote of a source. push, when set, answers the next push.
type bareRemote struct {
	t        *testing.T
	url      string
	fetchErr error
	push     func(commit string) error
}

// bareCopy is a real repository whose fetches and pushes go to a bareRemote, which internal/gitrepo reaches over SSH only.
type bareCopy struct {
	*gitrepo.Repo
	local *gitrepo.Repo
	r     *bareRemote
	dir   string
}

func (c *bareCopy) Fetch(context.Context) error {
	if c.r.fetchErr != nil {
		return c.r.fetchErr
	}
	gitAt(c.r.t, c.dir, "fetch", "-q", c.r.url, "+refs/heads/main:refs/remotes/origin/main")
	return nil
}

func (c *bareCopy) Push(_ context.Context, commit string) error {
	if answer := c.r.push; answer != nil {
		c.r.push = nil
		return answer(commit)
	}
	if exec.Command("git", "-C", c.dir, "push", "-q", c.r.url, commit+":refs/heads/main").Run() != nil {
		return gitrepo.ErrPushRejected
	}
	gitAt(c.r.t, c.dir, "update-ref", "refs/remotes/origin/main", commit)
	return nil
}

func (c *bareCopy) CommitPaths(ctx context.Context, head string, paths []string, list []stacks.Stack, message string) (string, error) {
	commit, err := c.local.CommitPaths(ctx, head, paths, list, message)
	if err != nil {
		return "", err
	}
	if err := c.Push(ctx, commit); err != nil {
		gitAt(c.r.t, c.dir, "reset", "-q", "--mixed", head)
		return "", err
	}
	return commit, nil
}

// importRig is a source with the stack blog, which the stack shop is imported into.
type importRig struct {
	*removeRig
	remote *bareRemote
}

const importedCompose = "services:\n  web:\n    image: registry.example.test/demo/shop:${V}\n    volumes: [\"./data:/data\", \"./conf/app.ini:/app.ini\"]\n"

func newImportRig(t *testing.T, kind string) *importRig {
	t.Helper()
	files := shopFiles()
	for _, f := range []string{"shop/compose.yaml", "shop/.env", "shop/qhost.yaml", ".qatlas/qhost/shop.yaml"} {
		delete(files, f)
	}
	// Each stack has its own ignore rules here.
	delete(files, ".gitignore")
	r := &importRig{removeRig: newRemoveRig(t, kind, files)}
	if kind == kindRemote {
		r.remote = &bareRemote{t: t, url: filepath.Join(r.root, "remote.git")}
		gitAt(t, r.root, "init", "-q", "--bare", "-b", "main", r.remote.url)
		gitAt(t, r.dir, "push", "-q", r.remote.url, "main")
		gitAt(t, r.dir, "update-ref", "refs/remotes/origin/main", "HEAD")
		r.git.open = func(cfg gitrepo.Config, dir string) (WorkingCopy, error) {
			remote, err := gitrepo.Open(cfg, dir)
			local, lerr := gitrepo.Open(gitrepo.Config{Local: true}, dir)
			return &bareCopy{Repo: remote, local: local, r: r.remote, dir: dir}, errors.Join(err, lerr)
		}
		r.git.remote = map[string]string{}
	}
	r.stage()
	return r
}

// stage puts the files of the stack where the root step of the import puts them.
func (r *importRig) stage() {
	r.t.Helper()
	place := filepath.Join(r.dir, control.StackImportPlace)
	for name, body := range map[string]string{".gitignore": "*\n", "settings.yaml": "version: 2\nupdate:\n  mode: manual\n", "shop/compose.yaml": importedCompose, "shop/.env": "V=1.0.0\n",
		"shop/secrets.env": "TOKEN=invented-value-1\n", "shop/data/rows": "rows", "shop/conf/app.ini": "a=1\n", "shop/notes.txt": "x", "shop/README.md": "x", "shop/docs/guide.md": "x", "shop/docs/draft.md": "x"} {
		put(r.t, filepath.Join(place, name), body)
	}
}

func (r *importRig) commit() (string, error) {
	x := &stackImport{d: &dumpService{c: &containerService{eng: r.eng, log: r.log, secrets: r.secrets}}, moves: &moveCheck{engine: control.EngineSystem}}
	raw, _ := json.Marshal(control.StackImportCommitArgs{Stack: "shop", Source: r.dir, Versioned: []string{"compose.yaml", ".env", "README.md", "docs/guide.md", "conf/app.ini", "gone.txt", "secrets.env", "data/rows"}, SudoUID: 4242424})
	res, err := x.handleCommit(r.ctx, raw)
	if err != nil {
		return "", err
	}
	return res.(control.StackImportCommitResult).Commit, nil
}

func (r *importRig) mustCommit() string {
	r.t.Helper()
	c, err := r.commit()
	if err != nil {
		r.t.Fatal(err)
	}
	return c
}

func (r *importRig) head() string { return gitAt(r.t, r.dir, "rev-parse", "HEAD") }

func (r *importRig) entry() (stopped, there bool) {
	st, ok, err := r.eng.sources()[0].eng.Stack("shop")
	if err != nil {
		r.t.Fatal(err)
	}
	return st.Stopped != nil, ok
}

func (r *importRig) poll() {
	r.t.Helper()
	if _, err := r.eng.sources()[0].eng.Poll(r.ctx); err != nil {
		r.t.Fatal(err)
	}
}

// takeBack removes the stack as the import does it.
func (r *importRig) takeBack() (*control.StackRemoveResult, error) {
	plan, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop","imported":true}`))
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Fingerprint: plan.(control.StackRemovePlan).Fingerprint, Finish: true, Imported: true})
	res, err := r.handleRemove(r.ctx, raw)
	if err != nil {
		return nil, err
	}
	return res.(*control.StackRemoveResult), nil
}

// someone pushes a commit to the remote from another place.
func (r *importRig) someone(files map[string]string) string {
	r.t.Helper()
	dir := filepath.Join(r.root, "someone")
	_ = os.RemoveAll(dir)
	gitAt(r.t, r.root, "clone", "-q", r.remote.url, dir)
	for name, body := range files {
		put(r.t, filepath.Join(dir, name), body)
	}
	gitAt(r.t, dir, "add", "-A")
	gitAt(r.t, dir, "commit", "-q", "-m", "work of someone else")
	gitAt(r.t, dir, "push", "-q", "origin", "main")
	return gitAt(r.t, dir, "rev-parse", "HEAD")
}

// gone checks that the source has nothing of the stack and everything else.
func (r *importRig) gone() {
	r.t.Helper()
	r.wantGone(filepath.Join(r.dir, "shop"), filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"), r.state("removals/shop.json"))
	r.wantThere(filepath.Join(r.dir, "blog/compose.yaml"), filepath.Join(r.dir, ".qatlas/qhost/blog.yaml"))
	if _, there := r.entry(); there {
		r.t.Error("the engine still has an entry of the stack")
	}
	if got := gitAt(r.t, r.dir, "status", "--porcelain"); got != "" {
		r.t.Errorf("status = %q", got)
	}
	if len(r.eng.sources()) != 1 {
		r.t.Error("the source is not bound any more")
	}
}

func TestAnImportJoinsASourceInOneCommit(t *testing.T) {
	for _, kind := range []string{kindLocal, kindRemote} {
		r := newImportRig(t, kind)
		before := r.head()
		c := r.mustCommit()
		if c != r.head() || gitAt(t, r.dir, "rev-parse", "HEAD^") != before {
			t.Fatalf("%s: commit %s on %s, head %s", kind, c, before, r.head())
		}
		files := strings.Split(gitAt(t, r.dir, "show", "--format=", "--name-status", "HEAD"), "\n")
		if want := []string{"A\t.qatlas/qhost/shop.yaml", "A\tshop/.env", "A\tshop/.gitignore", "A\tshop/README.md", "A\tshop/compose.yaml", "A\tshop/conf/app.ini", "A\tshop/docs/guide.md"}; !slices.Equal(files, want) {
			t.Errorf("%s: files = %q", kind, files)
		}
		if msg := gitAt(t, r.dir, "log", "-1", "--format=%B"); msg != "Import stack shop by uid 4242424" {
			t.Errorf("%s: message = %q", kind, msg)
		}
		if strings.Contains(gitAt(t, r.dir, "show", "HEAD"), "invented-value-1") {
			t.Errorf("%s: the commit holds the secret", kind)
		}
		if st := gitAt(t, r.dir, "status", "--porcelain"); st != "" {
			t.Errorf("%s: status = %q", kind, st)
		}
		r.wantThere(filepath.Join(r.dir, "shop/data/rows"), filepath.Join(r.dir, "shop/secrets.env"), filepath.Join(r.dir, "shop/notes.txt"))
		r.wantGone(filepath.Join(r.dir, control.StackImportPlace, "shop"))
		if kind == kindRemote && gitAt(t, r.remote.url, "rev-parse", "main") != c {
			t.Error("the commit was not pushed")
		}
		r.poll()
		if stopped, _ := r.entry(); !stopped {
			t.Errorf("%s: the stack may start before its data is there", kind)
		}
		if err := r.eng.sources()[0].eng.AwaitsFirstRun("shop"); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
}

func TestARefusedImportLeavesTheSourceAsItWas(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(r *importRig)
		code    string
	}{
		"the remote refuses": {func(r *importRig) {
			r.remote.push = func(string) error { return &gitrepo.RemoteRejectedError{Reason: "protected branch"} }
		}, control.CodePushRejected},
		"the push fails": {func(r *importRig) { r.remote.push = func(string) error { return errors.New("push failed: no route") } }, control.CodeRemote},
		"the remote has the folder": {func(r *importRig) {
			r.someone(map[string]string{"shop/compose.yaml": "services: {}\n"})
		}, control.CodePushRejected},
		"the source ignores the stack": {func(r *importRig) {
			put(r.t, filepath.Join(r.dir, ".git/info/exclude"), "compose.yaml\n")
		}, control.CodeInvalid},
		"the source ignores the settings": {func(r *importRig) {
			put(r.t, filepath.Join(r.dir, ".git/info/exclude"), "shop.yaml\n")
		}, control.CodeInvalid},
		"the folder came up meanwhile": {func(r *importRig) {
			put(r.t, filepath.Join(r.dir, ".git/info/exclude"), "shop\n")
			put(r.t, filepath.Join(r.dir, "shop/x"), "x")
		}, control.CodeInvalid},
		"a merge is open": {func(r *importRig) { put(r.t, filepath.Join(r.dir, ".git/MERGE_HEAD"), r.head()+"\n") }, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			r := newImportRig(t, kindRemote)
			before := r.head()
			tc.prepare(r)
			_, err := r.commit()
			r.wantCode(err, tc.code, "")
			if r.head() != before {
				t.Error("the branch moved")
			}
			if _, there := r.entry(); there {
				t.Error("the engine has an entry of the stack")
			}
			r.wantGone(filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"), filepath.Join(r.dir, "shop/compose.yaml"))
			r.wantThere(filepath.Join(r.dir, control.StackImportPlace, "shop/data/rows"), filepath.Join(r.dir, control.StackImportPlace, "settings.yaml"))
			if st := gitAt(t, r.dir, "status", "--porcelain"); st != "" {
				t.Errorf("status = %q", st)
			}
		})
	}
}

func TestAnImportCatchesUpWithARemoteThatMoved(t *testing.T) {
	r := newImportRig(t, kindRemote)
	other := r.someone(map[string]string{"blog/.env": "B=1\n"})
	r.mustCommit()
	if gitAt(t, r.dir, "rev-parse", "HEAD^") != other {
		t.Error("the import is not on top of the commit of the remote")
	}
	r.wantThere(filepath.Join(r.dir, "blog/.env"), filepath.Join(r.dir, "shop/compose.yaml"))
}

func TestAnImportIntoASourceIsRevertedAndCanBeTriedAgain(t *testing.T) {
	for _, kind := range []string{kindLocal, kindRemote} {
		r := newImportRig(t, kind)
		put(t, r.state("backups/shop/20300102T030405Z-0123abcd/backup.json"), "{}")
		before := r.mustCommit()
		// The first run failed, which leaves an entry with a run that a second import must not trip over.
		run := `{"id":"20300102T030405Z-0123abcd","stack":"shop","commit":"` + before + `","trigger":"manual","started":"2030-01-02T03:04:05Z","duration":1,"result":"failed","error":"x"}`
		put(t, r.state(filepath.Join(sourcesDir, sourceID(r.dir), "deploy", "state.json")), `{"schema":4,"stacks":{"shop":{"failed_commit":"`+before+`","last_run":`+run+`}},"runs":[`+run+`]}`)
		r.restart()
		if kind == kindRemote {
			before = r.someone(map[string]string{"blog/.env": "B=1\n"})
		}

		res, err := r.takeBack()
		if err != nil || !res.Complete || res.Commit == "" || res.Commit != r.head() {
			t.Fatalf("%s: %+v, %v, head %s", kind, res, err, r.head())
		}
		r.gone()
		if gitAt(t, r.dir, "rev-parse", "HEAD^") != before {
			t.Errorf("%s: the revert is not on top of the branch", kind)
		}
		if msg := gitAt(t, r.dir, "log", "-1", "--format=%s"); msg != "qhost: revert the import of stack shop" {
			t.Errorf("%s: message = %q", kind, msg)
		}
		if changed := gitAt(t, r.dir, "show", "--format=", "--name-only", "HEAD"); strings.Contains(changed, "blog") {
			t.Errorf("%s: the revert touches another stack: %s", kind, changed)
		}
		if kind == kindRemote {
			r.wantThere(filepath.Join(r.dir, "blog/.env"))
			if gitAt(t, r.remote.url, "rev-parse", "main") != res.Commit {
				t.Error("the revert was not pushed")
			}
		}
		r.wantThere(r.state("backups/shop"))

		if err := os.RemoveAll(filepath.Join(r.dir, control.StackImportPlace)); err != nil {
			t.Fatal(err)
		}
		r.stage()
		r.mustCommit()
		if err := r.eng.sources()[0].eng.AwaitsFirstRun("shop"); err != nil {
			t.Errorf("%s: the second import: %v", kind, err)
		}
	}
}

// The remote takes the commit and then does not answer any more.
func TestAnImportNobodyIsSureOfStaysStoppedUntilTheRemoteAnswers(t *testing.T) {
	for _, landed := range []bool{true, false} {
		r := newImportRig(t, kindRemote)
		before := r.head()
		r.remote.push = func(commit string) error {
			if landed {
				gitAt(t, r.dir, "push", "-q", r.remote.url, commit+":refs/heads/main")
			}
			r.remote.fetchErr = errors.New("fetch failed: no route")
			return errors.New("push failed: the connection was lost")
		}
		_, err := r.commit()
		r.wantCode(err, control.CodeRemote, "not certain")
		if stopped, _ := r.entry(); !stopped || !exists(filepath.Join(r.dir, "shop/compose.yaml")) {
			t.Fatal("the stack could start without its data")
		}
		if _, err := r.takeBack(); err == nil {
			t.Fatal("the import was taken back without the remote")
		}
		r.wantThere(filepath.Join(r.dir, "shop/data/rows"))

		r.remote.fetchErr = nil
		res, err := r.takeBack()
		if err != nil || !res.Complete || (res.Commit != "") != landed {
			t.Fatalf("landed %v: %+v, %v", landed, res, err)
		}
		r.gone()
		if !landed && r.head() != before {
			t.Error("a commit that never landed was reverted")
		}
		if landed && gitAt(t, r.remote.url, "ls-tree", "-r", "--name-only", "main", "shop") != "" {
			t.Error("the remote still has the stack")
		}
	}
}

func TestTheFileOfASecretIsNotCommittedByAnImport(t *testing.T) {
	r := newImportRig(t, kindLocal)
	put(t, filepath.Join(r.dir, control.StackImportPlace, "shop/compose.yaml"), importedCompose+"secrets:\n  key:\n    file: README.md\n")
	r.mustCommit()
	if files := gitAt(t, r.dir, "show", "--format=", "--name-only", "HEAD"); strings.Contains(files, "README.md") {
		t.Errorf("files = %s", files)
	}
	if _, err := os.Lstat(filepath.Join(r.dir, "shop/README.md")); errors.Is(err, fs.ErrNotExist) {
		t.Error("the file is gone")
	}
}
