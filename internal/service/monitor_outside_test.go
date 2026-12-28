package service

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// outsideRig is a monitor rig whose stack web runs the containers 1 (app) and 2 (db) with an open event stream.
func outsideRig(t *testing.T) *monRig {
	t.Helper()
	r := newMonRig(t)
	r.eng.now = func() time.Time { return r.clock.now }
	r.eng.work = map[string][]engine.Span{}
	r.mon.events.streamOpened(r.clock.now)
	r.dock.list = []docker.Container{ctr("1", "app"), ctr("2", "db")}
	for range 10 {
		r.poll(30 * time.Second)
	}
	if got := r.eng.states["web"].Services; !slices.Equal(got, []string{"app", "db"}) {
		t.Fatalf("baseline = %v", got)
	}
	return r
}

// events sends the actions of the container at the time of the clock.
func (r *monRig) send(id string, actions ...string) {
	for _, a := range actions {
		r.mon.events.take(webEvent(id, a, r.clock.now), r.clock.now)
	}
}

// end lets the container exit with the status of a process ended by a signal; the monitor hears of it by the actions.
func (r *monRig) end(id string, actions ...string) {
	for i := range r.dock.list {
		if r.dock.list[i].ID == id {
			r.dock.list[i].State, r.dock.list[i].Status = "exited", "Exited (143) 1 second ago"
		}
	}
	r.send(id, actions...)
}

func (r *monRig) start(id string) {
	for i := range r.dock.list {
		if r.dock.list[i].ID == id {
			r.dock.list[i].State, r.dock.list[i].Status = "running", "Up 1 second"
		}
	}
	r.send(id, "start")
}

// remove lets the container go, as 'docker compose down' does after the stop.
func (r *monRig) remove(id string, actions ...string) {
	r.dock.list = slices.DeleteFunc(slices.Clone(r.dock.list), func(c docker.Container) bool { return c.ID == id })
	r.send(id, actions...)
}

func (r *monRig) mark() *engine.OutsideStop { return r.eng.states["web"].Outside }

// settle reads a moment after the events, as they wake the monitor, and then until every stop is settled.
func (r *monRig) settle() {
	r.t.Helper()
	r.poll(eventSettle)
	r.poll(30 * time.Second)
}

func (r *monRig) notices() (out []MonitorEvent) {
	for _, ev := range r.events {
		if ev.Outside != nil {
			out = append(out, ev)
		}
	}
	return out
}

// wantStopped checks that the services are marked, whole or not, that n notices went out and that qhost did nothing.
func (r *monRig) wantStopped(whole bool, n int, services ...string) {
	r.t.Helper()
	o := r.mark()
	if o == nil || o.Whole != whole {
		r.t.Fatalf("mark = %+v, want whole %v", o, whole)
	}
	var got []string
	for _, c := range o.Containers {
		got = append(got, c.Service)
	}
	slices.Sort(got)
	if !slices.Equal(got, services) || len(r.notices()) != n {
		r.t.Fatalf("marked %v with %d notices, want %v with %d: %+v", got, len(r.notices()), services, n, r.events)
	}
	r.wantNoRepair()
}

func (r *monRig) wantNoRepair() {
	r.t.Helper()
	if len(r.eng.repairs) != 0 || len(r.dock.restarted) != 0 || r.eng.stackRestarts != 0 || len(r.eng.rollbacks) != 0 {
		r.t.Fatalf("repairs %+v, containers %v, stack %d, rollbacks %v", r.eng.repairs, r.dock.restarted, r.eng.stackRestarts, r.eng.rollbacks)
	}
}

func (r *monRig) wantUnmarked() {
	r.t.Helper()
	if r.mark() != nil || len(r.notices()) != 0 {
		r.t.Fatalf("mark %+v, notices %+v", r.mark(), r.notices())
	}
}

func TestMonitorACrashIsRepairedAndNoStopOutside(t *testing.T) {
	for name, actions := range map[string][]string{
		"exit": {"die"},
		"oom":  {"oom", "die"},
		// A signal alone does not say that the container was to stop.
		"signal": {"kill", "die"},
	} {
		t.Run(name, func(t *testing.T) {
			r := outsideRig(t)
			r.end("1", actions...)
			r.poll(eventSettle)
			r.wantEvents(1, 0)
			for range 60 {
				r.poll(30 * time.Second)
			}
			r.wantUnmarked()
			if len(r.eng.repairs) != engine.MaxRepairAttempts || !slices.Equal(r.dock.restarted, []string{"1"}) || r.eng.stackRestarts != 2 || r.halts() != 1 {
				t.Fatalf("repairs %d, containers %v, stack %d, halts %d", len(r.eng.repairs), r.dock.restarted, r.eng.stackRestarts, r.halts())
			}
		})
	}
}

func TestMonitorAStackStoppedOutsideStaysOffWithOneNotice(t *testing.T) {
	// Docker does not promise an order of die and stop.
	for name, order := range map[string][]string{"stop last": {"kill", "die", "stop"}, "die last": {"kill", "stop", "die"},
		"in a restart loop": {"die", "start", "die", "stop"}} {
		t.Run(name, func(t *testing.T) {
			r := outsideRig(t)
			r.end("1", order...)
			r.end("2", order...)
			at := r.clock.now
			r.poll(eventSettle)
			r.wantUnmarked() // it may be a restart
			for range 120 {
				r.poll(30 * time.Second)
			}
			r.wantStopped(true, 1, "app", "db")
			r.wantEvents(0, 0)
			ev := r.notices()[0]
			if !ev.Since.Equal(at) || !ev.Outside.Whole || len(ev.Stopped) != 2 || ev.Kind != engine.StoppedOutside || !r.mark().Since.Equal(at) {
				t.Fatalf("notice = %+v", ev)
			}
			if c := r.mark().Containers[0]; c.ID == "" || c.Name != "web-"+c.Service+"-1" || c.Removed {
				t.Fatalf("container = %+v", c)
			}
			// neither a restart of the service nor the first event sent again makes a second notice
			r.restart()
			r.mon.events.streamOpened(r.clock.now)
			r.end("1", "kill", "stop", "die")
			r.settle()
			r.settle()
			r.wantStopped(true, 1, "app", "db")
		})
	}
}

func TestMonitorAStackTakenDownOutsideStaysOffWithOneNotice(t *testing.T) {
	r := outsideRig(t)
	// app stops at once; db takes longer than the grace to stop, and both are removed together at the end
	r.end("1", "kill", "stop", "die")
	r.send("2", "kill")
	for range 3 {
		r.poll(30 * time.Second)
		r.wantUnmarked()
	}
	r.end("2", "stop", "die")
	r.remove("1", "destroy")
	r.poll(eventSettle)
	r.remove("2", "destroy")
	r.settle()
	for range 60 {
		r.poll(30 * time.Second)
	}
	r.wantStopped(true, 1, "app", "db")
	r.wantEvents(0, 0)
	for _, c := range r.mark().Containers {
		if !c.Removed || c.Name == "" || c.ID == "" {
			t.Fatalf("container = %+v", c)
		}
	}
}

func TestMonitorTakesARemovalNoEventToldOfForWanted(t *testing.T) {
	for name, left := range map[string][]docker.Container{"all": nil, "one": {ctr("1", "app")}} {
		t.Run(name, func(t *testing.T) {
			r := outsideRig(t)
			// qhost did not run meanwhile
			r.dock.list = left
			r.restart()
			r.poll(30 * time.Second)
			r.wantUnmarked()
			for range 60 {
				r.poll(30 * time.Second)
			}
			r.wantEvents(0, 0)
			if len(left) == 0 {
				r.wantStopped(true, 1, "app", "db")
				return
			}
			r.wantStopped(false, 1, "db")
			if ev := r.notices()[0]; ev.Container != "db" {
				t.Fatalf("notice = %+v", ev)
			}
		})
	}
}

func TestMonitorAnExitNoEventToldOfIsRepaired(t *testing.T) {
	r := outsideRig(t)
	r.restart()
	r.end("1")
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
	r.poll(time.Minute)
	r.wantUnmarked()
	if !slices.Equal(r.dock.restarted, []string{"1"}) {
		t.Fatalf("restarted %v", r.dock.restarted)
	}
}

func TestMonitorWatchesTheRestOfAStackStoppedInPart(t *testing.T) {
	r := outsideRig(t)
	r.end("2", "kill", "stop", "die")
	r.settle()
	r.wantStopped(false, 1, "db")
	r.wantEvents(0, 0)

	// app crashes: every attempt restarts it alone, so db stays as it is
	r.end("1", "die")
	for range 60 {
		r.poll(30 * time.Second)
	}
	r.wantEvents(1, 0)
	if !slices.Equal(r.dock.restarted, []string{"1", "1", "1"}) || r.eng.stackRestarts != 0 || r.halts() != 1 {
		t.Fatalf("containers %v, stack %d, halts %d", r.dock.restarted, r.eng.stackRestarts, r.halts())
	}
	if o := r.mark(); o == nil || o.Whole || len(o.Containers) != 1 {
		t.Fatalf("mark = %+v", o)
	}
}

func TestMonitorASecondStopOutsideIsASecondNotice(t *testing.T) {
	r := outsideRig(t)
	r.end("2", "kill", "stop", "die")
	r.settle()
	r.wantStopped(false, 1, "db")
	r.poll(time.Hour)
	r.end("1", "kill", "stop", "die")
	r.settle()
	r.wantStopped(true, 2, "app", "db")
	if ev := r.notices()[1]; len(ev.Stopped) != 1 || ev.Container != "web-app-1" || !ev.Outside.Whole {
		t.Fatalf("notice = %+v", ev)
	}
}

// stoppedRig is outsideRig after a 'docker compose stop' outside qhost.
func stoppedRig(t *testing.T) *monRig {
	t.Helper()
	r := outsideRig(t)
	r.end("1", "kill", "stop", "die")
	r.end("2", "kill", "stop", "die")
	r.settle()
	r.wantStopped(true, 1, "app", "db")
	return r
}

func TestMonitorAStartOutsideEndsTheMark(t *testing.T) {
	t.Run("both, and a later crash is a failure", func(t *testing.T) {
		r := stoppedRig(t)
		r.start("1")
		r.start("2")
		r.poll(eventSettle)
		if r.mark() != nil {
			t.Fatalf("mark = %+v", r.mark())
		}
		r.end("1", "die")
		r.poll(30 * time.Second)
		r.wantEvents(1, 0)
		r.poll(time.Minute)
		if !slices.Equal(r.dock.restarted, []string{"1"}) {
			t.Fatalf("restarted %v", r.dock.restarted)
		}
	})
	t.Run("one", func(t *testing.T) {
		r := stoppedRig(t)
		r.start("1")
		r.poll(eventSettle)
		r.wantStopped(false, 1, "db")
	})
	t.Run("one that crashed before the reading", func(t *testing.T) {
		r := stoppedRig(t)
		r.poll(time.Minute)
		r.start("1")
		r.start("2")
		r.end("1", "die")
		r.poll(eventSettle)
		if r.mark() != nil {
			t.Fatalf("mark = %+v", r.mark())
		}
		r.wantEvents(1, 0)
	})
}

func TestMonitorNewContainersAfterADownEndTheMark(t *testing.T) {
	r := stoppedRig(t)
	r.remove("1", "destroy")
	r.remove("2", "destroy")
	r.settle()
	r.wantStopped(true, 1, "app", "db")
	r.dock.list = []docker.Container{ctr("3", "app"), ctr("4", "db")}
	r.send("3", "start")
	r.send("4", "start")
	r.poll(eventSettle)
	if r.mark() != nil {
		t.Fatalf("mark = %+v", r.mark())
	}
	r.poll(30 * time.Second)
	r.end("3", "die")
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
}

func TestMonitorARestartOrANewContainerIsNoStop(t *testing.T) {
	r := outsideRig(t)
	r.end("1", "kill", "die", "stop")
	r.poll(eventSettle)
	r.start("1")
	r.settle()

	r.end("1", "kill", "stop", "die")
	r.remove("1", "destroy")
	r.poll(eventSettle)
	r.dock.list = append(r.dock.list, ctr("3", "app"))
	r.send("3", "start")
	r.settle()
	r.settle()
	r.wantUnmarked()
	r.wantEvents(0, 0)

	// the stop that came to nothing does not hide a later crash
	r.end("3", "die")
	r.poll(30 * time.Second)
	r.wantEvents(1, 0)
}

// work lets qhost hold the slot of web from a second ago until d from now.
func (r *monRig) work(d time.Duration) {
	r.eng.work["web"] = []engine.Span{{Start: r.clock.now.Add(-time.Second), End: r.clock.now.Add(d)}}
}

func TestMonitorWhatQhostStopsIsNeverStoppedOutside(t *testing.T) {
	t.Run("events that arrive after the work", func(t *testing.T) {
		r := outsideRig(t)
		r.work(time.Second)
		at := r.clock.now
		r.clock.now = at.Add(20 * time.Second)
		r.end("1")
		for _, a := range []string{"kill", "stop", "die"} {
			r.mon.events.take(webEvent("1", a, at), r.clock.now)
		}
		r.settle()
		r.settle()
		r.wantUnmarked()
		r.wantEvents(1, 0) // it did not come back, as before
	})
	t.Run("a stop that ends after the work was cut off", func(t *testing.T) {
		r := outsideRig(t)
		r.work(time.Second)
		r.send("1", "kill")
		r.poll(time.Minute)
		r.end("1", "stop", "die")
		r.settle()
		r.settle()
		r.wantUnmarked()
		r.wantEvents(1, 0)
	})
	t.Run("a stop from before a restart of the service", func(t *testing.T) {
		r := outsideRig(t)
		r.restart()
		r.mon.events.streamOpened(r.clock.now)
		r.end("1", "stop", "die")
		r.settle()
		r.wantUnmarked()
		r.wantEvents(1, 0)
	})
}

func TestMonitorNoRunOrStopThroughQhostIsAStopOutside(t *testing.T) {
	t.Run("a run that recreates and drops a service", func(t *testing.T) {
		r := outsideRig(t)
		r.eng.active["web"] = "20260504T030000Z-deadbeef"
		r.eng.work["web"] = []engine.Span{{Start: r.clock.now}}
		r.end("1", "kill", "stop", "die")
		r.remove("1", "destroy")
		r.end("2", "kill", "stop", "die")
		r.remove("2", "destroy")
		r.poll(eventSettle)
		r.dock.list = []docker.Container{ctr("3", "app")}
		r.send("3", "start")
		delete(r.eng.active, "web")
		r.eng.work["web"][0].End = r.clock.now
		for range 10 {
			r.poll(30 * time.Second)
		}
		r.wantUnmarked()
		r.wantEvents(0, 0)
	})
	t.Run("a stop through qhost", func(t *testing.T) {
		r := outsideRig(t)
		r.work(time.Second)
		r.end("1", "kill", "stop", "die")
		r.stopMark("1")
		r.settle()
		r.settle()
		r.wantUnmarked()
		r.wantEvents(0, 0)
	})
}

func TestMonitorAStopRightAfterARunIsAStopOutside(t *testing.T) {
	r := outsideRig(t)
	r.work(time.Second)
	st := r.eng.states["web"]
	st.Services = nil // no reading found the stack running since the run
	r.eng.states["web"] = st
	r.clock.now = r.clock.now.Add(1500 * time.Millisecond)
	r.end("1", "kill", "stop", "die")
	r.remove("1", "destroy")
	r.end("2", "kill", "stop", "die")
	r.remove("2", "destroy")
	r.settle()
	r.settle()
	r.wantStopped(true, 1, "app", "db")
	r.wantEvents(0, 0)
}

func TestMonitorTheEndOfDockerIsNoStopOutside(t *testing.T) {
	r := outsideRig(t)
	r.end("1", "kill", "stop", "die")
	r.end("2", "kill", "stop", "die")
	// Docker ends slowly: it answers nobody, but its event stream is still open
	r.dock.err = errors.New("connection refused")
	r.settle()
	r.settle()
	r.mon.events.streamLost(r.clock.now)
	r.poll(eventSettle)

	// it is back with a fresh event stream; app has a restart policy, db has none
	r.dock.err = nil
	r.poll(eventSettle)
	r.wantUnmarked()
	r.mon.events.streamOpened(r.clock.now)
	r.start("1")
	r.settle()
	r.settle()
	r.wantUnmarked()
	r.wantEvents(1, 0)
	if ev := r.events[0]; ev.Container != "web-db-1" || ev.Kind != engine.FailureExited {
		t.Fatalf("event = %+v", ev)
	}
}

func TestMonitorALostStreamSettlesNoStop(t *testing.T) {
	r := outsideRig(t)
	begin := r.clock.now
	r.end("1", "kill", "stop", "die")
	r.clock.now = begin.Add(5 * time.Second)
	r.mon.events.streamLost(r.clock.now)
	r.poll(30 * time.Second)
	r.wantUnmarked()
	r.wantEvents(0, 0) // it may be either

	// the same Docker sends the events again from the begin of the open stop on
	if got := r.mon.events.resumeFrom(r.clock.now); !got.Equal(begin) {
		t.Fatalf("resume from %v, want %v", got, begin)
	}
	r.mon.events.streamOpened(r.clock.now)
	for _, a := range []string{"kill", "stop", "die"} {
		r.mon.events.take(webEvent("1", a, begin), r.clock.now)
	}
	r.poll(eventSettle)
	r.wantStopped(false, 1, "app")

	// without a new stream an exit is a failure again, and a removal still is not
	z := outsideRig(t)
	z.end("1", "kill", "stop", "die")
	z.mon.events.streamLost(z.clock.now)
	z.poll(eventRetryMax + time.Second)
	z.wantUnmarked()
	z.wantEvents(1, 0)
	z.remove("2")
	z.poll(30 * time.Second)
	z.poll(30 * time.Second)
	if o := z.mark(); o == nil || o.Whole || len(o.Containers) != 1 || o.Containers[0].Service != "db" {
		t.Fatalf("mark = %+v", o)
	}
}

func TestMonitorAStopOutsideInTheObservationTimeRollsNothingBack(t *testing.T) {
	r := newReadyRig(t)
	r.mon.events.streamOpened(r.clock.now.Add(-time.Hour))
	until := r.notReadyUpdate()
	r.green.Store(true)
	r.poll(30 * time.Second)
	r.poll(30 * time.Second)
	r.events = nil

	// db is stopped; the application then answers no longer and crashes
	r.end("2", "kill", "stop", "die")
	r.green.Store(false)
	r.settle()
	r.wantStopped(false, 1, "db")
	r.wantEvents(0, 0)
	r.end("1", "die")
	r.poll(30 * time.Second)
	r.pollUntil(until.Add(10 * time.Minute))
	if len(r.eng.rollbacks) != 0 || r.eng.stackRestarts != 0 {
		t.Fatalf("rollbacks %v, stack restarts %d", r.eng.rollbacks, r.eng.stackRestarts)
	}
	for _, ev := range r.events {
		if ev.Kind == engine.FailureNotReady {
			t.Fatalf("reported not ready: %+v", ev)
		}
	}
}

func TestMonitorAWholeStopInTheObservationTimeRollsNothingBack(t *testing.T) {
	r := newReadyRig(t)
	r.mon.events.streamOpened(r.clock.now.Add(-time.Hour))
	until := r.notReadyUpdate()
	r.green.Store(true)
	r.poll(30 * time.Second)
	r.events = nil
	r.end("1", "kill", "stop", "die")
	r.end("2", "kill", "stop", "die")
	r.green.Store(false)
	r.settle()
	probes := r.probes.Load()
	r.pollUntil(until.Add(10 * time.Minute))
	r.wantStopped(true, 1, "app", "db")
	r.wantEvents(0, 0)
	if r.probes.Load() != probes {
		t.Fatal("a stack that is stopped as a whole is still asked whether it is ready")
	}
}

func TestMonitorAStopOutsideEndsAnOpenFailureWithoutAWord(t *testing.T) {
	r := outsideRig(t)
	r.end("1", "die")
	r.poll(eventSettle)
	r.wantEvents(1, 0)
	// the crashed container is removed, the rest stopped
	r.remove("1", "destroy")
	r.end("2", "kill", "stop", "die")
	for range 60 {
		r.poll(30 * time.Second)
	}
	r.wantEvents(1, 0)
	r.wantStopped(true, 1, "app", "db")
	if st := r.eng.states["web"]; st.Failure != nil || st.Repair != nil && !st.Repair.Next.IsZero() {
		t.Fatalf("failure %+v, repair %+v", st.Failure, st.Repair)
	}

	// the same for one container, while the rest runs
	z := outsideRig(t)
	z.end("1", "die")
	z.poll(eventSettle)
	z.remove("1", "destroy")
	z.settle()
	z.settle()
	z.settle()
	z.wantEvents(1, 0)
	z.wantStopped(false, 1, "app")
	if z.eng.states["web"].Failure != nil {
		t.Fatal("the failure is still open")
	}
}

func TestMonitorAMissingServiceOfAnEarlierReleaseIsNotRepaired(t *testing.T) {
	r := newMonRig(t)
	st := r.eng.states["web"]
	since := r.clock.now.Add(-10 * time.Minute)
	st.Services, st.Failure = []string{"app", "db"}, &engine.Failure{Kind: engine.FailureMissing, Container: "db", Since: since}
	st.Repair = &engine.Repair{Attempts: 1, Last: since.Add(time.Minute), Next: since.Add(6 * time.Minute)}
	r.eng.states["web"] = st
	r.dock.list = []docker.Container{ctr("1", "app")}
	for range 60 {
		r.poll(30 * time.Second)
	}
	r.wantStopped(false, 1, "db")
	r.wantEvents(0, 0)
	if got := r.eng.states["web"]; got.Failure != nil {
		t.Fatalf("failure = %+v", got.Failure)
	}
}

func TestMonitorCleaningUpAFinishedOrOneOffContainerIsNoStop(t *testing.T) {
	r := outsideRig(t)
	job := ctr("5", "job")
	job.State, job.Status = "exited", "Exited (0) 1 hour ago"
	once := ctr("6", "shell")
	once.Labels["com.docker.compose.oneoff"] = "True"
	r.dock.list = append(r.dock.list, job, once)
	r.poll(30 * time.Second)
	if got := r.eng.states["web"].Services; !slices.Equal(got, []string{"app", "db"}) {
		t.Fatalf("baseline = %v", got)
	}
	r.remove("5", "destroy")
	r.remove("6", "kill", "die", "destroy")
	for range 4 {
		r.poll(30 * time.Second)
	}
	r.wantUnmarked()
	r.wantEvents(0, 0)
}

func TestMonitorKnowsAStopOutsideOfAPausedStack(t *testing.T) {
	r := outsideRig(t)
	st := r.eng.states["web"]
	st.OperatorPause = &engine.Hold{Since: r.clock.now}
	r.eng.states["web"] = st
	r.end("1", "kill", "stop", "die")
	r.settle()
	r.wantStopped(false, 1, "app")
	// the pause ends: the container stays off
	st = r.eng.states["web"]
	st.OperatorPause = nil
	r.eng.states["web"] = st
	for range 20 {
		r.poll(30 * time.Second)
	}
	r.wantStopped(false, 1, "app")
	r.wantEvents(0, 0)
}

func TestMonitorAMarkThatIsNotStoredIsReportedOnceItIs(t *testing.T) {
	r := outsideRig(t)
	r.end("1", "kill", "stop", "die")
	r.end("2", "kill", "stop", "die")
	r.poll(eventSettle)
	r.eng.err = errors.New("disk full")
	r.poll(30 * time.Second)
	r.poll(30 * time.Second)
	r.wantUnmarked()
	r.eng.err = nil
	r.poll(30 * time.Second)
	r.wantStopped(true, 1, "app", "db")
	r.wantEvents(0, 0)
}

func TestMonitorTakesOnlyTheFixedWordsOfOwnStacksForAStop(t *testing.T) {
	r := outsideRig(t)
	now := r.clock.now
	foreign := webEvent("1", "stop", now)
	foreign.Attributes = map[string]string{projectLabel: "other"}
	for _, ev := range []docker.Event{foreign, webEvent("1", "stop: now", now), webEvent("1", "stopped", now), webEvent("", "stop", now)} {
		if r.mon.events.take(ev, now) {
			t.Errorf("%q called for a reading", ev.Action)
		}
	}
	if r.mon.events.take(webEvent("1", "kill", now), now) {
		t.Error("a signal alone called for a reading")
	}
	if r.mon.events.has("1") != true || len(r.mon.events.stops) != 1 || r.mon.events.stops["1"].ended {
		t.Fatalf("stops = %+v", r.mon.events.stops)
	}
}

func TestStopOutsideThroughTheEventStream(t *testing.T) {
	first, second := newEvStream(), newEvStream()
	dock := &evDocker{monDocker: &monDocker{list: []docker.Container{ctr("1", "app"), ctr("2", "db")}}, streams: []*evStream{first, second}}
	r := startEvRig(t, dock)
	r.waitFor("the stream", func() bool { _, opens := dock.counts(); return opens == 1 })
	r.waitTick(1)
	r.clock.fire(defaultMonitorInterval)
	r.waitTick(2)
	begin := r.clock.Now()
	dock.mu.Lock()
	dock.list = []docker.Container{ctr("2", "db")}
	dock.mu.Unlock()
	stop := func(s *evStream) {
		for _, a := range []string{"kill", "stop", "die", "destroy"} {
			r.send(s, webEvent("1", a, begin))
		}
		// one it ignores to know all were taken: a late one would call for another reading
		r.send(s, webEvent("1", "exec_start: sh", begin))
	}
	stop(first)
	r.waitFor("the settle wait", func() bool { return r.clock.count(eventSettle) == 1 })
	r.clock.fire(eventSettle)
	r.waitTick(3)
	r.clock.fire(2 * time.Second)
	first.end <- errors.New("interrupted")
	r.waitFor("the retry wait", func() bool { return r.clock.count(eventRetryMin) == 1 })
	r.clock.fire(eventRetryMin)
	r.waitFor("the second open", func() bool { _, opens := dock.counts(); return opens == 2 })
	dock.mu.Lock()
	since := dock.opens[1].Since
	dock.mu.Unlock()
	if !since.Equal(begin) {
		t.Fatalf("since = %v, want %v", since, begin)
	}
	stop(second)
	r.waitFor("the settle wait", func() bool { return r.clock.count(eventSettle) == 2 })
	r.clock.fire(eventSettle)
	r.waitTick(4)
	r.clock.fire(defaultMonitorInterval)
	r.waitTick(5)
	r.stop()
	if evs := r.got(); len(evs) != 1 || evs[0].Outside == nil || evs[0].Outside.Whole || evs[0].Container != "web-app-1" {
		t.Fatalf("events = %+v", evs)
	}
}

func TestMonitorRepairLeavesAContainerStoppedThroughQhostOff(t *testing.T) {
	r := outsideRig(t)
	r.stopMark("2")
	r.end("2", "die")
	r.end("1", "die")
	for range 60 {
		r.poll(30 * time.Second)
	}
	if len(r.eng.repairs) != engine.MaxRepairAttempts || r.eng.stackRestarts != 0 ||
		!slices.Equal(r.dock.restarted, []string{"1", "1", "1"}) {
		t.Fatalf("repairs %d, containers %v, stack %d", len(r.eng.repairs), r.dock.restarted, r.eng.stackRestarts)
	}
}
