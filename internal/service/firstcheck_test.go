package service_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/service/servicetest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// firstCheckFiles leaves demo-stack the only stack with an image, so the registry only hears its checks.
var firstCheckFiles = map[string]string{"plain-stack/compose.yaml": "services:\n  app:\n    command: [sleep, infinity]\n"}

func firstCheckHarness(t *testing.T, reg *fakeRegistry) (*harness, *svcClock, *noticeLog, *sequentialDeployer) {
	t.Helper()
	dep, clock, notices := &sequentialDeployer{}, &svcClock{now: noon}, &noticeLog{}
	quiet := func(c *service.Config) { c.MonitorInterval, c.PollInterval = 24*time.Hour, 24*time.Hour }
	h := boundWith(t, dep, firstCheckFiles, withRegistry(reg.URL), withClock(clock, notices), quiet)
	return h, clock, notices, dep
}

// awaitLists waits until the registry has answered n requests for the tag list.
func awaitLists(t *testing.T, reg *fakeRegistry, n int) {
	t.Helper()
	for deadline := testwait.Deadline(10 * time.Second); reg.listCount() < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the registry saw %d requests, want %d", reg.listCount(), n)
		}
	}
}

func TestFirstRunStoresTheCheckOnceAndChangesNothing(t *testing.T) {
	reg := newFakeRegistry(t, "0.9.1", "1.2.3", "1.3.0")
	// demo-stack is in automatic mode: only the first check's own rule keeps it from updating
	h, _, notices, dep := firstCheckHarness(t, reg)
	awaitLists(t, reg, 1)
	var got control.StackUpdates
	for deadline := testwait.Deadline(10 * time.Second); len(got.Items) == 0; time.Sleep(time.Millisecond) {
		if got = storedUpdates(t, h, "demo-stack"); time.Now().After(deadline) {
			t.Fatalf("nothing stored for demo-stack: %+v", got)
		}
	}
	if it := got.Items[0]; it.Status != "update" || it.Current != "1.2.3" || it.Selected != "1.3.0" {
		t.Fatalf("demo-stack updates = %+v", got)
	}
	pulls, _ := dep.pulled()
	if n := len(slices.DeleteFunc(slices.Clone(pulls), func(s string) bool { return s != "demo-stack" })); n != 1 || len(h.git.Pushed()) != 0 || len(notices.all()) != 0 {
		t.Fatalf("the check changed or reported something: pulls %v, pushed %q, notices %v", pulls, h.git.Pushed(), notices.all())
	}

	// a second successful run finds a stored check and asks nothing
	before := runCount(t, h)
	if err := h.call(control.DeployCommand, control.DeployArgs{Stack: "demo-stack"}, nil); err != nil {
		t.Fatal(err)
	}
	for deadline := testwait.Deadline(10 * time.Second); runCount(t, h) == before; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no second run")
		}
	}
	time.Sleep(100 * time.Millisecond) // a request that must not happen has no event to wait for
	if n := reg.listCount(); n != 1 {
		t.Fatalf("the registry saw %d requests, want 1", n)
	}
}

func TestFirstCheckAsksAgainWithDoubledWaitUpToHalfAnHour(t *testing.T) {
	reg := newFakeRegistry(t, "1.2.3", "1.3.0")
	reg.setStatus(http.StatusTooManyRequests)
	h, clock, _, _ := firstCheckHarness(t, reg)
	// the service logs each wait once its timer is set, so the clock moves on only after that
	waits := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	for i, wait := range waits {
		awaitLogged(t, h, i+1)
		if want := "wait=" + wait.String(); !strings.Contains(lastLine(h.logs.String(), "asking again"), want) {
			t.Fatalf("wait %d: want %s in %q", i+1, want, lastLine(h.logs.String(), "asking again"))
		}
		clock.Advance(wait)
	}
	awaitLogged(t, h, len(waits)+1) // the last advance made one more throttled check
	reg.setStatus(0)
	clock.Advance(30 * time.Minute)
	for deadline := testwait.Deadline(10 * time.Second); firstItem(t, h).Status != "update"; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the answer after the wait was not stored: %+v", firstItem(t, h))
		}
	}
}

// awaitLogged waits until the service has logged that it asks again n times.
func awaitLogged(t *testing.T, h *harness, n int) {
	t.Helper()
	for deadline := testwait.Deadline(10 * time.Second); strings.Count(h.logs.String(), "asking again") < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the service logged %d repeats, want %d", strings.Count(h.logs.String(), "asking again"), n)
		}
	}
}

func lastLine(logs, containing string) string {
	var last string
	for _, l := range strings.Split(logs, "\n") {
		if strings.Contains(l, containing) {
			last = l
		}
	}
	return last
}

// firstItem is the first stored item of demo-stack, empty while nothing is stored.
func firstItem(t *testing.T, h *harness) control.UpdateInfo {
	t.Helper()
	if items := storedUpdates(t, h, "demo-stack").Items; len(items) > 0 {
		return items[0]
	}
	return control.UpdateInfo{}
}

// The cleanup of the harness waits for the service to return, so a repeat that outlived it would hang the test.
func TestFirstCheckRepeatEndsWithTheService(t *testing.T) {
	reg := newFakeRegistry(t, "1.2.3")
	reg.setStatus(http.StatusTooManyRequests)
	firstCheckHarness(t, reg)
	awaitLists(t, reg, 1)
}

// The check after the first run only stores. Reporting stays with the regular check, which names the version
// that was available at the first run, once.
func TestFirstCheckLeavesTheFirstReportToTheRegularCheck(t *testing.T) {
	r, _ := pollHarness(t, map[string]string{servicetest.Settings("demo-stack"): intervalRules("manual", 30)})
	if s := storedUpdates(t, r.harness, "demo-stack"); len(s.Items) != 1 || s.Items[0].Selected != "1.3.0" || len(r.notices.all()) != 0 {
		t.Fatalf("after the first run: updates %+v, notices %+v", s, r.notices.all())
	}
	for range 3 {
		r.step(t)
	}
	got := r.notices.all()
	if len(got) != 1 || got[0].Stack != "demo-stack" || got[0].Items[0].Selected != "1.3.0" {
		t.Fatalf("notices = %+v", got)
	}
}
