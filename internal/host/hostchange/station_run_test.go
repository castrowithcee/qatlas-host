package hostchange

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestARunForAStationHoldsTheLockOfItsCallerAndNamesTheStation(t *testing.T) {
	f := newServiceFixture(t)
	f.runner.SudoUID, f.runner.Station = 0, "desk"
	unlock, err := f.runner.Journal.LockWithin(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Journal.LockWithin(time.Millisecond); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second lock: %v", err)
	}
	res, err := f.runner.ApplyHeld(context.Background(), ActionServiceRestart, []string{"demo-web.service"}, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Entry.Station != "desk" || res.Entry.SudoUID != 0 {
		t.Fatalf("%+v, %v", res.Entry, err)
	}
	if e, err := f.runner.Journal.Get(res.Entry.ID); err != nil || e.Station != "desk" {
		t.Errorf("journal %+v, %v", e, err)
	}
	if len(f.audited) != 1 || f.audited[0].Station != "desk" {
		t.Errorf("audited %+v", f.audited)
	}
	unlock()
	again, err := f.runner.Journal.LockWithin(time.Second)
	if err != nil {
		t.Fatalf("after the unlock: %v", err)
	}
	again()
}
