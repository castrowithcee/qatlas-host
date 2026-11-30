package engine

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

const httpSettings = "version: 1\ncheck:\n  http:\n    url: http://web.example.invalid/health\n"

func TestReadinessInFormat3IsReadWithAndWithoutItAndBadValuesAreRefused(t *testing.T) {
	at := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	with := `{"schema":3,"stacks":{"web":{"deployed":"` + commit(1) + `","readiness":{"ready":false,"checked":"2026-05-04T03:02:01Z","since":"2026-05-04T03:00:00Z"}}}}`
	s, err := decodeState([]byte(with))
	if err != nil || validateState(s) != nil {
		t.Fatalf("with readiness: %v", err)
	}
	rd := s.Stacks["web"].Readiness
	if rd == nil || rd.Ready || !rd.Checked.Equal(at) || !rd.Since.Equal(at.Add(-2*time.Minute-time.Second)) {
		t.Fatalf("readiness = %+v", rd)
	}
	if c := s.clone(); c.Stacks["web"].Readiness == rd {
		t.Fatal("clone shares the readiness")
	}
	for _, old := range []int{2, 3} {
		raw := fmt.Sprintf(`{"schema":%d,"stacks":{"web":{"deployed":"%s"}}}`, old, commit(1))
		o, err := decodeState([]byte(raw))
		if err != nil || validateState(o) != nil || o.Stacks["web"].Readiness != nil {
			t.Fatalf("format %d without readiness: %v", old, err)
		}
		if b, _ := encodeState(o); bytes.Contains(b, []byte("readiness")) {
			t.Fatalf("an empty readiness is written: %s", b)
		}
	}
	for name, rd := range map[string]*Readiness{
		"no check time":        {Since: at},
		"no since":             {Checked: at},
		"since after checking": {Checked: at, Since: at.Add(time.Second)},
	} {
		if validateState(State{Schema: stateSchema, Stacks: map[string]StackState{"web": {Readiness: rd}}}) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestRunsSetTheReadinessOfAStackWithAnHTTPCheckOnly(t *testing.T) {
	r := newRig(t, "web", "db")
	writeSettings(t, r.wc, "web", httpSettings)
	r.deployAll()
	now := r.clock.Now().UTC()
	if rd := r.stack("web").Readiness; rd == nil || !rd.Ready || !rd.Checked.Equal(now) || !rd.Since.Equal(now) {
		t.Fatalf("after a successful run: %+v", rd)
	}
	if rd := r.stack("db").Readiness; rd != nil {
		t.Fatalf("a stack without an HTTP check has a readiness: %+v", rd)
	}
	r.copy.set(func(f *fakeCopy) {
		f.remote = commit(2)
		f.folders[[2]string{commit(1), commit(2)}] = []string{"web"}
	})
	r.dep.fail("check", errRed)
	r.clock.Advance(time.Minute)
	r.poll()
	st := r.stack("web")
	if rd := st.Readiness; st.LastRun.Result != ResultNotReady || rd == nil || rd.Ready || !rd.Since.Equal(now.Add(time.Minute)) {
		t.Fatalf("after a not-ready run: %+v / %+v", st.LastRun, rd)
	}
}

func TestRecordReadinessKeepsWhatALaterRunFound(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	run := r.stack("web").LastRun.ID
	now := r.clock.Now()
	rd := &Readiness{Checked: now, Since: now}
	if stored, err := r.eng.RecordReadiness("web", run, rd); err != nil || !stored {
		t.Fatalf("stored %v, %v", stored, err)
	}
	if got := r.stack("web").Readiness; got == nil || got.Ready {
		t.Fatalf("readiness = %+v", got)
	}
	if stored, err := r.eng.RecordReadiness("web", "20260102T030405Z-0a1b2c3d", nil); err != nil || stored || r.stack("web").Readiness == nil {
		t.Fatalf("a reading of another run was stored: %v, %v", stored, err)
	}
	if stored, err := r.eng.RecordReadiness("ghost", "", rd); err != nil || stored {
		t.Fatalf("ghost: %v, %v", stored, err)
	}
	if _, ok, _ := r.eng.Stack("ghost"); ok {
		t.Fatal("the monitor created a stack")
	}
	if _, err := r.eng.RecordReadiness("web", run, &Readiness{Checked: now}); err == nil {
		t.Fatal("an invalid readiness was accepted")
	}
	if stored, err := r.eng.RecordReadiness("web", run, nil); err != nil || !stored || r.stack("web").Readiness != nil {
		t.Fatalf("clear: %v, %v", stored, err)
	}
}

func TestRollbackUpdateNotReadyAtTheEndHasItsOwnReasonAndCause(t *testing.T) {
	r := updateRig(t)
	writeSettings(t, r.wc, "web", httpSettings)
	events := r.withEvents()
	r.dep.fail("check", errRed)
	r.update(step("1.0.0", "1.1.0"))
	r.resetSteps()
	r.clock.Advance(time.Hour)
	info, err := r.eng.RollbackUpdate(context.Background(), "web", commit(2001), Failure{Kind: FailureNotReady, Since: r.clock.Now()})
	r.eng.Wait()
	if err != nil {
		t.Fatal(err)
	}
	wantSteps(t, r, "has "+backupID, "stop", "restore "+backupID, "up", "check")
	const reason = "the stack was not ready at the end of the observation time of update run"
	st := r.stack("web")
	if st.LastRun.ID != info.ID || st.LastRun.Result != ResultRolledBack || !strings.Contains(st.LastRun.Error, reason) ||
		strings.Contains(st.LastRun.Error, "failed within") || st.Readiness == nil || !st.Readiness.Ready {
		t.Fatalf("web = %+v / %+v", st.LastRun, st.Readiness)
	}
	if rv := r.copy.reverts; len(rv) != 1 || !strings.Contains(rv[0].Reason, reason) {
		t.Fatalf("reverts = %+v", rv)
	}
	if ev := events(); ev[len(ev)-1].Cause != CauseNotReady || ev[len(ev)-1].Kind != ResultRolledBack {
		t.Fatalf("events = %+v", ev)
	}
}
