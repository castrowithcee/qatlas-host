package service_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/service"
)

// awaitRetries moves the clock through the repeats of the window until they end, as the waits double to 15 minutes.
func awaitRetries(t *testing.T, clock *svcClock) {
	t.Helper()
	at := windowStart
	for _, wait := range []time.Duration{1, 2, 4, 8, 15, 15} {
		wait *= time.Minute
		clock.awaitTimer(t, at.Add(wait))
		clock.Advance(wait)
		at = at.Add(wait)
	}
}

func TestWindowSendsCheckFailedOnceForAStackThatStaysThrottledToTheEnd(t *testing.T) {
	rcv, reg := newReceiver(t), newRetryRegistry(t)
	h, clock := retryHarness(t, reg, &sequentialDeployer{}, withNotify(rcv))
	addWebhook(t, h, "cf", rcv.url("/cf"), "check-failed")
	limitDemoApp(reg, "")
	startWindow(t, h, clock)

	awaitRetries(t, clock)
	awaitWindowDone(t, h)
	rcv.await(t, "/cf", 1)
	time.Sleep(200 * time.Millisecond)
	got := rcv.seen("/cf")
	if len(got) != 1 || got[0].Event != "check-failed" || got[0].Stack != "demo-stack" {
		t.Fatalf("receiver saw %+v", got)
	}
	if !strings.Contains(string(got[0].Body), "DEMO_APP_VERSION: the registry limits requests") {
		t.Fatalf("the reason is missing: %s", got[0].Body)
	}
	if !strings.Contains(string(got[0].Body), `"skipped_in_row":1`) {
		t.Fatalf("the counter is missing: %s", got[0].Body)
	}
}

func TestWindowSendsNoCheckFailedForAStackThatRecoversInARepeat(t *testing.T) {
	reg, hook := newRetryRegistry(t), newReceiver(t)
	h, clock := retryHarness(t, reg, &sequentialDeployer{}, withNotify(hook))
	addWebhook(t, h, "cf", hook.url("/cf"), "check-failed")
	limitDemoApp(reg, "")
	startWindow(t, h, clock)
	clock.awaitTimer(t, windowStart.Add(time.Minute))
	reg.setStatus(0)
	clock.Advance(time.Minute)
	awaitWindowDone(t, h)
	time.Sleep(200 * time.Millisecond)
	if got := hook.seen("/cf"); len(got) != 0 {
		t.Fatalf("receiver saw %+v", got)
	}
}

func TestWindowSendsCheckFailedAtOnceForAnErrorThatIsNotRepeated(t *testing.T) {
	reg, rcv := newRetryRegistry(t), newReceiver(t)
	h, clock := retryHarness(t, reg, &sequentialDeployer{}, withNotify(rcv))
	addWebhook(t, h, "cf", rcv.url("/cf"), "check-failed")
	reg.mu.Lock()
	reg.status, reg.only = http.StatusUnauthorized, "demo/app"
	reg.mu.Unlock()
	startWindow(t, h, clock)
	awaitWindowDone(t, h)
	rcv.await(t, "/cf", 1)
	if got := rcv.seen("/cf"); len(got) != 1 || got[0].Stack != "demo-stack" || !strings.Contains(string(got[0].Body), "credential") {
		t.Fatalf("receiver saw %+v", got)
	}
}

func TestWindowSendsCheckFailedForTheStacksTheCheckTimeoutCutOffAtTheEnd(t *testing.T) {
	rcv, reg := newReceiver(t), newRetryRegistry(t)
	h, clock := retryHarness(t, reg, &sequentialDeployer{}, withNotify(rcv))
	addWebhook(t, h, "cf", rcv.url("/cf"), "check-failed")
	t.Cleanup(service.SetWindowCheckTimeout(time.Nanosecond))
	startWindow(t, h, clock)

	awaitRetries(t, clock)
	awaitWindowDone(t, h)
	rcv.await(t, "/cf", 2)
	time.Sleep(200 * time.Millisecond)
	got := rcv.seen("/cf")
	if len(got) != 2 {
		t.Fatalf("receiver saw %+v", got)
	}
	for _, n := range got {
		if n.Event != "check-failed" || !strings.Contains(string(n.Body), "DEMO_APP_VERSION: the registry did not answer in time") {
			t.Fatalf("notice = %+v, body %s", n, n.Body)
		}
	}
}
