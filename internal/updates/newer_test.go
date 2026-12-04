package updates

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const oldDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

func floatingStack(tag string) stacks.Stack {
	return patchStack(
		stacks.Finding{Service: "db", Kind: stacks.FindingFixedTag, Image: host + "/demo/db", Tag: tag},
		stacks.Finding{Service: "web", Kind: stacks.FindingFloatingTag, Image: host + "/demo/web", Tag: "latest"},
		stacks.Finding{Service: "cache", Kind: stacks.FindingFixedTag, Image: host + "/demo/cache", Tag: "7.2.7"},
	)
}

func newerServer(t *testing.T) (*registrytest.Server, string) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/db": {"16-alpine"}, "demo/web": {"latest"}, "demo/cache": {"7.2.7"},
	}})
	repo, err := registry.ParseRepo(host + "/demo/db")
	if err != nil {
		t.Fatal(err)
	}
	d := detector(srv.URL, anonymous)
	c, _ := (&run{d: d, clients: map[string]*registry.Client{}, creds: map[string]error{}}).client(repo.Host)
	cur, err := c.Digest(context.Background(), repo, "16-alpine")
	if err != nil {
		t.Fatal(err)
	}
	return srv, cur
}

func running(digest string) func(string) []engine.ImageFingerprint {
	return func(string) []engine.ImageFingerprint {
		return []engine.ImageFingerprint{
			{Service: "db", Image: host + "/demo/db:16-alpine", RepoDigest: digest},
			{Service: "web", Image: host + "/demo/web:latest", RepoDigest: digest},
			{Service: "cache", Image: host + "/demo/cache:7.2.7", RepoDigest: oldDigest},
		}
	}
}

func TestNewerImageUnderSameTag(t *testing.T) {
	srv, cur := newerServer(t)
	d := detector(srv.URL, anonymous).WithPatches()
	d.Running = running(oldDigest)
	got := check(t, d, floatingStack("16-alpine"))["s"].Patches
	if len(got) != 2 || !got[0].Newer || got[0].Service != "db" || got[0].Current != "16-alpine" || got[0].Available != cur ||
		got[1].Service != "web" || got[1].Current != "latest" {
		t.Fatalf("patches = %+v", got)
	}
	// A complete tag is left to the patch lookup and is never compared by digest.
	if slices.ContainsFunc(got, func(n engine.PatchNote) bool { return n.Service == "cache" }) {
		t.Fatalf("complete tag compared: %+v", got)
	}
}

func TestNoNewerImageForSameDigestMissingFingerprintOrError(t *testing.T) {
	srv, cur := newerServer(t)
	cases := map[string]struct {
		run   func(string) []engine.ImageFingerprint
		stack stacks.Stack
	}{
		"same digest":    {running(cur), floatingStack("16-alpine")},
		"no fingerprint": {func(string) []engine.ImageFingerprint { return nil }, floatingStack("16-alpine")},
		"no repo digest": {running(""), floatingStack("16-alpine")},
		"other image":    {running(oldDigest), patchStack(stacks.Finding{Service: "db", Kind: stacks.FindingFixedTag, Image: host + "/demo/db", Tag: "15-alpine"})},
		"registry error": {func(string) []engine.ImageFingerprint {
			return []engine.ImageFingerprint{{Service: "db", Image: host + "/demo/gone:16-alpine", RepoDigest: oldDigest}}
		}, patchStack(stacks.Finding{Service: "db", Kind: stacks.FindingFixedTag, Image: host + "/demo/gone", Tag: "16-alpine"})},
		"no digest function": {nil, floatingStack("16-alpine")},
	}
	for name, tc := range cases {
		d := detector(srv.URL, anonymous).WithPatches()
		d.Running = tc.run
		for _, n := range check(t, d, tc.stack)["s"].Patches {
			if n.Newer {
				t.Errorf("%s: note %+v", name, n)
			}
		}
	}
}

func TestNewerImageAsksOncePerImageAndRun(t *testing.T) {
	srv, _ := newerServer(t)
	d := detector(srv.URL, anonymous).WithPatches()
	d.Running = running(oldDigest)
	st := floatingStack("16-alpine")
	st2 := st
	st2.Name = "t"
	before := len(srv.Requests()) // newerServer itself read the digest of demo/db once
	check(t, d, st, st2)
	heads := 0
	for _, r := range srv.Requests()[before:] {
		if strings.HasPrefix(r, "HEAD ") && strings.Contains(r, "/demo/db/") {
			heads++
		}
	}
	if heads != 1 {
		t.Fatalf("HEAD requests for demo/db = %d, want 1", heads)
	}
}

func TestNoDigestLookupWithoutPatchesRequest(t *testing.T) {
	srv, _ := newerServer(t)
	d := detector(srv.URL, anonymous)
	d.Running = running(oldDigest)
	before := len(srv.Requests()) // newerServer itself read the digest of demo/db once
	check(t, d, floatingStack("16-alpine"))
	for _, r := range srv.Requests()[before:] {
		if strings.HasPrefix(r, "HEAD ") {
			t.Fatalf("unexpected %s", r)
		}
	}
}
