package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// switchTo stops the stack from, takes its folder out of the source and brings the folder of to in, as a switch of
// the proxy does; a poll sees the stack gone between the two, as the commit of the removal does.
func (r *rig) switchTo(from, to string) {
	r.t.Helper()
	if err := r.eng.StackAction(context.Background(), from, ActionStop); err != nil {
		r.t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(r.wc, from)); err != nil {
		r.t.Fatal(err)
	}
	r.poll()
	writeStack(r.t, r.wc, to)
	r.poll()
}

func TestStoppedStackThatIsRemovedAndReturnsRunsWithoutStart(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "web", "other")
	r.deployAll()
	r.switchTo("web", "web")

	if st := r.stack("web"); st.Stopped != nil || st.Removed {
		t.Fatalf("web = %+v", st)
	}
	if _, err := r.eng.Trigger(ctx, "web"); err != nil {
		t.Fatalf("run after the return: %v", err)
	}
	r.eng.Wait()
	if st := r.stack("web"); st.Stopped != nil || len(r.dep.got()) == 0 {
		t.Fatalf("web = %+v, calls %v", st, r.dep.got())
	}
}

func TestStoppedStackThatIsNotRemovedStaysStopped(t *testing.T) {
	r := newRig(t, "web", "other")
	r.deployAll()
	if err := r.eng.StackAction(context.Background(), "web", ActionStop); err != nil {
		t.Fatal(err)
	}
	// another stack leaves the source: the mark of web is not touched
	if err := os.RemoveAll(filepath.Join(r.wc, "other")); err != nil {
		t.Fatal(err)
	}
	r.poll()
	if r.stack("web").Stopped == nil || r.stack("other").Stopped != nil {
		t.Fatalf("web = %+v, other = %+v", r.stack("web"), r.stack("other"))
	}
	if _, err := r.eng.Trigger(context.Background(), "web"); !errors.Is(err, ErrStackStopped) {
		t.Fatalf("run of a stopped stack: %v", err)
	}
}

func TestSwitchOfTheProxyThereAndBackRunsTheTargetEachTime(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, "traefik")
	r.deployAll()

	r.switchTo("traefik", "caddy")
	if _, err := r.eng.Trigger(ctx, "caddy"); err != nil {
		t.Fatalf("run of caddy: %v", err)
	}
	r.eng.Wait()

	r.switchTo("caddy", "traefik")
	if st := r.stack("traefik"); st.Stopped != nil || st.Removed {
		t.Fatalf("traefik = %+v", st)
	}
	if _, err := r.eng.Trigger(ctx, "traefik"); err != nil {
		t.Fatalf("run of traefik after the way back: %v", err)
	}
	r.eng.Wait()

	// and once more forth, with the stack caddy that was stopped and removed before
	r.switchTo("traefik", "caddy")
	if _, err := r.eng.Trigger(ctx, "caddy"); err != nil {
		t.Fatalf("run of caddy the second time: %v", err)
	}
	r.eng.Wait()
}
