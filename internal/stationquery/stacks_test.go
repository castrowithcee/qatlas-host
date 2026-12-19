package stationquery

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// queryStacks queries a host that answers the question for its stacks with answer and every other as a host of the role read.
func queryStacks(t *testing.T, answer string) Result {
	t.Helper()
	base := byQuestion(statusOK, usageOK)
	r := newFixture(t, func(q string) string {
		if q == "stacks" {
			return answer
		}
		return base(q)
	}).query()
	// Whatever the host answers to this question, it is reachable and its other readings stand.
	if r.State != StateReachable || !r.Version.Available || !r.Usage.Available || !r.Alerts.Available || !r.LastBackup.Available || !r.OpenUpdates.Available {
		t.Fatalf("%.80q: result = %+v", answer, r)
	}
	return r
}

func TestQueryReadsTheStacksOfEveryEngine(t *testing.T) {
	r := queryStacks(t, resultAnswer(`{"stacks":[{"name":"web","engine":"system","state":"failing","last_result":"failed","last_run":"2026-01-01T10:00:00+01:00",`+
		`"versions":[{"variable":"APP_VERSION","version":"1.2.3","update":"1.2.4"}]},{"name":"web","engine":"rootless:alice","state":"running"}],"unanswered":true}`))
	s := r.Stacks
	if !s.Available || !s.Value.Unanswered || len(s.Value.Stacks) != 2 || s.Value.Failing() != 1 {
		t.Fatalf("stacks = %+v", s)
	}
	if a, b := s.Value.Stacks[0], s.Value.Stacks[1]; a.Engine != "rootless:alice" || b.Engine != "system" || b.LastRun == nil || b.LastRun.Location() != time.UTC ||
		b.Versions[0].Update != "1.2.4" {
		t.Fatalf("stacks = %+v", s.Value.Stacks)
	}
}

// A host of an earlier release does not know the question: its stacks are unavailable and the host stays reachable.
func TestAnOlderHostIsReachableWithoutStacks(t *testing.T) {
	if s := queryStacks(t, refused).Stacks; s.Available {
		t.Fatalf("stacks = %+v", s)
	}
}

func TestAManipulatedAnswerAboutTheStacksLeavesOnlyBadEntriesOrThatReadingOut(t *testing.T) {
	var many []string
	for i := range control.MaxStationStacks + 5 {
		many = append(many, `{"name":"s`+strings.Repeat("a", i%3)+string(rune('a'+i%26))+strings.Repeat("b", i/26)+`","engine":"system","state":"running"}`)
	}
	for name, answer := range map[string]string{
		"no json":   "nonsense\n",
		"wrong":     resultAnswer(`{"stacks":"web"}`),
		"two lines": resultAnswer(`{"stacks":[]}`) + resultAnswer(`{"stacks":[]}`),
	} {
		if s := queryStacks(t, answer).Stacks; s.Available {
			t.Errorf("%s: %+v", name, s)
		}
	}
	entries := `{"name":"ok","engine":"system","state":"running"},` +
		`{"name":"ok","engine":"system","state":"failing"},` + // twice: the first stays
		`{"name":"x","engine":"rootless:","state":"running"},{"name":"y","engine":"alice","state":"running"},{"name":"z","engine":"/srv/x","state":"running"},` +
		`{"name":"../w","engine":"system","state":"running"},{"name":"v","engine":"system","state":"on fire"},` +
		`{"name":"r","engine":"rootless:bob","state":"paused","last_run":"1970-01-01T00:00:00Z","last_result":"x\u001b[31m"}`
	got := queryStacks(t, resultAnswer(`{"stacks":[`+entries+`]}`)).Stacks.Value.Stacks
	if len(got) != 2 || got[0].Name != "ok" || got[0].State != control.StationStackRunning || got[1].Name != "r" || got[1].LastRun != nil || got[1].LastResult != "" {
		t.Fatalf("stacks = %+v", got)
	}
	r := queryStacks(t, resultAnswer(`{"stacks":[`+strings.Join(many, ",")+`]}`)).Stacks.Value
	if len(r.Stacks) > control.MaxStationStacks || (len(r.Stacks) == control.MaxStationStacks && !r.More) {
		t.Fatalf("%d stacks, more %v", len(r.Stacks), r.More)
	}
}

// The host waits for its deploy services, so the question comes last: when the answer is late, every other reading stands.
func TestASlowAnswerAboutTheStacksLeavesTheHostReachable(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	base := byQuestion(statusOK, usageOK)
	f := newFixture(t, func(q string) string {
		if q == "stacks" {
			<-release
		}
		return base(q)
	})
	ctx, cancel := context.WithDeadline(context.Background(), testwait.Deadline(2*time.Second))
	defer cancel()
	r := Query(ctx, f.pairing, f.signer)
	if r.State != StateReachable || !r.Version.Available || !r.OpenUpdates.Available || r.Stacks.Available {
		t.Fatalf("result = %+v", r)
	}
}
