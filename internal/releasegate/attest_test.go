package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newClone returns a clone with one pushed commit on main.
func newClone(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	root := t.TempDir()
	origin, work := filepath.Join(root, "origin.git"), filepath.Join(root, "work")
	mustGit(t, root, "init", "--bare", "-b", "main", origin)
	mustGit(t, root, "clone", "-q", origin, work)
	mustGit(t, work, "checkout", "-q", "-B", "main")
	if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, work, "add", "a.txt")
	mustGit(t, work, "commit", "-q", "-m", "first")
	mustGit(t, work, "push", "-q", "origin", "main")
	return work
}

// fakeGitHub answers the commit lookup with the given tree (404 when empty) and records posted statuses.
func fakeGitHub(t *testing.T, sha, tree string, posted *[]map[string]string) *client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/git/commits/"+sha && tree != "":
			_ = json.NewEncoder(w).Encode(map[string]any{"tree": map[string]string{"sha": tree}})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/statuses/"+sha:
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			*posted = append(*posted, in)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("{}"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return newClient(srv.URL, "o/r", "fake-token")
}

func reasonOf(t *testing.T, err error, want string) {
	t.Helper()
	if r, ok := errors.AsType[*refusal](err); !ok || r.reason != want {
		t.Fatalf("error = %v, want refusal %q", err, want)
	}
}

func fullProof(t *testing.T, work string) {
	t.Helper()
	for _, s := range []string{stageScenario, stageAcceptance} {
		if err := record(work, s); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAttestSetsStatusForCheckedPushedCommit(t *testing.T) {
	work := newClone(t)
	sha, tree := mustGit(t, work, "rev-parse", "HEAD"), mustGit(t, work, "rev-parse", "HEAD^{tree}")
	fullProof(t, work)
	var posted []map[string]string
	if err := attest(work, "HEAD", fakeGitHub(t, sha, tree, &posted), true); err != nil {
		t.Fatal(err)
	}
	if len(posted) != 1 || posted[0]["state"] != "success" || posted[0]["context"] != statusContext ||
		!strings.Contains(posted[0]["description"], "tree="+tree) {
		t.Fatalf("posted = %v", posted)
	}
	// The status must satisfy the workflow side for the same tree.
	s := []commitStatus{{ID: 1, Context: posted[0]["context"], State: posted[0]["state"], Description: posted[0]["description"]}}
	if err := judgeProof(s, tree); err != nil {
		t.Fatal(err)
	}
}

// The local proof must cover both stages for exactly the tree of the commit.
func TestAttestNeedsLocalProof(t *testing.T) {
	t.Run("no local proof", func(t *testing.T) {
		work := newClone(t)
		var posted []map[string]string
		err := attest(work, "HEAD", fakeGitHub(t, mustGit(t, work, "rev-parse", "HEAD"), mustGit(t, work, "rev-parse", "HEAD^{tree}"), &posted), true)
		reasonOf(t, err, reasonNoLocalProof)
		if len(posted) != 0 {
			t.Fatal("status set without proof")
		}
	})
	t.Run("scenario only", func(t *testing.T) {
		work := newClone(t)
		if err := record(work, stageScenario); err != nil {
			t.Fatal(err)
		}
		var posted []map[string]string
		err := attest(work, "HEAD", fakeGitHub(t, mustGit(t, work, "rev-parse", "HEAD"), mustGit(t, work, "rev-parse", "HEAD^{tree}"), &posted), true)
		reasonOf(t, err, reasonNoLocalProof)
	})
	t.Run("proof is for another tree", func(t *testing.T) {
		work := newClone(t)
		fullProof(t, work)
		if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("b\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, "commit", "-q", "-am", "second")
		mustGit(t, work, "push", "-q", "origin", "main")
		var posted []map[string]string
		err := attest(work, "HEAD", fakeGitHub(t, mustGit(t, work, "rev-parse", "HEAD"), mustGit(t, work, "rev-parse", "HEAD^{tree}"), &posted), true)
		reasonOf(t, err, reasonNoLocalProof)
		if len(posted) != 0 {
			t.Fatal("status set for an unchecked tree")
		}
	})
	t.Run("same tree, other commit still counts", func(t *testing.T) {
		work := newClone(t)
		fullProof(t, work)
		mustGit(t, work, "commit", "-q", "--allow-empty", "-m", "empty")
		mustGit(t, work, "push", "-q", "origin", "main")
		var posted []map[string]string
		sha, tree := mustGit(t, work, "rev-parse", "HEAD"), mustGit(t, work, "rev-parse", "HEAD^{tree}")
		if err := attest(work, "HEAD", fakeGitHub(t, sha, tree, &posted), true); err != nil || len(posted) != 1 {
			t.Fatalf("err = %v, posted = %v", err, posted)
		}
	})
}

// The status goes only to a commit that is on origin/main and that GitHub has with the same tree.
func TestAttestNeedsPushedCommit(t *testing.T) {
	t.Run("not pushed", func(t *testing.T) {
		work := newClone(t)
		if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("b\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, "commit", "-q", "-am", "local only")
		fullProof(t, work)
		var posted []map[string]string
		err := attest(work, "HEAD", fakeGitHub(t, mustGit(t, work, "rev-parse", "HEAD"), mustGit(t, work, "rev-parse", "HEAD^{tree}"), &posted), true)
		reasonOf(t, err, reasonNotPushed)
		if len(posted) != 0 {
			t.Fatal("status set for an unpushed commit")
		}
	})
	t.Run("commit unknown to GitHub", func(t *testing.T) {
		work := newClone(t)
		fullProof(t, work)
		var posted []map[string]string
		err := attest(work, "HEAD", fakeGitHub(t, mustGit(t, work, "rev-parse", "HEAD"), "", &posted), true)
		reasonOf(t, err, reasonNotOnGitHub)
		if len(posted) != 0 {
			t.Fatal("status set for a commit GitHub does not have")
		}
	})
	t.Run("GitHub has another tree", func(t *testing.T) {
		work := newClone(t)
		fullProof(t, work)
		var posted []map[string]string
		err := attest(work, "HEAD", fakeGitHub(t, mustGit(t, work, "rev-parse", "HEAD"), strings.Repeat("3", 40), &posted), true)
		reasonOf(t, err, reasonNotOnGitHub)
	})
	t.Run("not a commit", func(t *testing.T) {
		work := newClone(t)
		var posted []map[string]string
		if err := attest(work, "nonexistent", fakeGitHub(t, "x", "", &posted), true); err == nil {
			t.Fatal("unknown commit accepted")
		}
	})
}

func TestRecord(t *testing.T) {
	t.Run("dirty tree", func(t *testing.T) {
		work := newClone(t)
		if err := os.WriteFile(filepath.Join(work, "untracked.txt"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		reasonOf(t, record(work, stageScenario), reasonDirtyTree)
		tree := mustGit(t, work, "rev-parse", "HEAD^{tree}")
		if ok, _ := hasProof(work, tree, stageScenario); ok {
			t.Fatal("proof recorded on a dirty tree")
		}
	})
	t.Run("acceptance needs scenario", func(t *testing.T) {
		work := newClone(t)
		reasonOf(t, record(work, stageAcceptance), reasonNoScenario)
	})
	t.Run("unknown stage", func(t *testing.T) {
		if err := record(newClone(t), "partial"); err == nil {
			t.Fatal("unknown stage accepted")
		}
	})
	t.Run("proof lives in the git directory", func(t *testing.T) {
		work := newClone(t)
		fullProof(t, work)
		if st := mustGit(t, work, "status", "--porcelain"); st != "" {
			t.Fatalf("proof dirtied the work tree: %s", st)
		}
	})
}

func TestClientReads(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/o/r/git/matching-refs/tags/v1.2.3"):
			_, _ = w.Write([]byte(`[{"ref":"refs/tags/v1.2.30"}]`))
		case strings.HasSuffix(r.URL.Path, "/statuses"):
			_, _ = w.Write([]byte(`[{"id":2,"context":"qhost/final-check","state":"success","description":"d"}]`))
		case strings.HasSuffix(r.URL.Path, "/check-runs"):
			_, _ = w.Write([]byte(`{"total_count":1,"check_runs":[{"id":1,"name":"test","status":"completed","conclusion":"success"}]}`))
		default:
			http.Error(w, "no", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()
	c := newClient(srv.URL, "o/r", "fake-token")
	if ok, err := c.tagExists("v1.2.3"); err != nil || ok {
		t.Fatalf("prefix match counted as existing tag: %v %v", ok, err)
	}
	if s, err := c.statuses("abc"); err != nil || len(s) != 1 || s[0].State != "success" {
		t.Fatalf("statuses = %v %v", s, err)
	}
	if r, err := c.checkRuns("abc"); err != nil || len(r) != 1 {
		t.Fatalf("runs = %v %v", r, err)
	}
	_, _, err := c.commitTree("abc")
	if err == nil || strings.Contains(err.Error(), "fake-token") {
		t.Fatalf("error = %v", err)
	}
}
