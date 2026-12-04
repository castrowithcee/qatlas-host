package service_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/changelog"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// waitHarness is a bound service with invented users and a clock the test moves; the registry and GitHub are
// local fakes. The release list stays fresh for a minute, so a stored list is old after two.
func waitHarness(t *testing.T) (h *harness, p *peers, clock *svcClock, srv *registrytest.Server, gh *fakeGitHub) {
	t.Helper()
	p, clock = &peers{}, &svcClock{now: noon}
	var seen atomic.Pointer[control.Registry]
	srv = registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": demoTags},
		Labels: map[string]string{sourceLabel: demoSourceURL}})
	gh = newFakeGitHub(t)
	h = boundWith(t, nil, nil, withPeers(t, p, &seen), withRegistry(srv.URL), withClock(clock, nil), func(c *service.Config) {
		c.Changelog = changelog.Options{BaseURL: gh.srv.URL, MinInterval: -1, CacheTTL: time.Minute, Now: clock.Now}
	})
	return h, p, clock, srv, gh
}

func refreshOf(t *testing.T, h *harness, a control.UpdatesArgs) control.StackUpdates {
	t.Helper()
	var res control.UpdatesResult
	if err := h.call(control.UpdatesListCommand, a, &res); err != nil {
		t.Fatal(err)
	}
	return stackNamed(res, a.Stack)
}

func TestARefreshWithoutRootWaitsFiveMinutesPerStack(t *testing.T) {
	h, p, clock, srv, _ := waitHarness(t)
	p.as(exampleAdmin)
	refresh := control.UpdatesArgs{Stack: "demo-stack", Refresh: true}

	first := refreshOf(t, h, refresh)
	asked := tagListCalls(srv)
	if first.Cached || first.Checked.IsZero() || asked == 0 {
		t.Fatalf("the first refresh did not ask: %+v, %d tag lists", first, asked)
	}
	// Within the wait the stored result comes back with its age, and no registry is asked.
	again := refreshOf(t, h, refresh)
	if !again.Cached || !again.Checked.Equal(first.Checked) || len(again.Items) == 0 || tagListCalls(srv) != asked {
		t.Fatalf("second refresh: %+v, %d tag lists", again, tagListCalls(srv))
	}
	// Another stack has its own wait.
	if other := refreshOf(t, h, control.UpdatesArgs{Stack: "plain-stack", Refresh: true}); other.Cached {
		t.Fatalf("plain-stack was held: %+v", other)
	}
	clock.Advance(5*time.Minute - time.Second)
	if held := refreshOf(t, h, refresh); !held.Cached {
		t.Fatalf("held too short: %+v", held)
	}
	clock.Advance(time.Second)
	asked = tagListCalls(srv)
	if fresh := refreshOf(t, h, refresh); fresh.Cached || tagListCalls(srv) == asked {
		t.Fatalf("after the wait: %+v", fresh)
	}
}

func TestRootAndAnUpdateCheckGrantSkipTheRegistryWait(t *testing.T) {
	h, p, _, srv, _ := waitHarness(t)
	refresh := control.UpdatesArgs{Stack: "demo-stack", Refresh: true}
	p.as(exampleAdmin)
	refreshOf(t, h, refresh)

	p.as(0)
	asked := tagListCalls(srv)
	if root := refreshOf(t, h, refresh); root.Cached || tagListCalls(srv) == asked {
		t.Fatalf("root was held: %+v", root)
	}

	grant(t, h, p, control.GrantActionUpdateCheck, "demo-stack")
	p.as(exampleAdmin)
	asked = tagListCalls(srv)
	if g := refreshOf(t, h, refresh); g.Cached || tagListCalls(srv) == asked {
		t.Fatalf("the grant did not lift the wait: %+v", g)
	}
	// The grant names one stack and one form: another stack, all stacks and a form with more are held.
	refreshOf(t, h, control.UpdatesArgs{Stack: "plain-stack", Refresh: true})
	if held := refreshOf(t, h, control.UpdatesArgs{Stack: "plain-stack", Refresh: true}); !held.Cached {
		t.Fatalf("a grant of another stack lifted the wait: %+v", held)
	}
	asked = tagListCalls(srv)
	var all control.UpdatesResult
	if err := h.call(control.UpdatesListCommand, control.UpdatesArgs{Refresh: true}, &all); err != nil {
		t.Fatal(err)
	}
	if !stackNamed(all, "demo-stack").Cached || !stackNamed(all, "plain-stack").Cached {
		t.Fatalf("a grant covered all stacks: %+v", all)
	}
	if err := h.call(control.UpdatesListCommand, map[string]any{"stack": "demo-stack", "refresh": true, "extra": 1}, nil); !hasCode(err, control.CodeBadRequest) {
		t.Fatalf("extra argument = %v", err)
	}
	if tagListCalls(srv) != asked {
		t.Fatal("a held request asked a registry")
	}
}

func TestAUserWithoutAccessIsStillRefused(t *testing.T) {
	h, p, _, srv, gh := waitHarness(t)
	for _, uid := range []uint32{exampleReader, exampleOutsider} {
		p.as(uid)
		for _, call := range []struct {
			name string
			args any
		}{
			{control.UpdatesListCommand, control.UpdatesArgs{Stack: "demo-stack", Refresh: true}},
			{control.UpdatesListCommand, control.UpdatesArgs{Stack: "demo-stack", Changelog: true}},
			{control.ChangelogShowCommand, control.ChangelogArgs{Stack: "demo-stack"}},
		} {
			wantCode(t, h.call(call.name, call.args, nil), control.CodeNoAccess)
		}
	}
	if tagListCalls(srv) != 0 {
		t.Fatal("a refused user caused a registry request")
	}
	if paths, _ := gh.requests(); len(paths) != 0 {
		t.Fatalf("a refused user caused GitHub requests: %v", paths)
	}
}

// notesAsAdmin stores a check, reads the notes once as the administrator at noon, and returns the way to read
// them again and the number of GitHub requests so far.
func notesAsAdmin(t *testing.T, h *harness, p *peers, gh *fakeGitHub) (show func() control.ChangelogInfo, requests func() int) {
	t.Helper()
	p.as(exampleAdmin)
	show = func() control.ChangelogInfo {
		t.Helper()
		var res control.ChangelogResult
		if err := h.call(control.ChangelogShowCommand, control.ChangelogArgs{Stack: "demo-stack"}, &res); err != nil {
			t.Fatal(err)
		}
		// The notes within the ceiling come first; the major notes follow.
		if len(res.Items) == 0 || res.Items[0].Kind != control.ChangelogKindUpdate {
			t.Fatalf("items = %+v", res.Items)
		}
		return res.Items[0]
	}
	requests = func() int { paths, _ := gh.requests(); return len(paths) }
	refreshOf(t, h, control.UpdatesArgs{Stack: "demo-stack", Refresh: true})
	first := show()
	if releaseVersions(first) != "1.3.0,1.2.4" || !first.Fetched.Equal(noon) || first.Stale || requests() != 1 {
		t.Fatalf("first = %+v, %d requests", first, requests())
	}
	return show, requests
}

func TestReleaseNotesWithoutRootComeStoredWithTheirAge(t *testing.T) {
	h, p, clock, _, gh := waitHarness(t)
	show, requests := notesAsAdmin(t, h, p, gh)
	// Two minutes on, the list is not fresh any more but a fresh query is not allowed: the stored one comes
	// back, marked stale with the time it was read.
	clock.Advance(2 * time.Minute)
	held := show()
	if releaseVersions(held) != "1.3.0,1.2.4" || !held.Stale || !held.Fetched.Equal(noon) || requests() != 1 {
		t.Fatalf("held = %+v, %d requests", held, requests())
	}
	// The same through the listing with --changelog.
	var res control.UpdatesResult
	if err := h.call(control.UpdatesListCommand, control.UpdatesArgs{Stack: "demo-stack", Changelog: true}, &res); err != nil {
		t.Fatal(err)
	}
	if c := stackNamed(res, "demo-stack").Changelogs; len(c) == 0 || !c[0].Stale || requests() != 1 {
		t.Fatalf("listing = %+v, %d requests", c, requests())
	}
	// root is not held back.
	p.as(0)
	if root := show(); root.Stale || requests() != 2 {
		t.Fatalf("root = %+v, %d requests", root, requests())
	}
}

func TestReleaseNotesWaitFifteenMinutesUnlessAGrantLiftsIt(t *testing.T) {
	h, p, clock, _, gh := waitHarness(t)
	show, requests := notesAsAdmin(t, h, p, gh)
	clock.Advance(15*time.Minute - time.Second)
	if early := show(); !early.Stale || requests() != 1 {
		t.Fatalf("held too short = %+v, %d requests", early, requests())
	}
	clock.Advance(time.Second)
	if fresh := show(); fresh.Stale || requests() != 2 {
		t.Fatalf("after the wait = %+v, %d requests", fresh, requests())
	}
	// A grant for the stack lifts the wait.
	clock.Advance(2 * time.Minute)
	if again := show(); !again.Stale || requests() != 2 {
		t.Fatalf("held again = %+v, %d requests", again, requests())
	}
	grant(t, h, p, control.GrantActionUpdateCheck, "demo-stack")
	if g := show(); g.Stale || requests() != 3 {
		t.Fatalf("grant = %+v, %d requests", g, requests())
	}
}
