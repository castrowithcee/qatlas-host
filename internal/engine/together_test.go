package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

func TestRecordsMadeTogetherAreWrittenOnceAndSeenByEachOther(t *testing.T) {
	r := newRig(t, "web", "shop")
	r.deployAll()
	path := filepath.Join(r.state, engineDir, stateFile)
	read := func() []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := read()
	f := Failure{Kind: FailureExited, Container: "web-app-1", Since: time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)}
	err := r.eng.Together(func() {
		if err := r.eng.RecordMonitor("web", &f, nil); err != nil {
			t.Error(err)
		}
		// This record is refused unless it sees the one before.
		if stored, err := r.eng.RecordFailureCause("web", Failure{Kind: f.Kind, Container: f.Container, Since: f.Since, Cause: "oom"}); !stored || err != nil {
			t.Errorf("stored = %v, %v", stored, err)
		}
		if err := r.eng.RecordUpdates("shop", UpdateCheck{Checked: f.Since}); err != nil {
			t.Error(err)
		}
		if !bytes.Equal(read(), before) {
			t.Error("a record was written on its own")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	web, _, err := r.eng.Stack("web")
	if err != nil || web.Failure == nil || web.Failure.Cause != "oom" {
		t.Errorf("web = %+v, %v", web.Failure, err)
	}
	if shop, _, err := r.eng.Stack("shop"); err != nil || shop.Updates == nil {
		t.Errorf("shop = %+v, %v", shop, err)
	}
	after := read()
	if err := r.eng.Together(func() {}); err != nil || !bytes.Equal(read(), after) {
		t.Errorf("without a record the state was written again, or %v", err)
	}
}

func TestAChangeDuringRecordsMadeTogetherKeepsThem(t *testing.T) {
	r := newRig(t, "web")
	r.deployAll()
	f := Failure{Kind: FailureExited, Container: "web-app-1", Since: time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)}
	err := r.eng.Together(func() {
		if err := r.eng.RecordMonitor("web", &f, nil); err != nil {
			t.Error(err)
		}
		if _, err := r.eng.SetPin(t.Context(), "web", true); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if st, _, err := r.eng.Stack("web"); err != nil || st.Failure == nil || st.Pin == nil {
		t.Errorf("failure %+v, pinned %+v, %v", st.Failure, st.Pin, err)
	}
}

func TestRecordsOfOthersAreKeptWhenABatchEnds(t *testing.T) {
	r := newRig(t, "web", "shop")
	r.deployAll()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		f := Failure{Kind: FailureExited, Container: "web-app-1", Since: time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)}
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := r.eng.Together(func() { _ = r.eng.RecordMonitor("web", &f, nil) }); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for i := range 200 {
		at := time.Date(2026, 5, 4, 3, 2, i, 0, time.UTC)
		if err := r.eng.RecordUpdates("shop", UpdateCheck{Checked: at}); err != nil {
			t.Fatal(err)
		}
		testwait.Until(t, time.Second, "the record to be stored", func() bool {
			st, _, err := r.eng.Stack("shop")
			return err == nil && st.Updates != nil && st.Updates.Checked.Equal(at)
		})
	}
	close(stop)
	<-stopped
}
