package stationrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

func (w *world) file(name string) string { return filepath.Join(w.runner.Records.Dir, name) }

func (w *world) told(number string) {
	w.t.Helper()
	if err := w.runner.Records.Note([]string{number}, true); err != nil {
		w.t.Fatal(err)
	}
}

func TestAClockSetBackMakesNoRemovedNumberNewAgain(t *testing.T) {
	w := newWorld(t)
	old, number := w.restart(web)
	if code := w.send(old); code != "" {
		t.Fatal(code)
	}
	w.told(number)
	w.pass(stationrecords.KeepFor + time.Hour)
	if next, _ := w.restart(web); w.send(next) != "" {
		t.Fatal("the next order does not run")
	}
	if _, err := os.Stat(w.file(number + ".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the old record is still there: %v", err)
	}
	w.pass(-stationrecords.KeepFor - time.Hour)
	w.refused("the removed order at its own time", old, control.CodeOrderExpired)
	w.pass(-time.Hour)
	earlier, _ := w.restart(web)
	w.refused("an order of an earlier time", earlier, control.CodeOrderExpired)
}

func TestAnUnreadableEndOfTheRemovedOrdersRefusesEveryOrder(t *testing.T) {
	w := newWorld(t)
	first, _ := w.restart(web)
	if code := w.send(first); code != "" {
		t.Fatal(code)
	}
	for _, text := range []string{"{", `{"schema":2,"until":0}`, `{"schema":1,"until":0,"x":1}`} {
		if err := os.WriteFile(w.file(stationrecords.MarkFile), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := stationrecords.CheckMark(w.runner.Records.Dir); err == nil {
			t.Errorf("%s passes the check", text)
		}
		data, _ := w.restart(web)
		w.refused(text, data, control.CodeOrderUnavailable)
	}
}

func TestARecordThatCannotBeReadStillBlocksItsNumber(t *testing.T) {
	w := newWorld(t)
	data, number := w.restart(web)
	if code := w.send(data); code != "" {
		t.Fatal(code)
	}
	if err := os.WriteFile(w.file(number+".json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.refused("damaged record", data, control.CodeOrderUsed)
	w.pass(stationrecords.KeepFor + time.Hour)
	if next, _ := w.restart(web); w.send(next) != "" {
		t.Error("a damaged record blocks other orders")
	}
	if _, err := os.Stat(w.file(number + ".json")); err != nil {
		t.Errorf("the damaged record was removed: %v", err)
	}
}

func TestRecordsOfAStationAreBounded(t *testing.T) {
	w := newWorld(t)
	var numbers []string
	claim := func() error {
		w.pass(time.Second)
		o := stationorder.New(w.host, "desk", "service.restart", []string{web}, w.clock())
		c, err := w.runner.Records.Claim(o, o.Args, 0)
		if err != nil {
			return err
		}
		numbers = append(numbers, o.Number)
		return w.runner.Records.Finish(c, stateDone, "", "")
	}
	for range stationrecords.MaxPerStation {
		if err := claim(); err != nil {
			t.Fatal(err)
		}
	}
	if err := claim(); !errors.Is(err, stationrecords.ErrFull) {
		t.Fatalf("one too many: %v", err)
	}
	w.told(numbers[0])
	w.pass(stationrecords.MaxGap)
	if err := claim(); err != nil {
		t.Fatalf("with one that is told: %v", err)
	}
	if _, err := os.Stat(w.file(numbers[0] + ".json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the told record is still there: %v", err)
	}
	if _, err := os.Stat(w.file(numbers[1] + ".json")); err != nil {
		t.Errorf("a record that is not told was removed: %v", err)
	}
}

func TestOnlyAnEndedOrderIsNoted(t *testing.T) {
	w := newWorld(t)
	o := stationorder.New(w.host, "desk", "service.restart", []string{web}, w.clock())
	c, err := w.runner.Records.Claim(o, o.Args, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.told(o.Number)
	if err := w.runner.Records.Finish(c, stateDone, "20300102T030405Z-ab", "applied"); err != nil {
		t.Fatal(err)
	}
	open := func() []stationrecords.Record {
		recs, err := w.runner.Records.Open()
		if err != nil {
			t.Fatal(err)
		}
		return recs
	}
	if recs := open(); len(recs) != 1 || recs[0].Logged {
		t.Fatalf("open %+v", recs)
	}
	if err := w.runner.Records.Note([]string{o.Number, "../x", strings.Repeat("0", 32)}, false); err != nil {
		t.Fatal(err)
	}
	if recs := open(); len(recs) != 1 || !recs[0].Logged {
		t.Fatalf("logged %+v", recs)
	}
	w.told(o.Number)
	if recs := open(); len(recs) != 0 {
		t.Errorf("told %+v", recs)
	}
}

func TestAFolderOthersCanWriteTakesNoOrder(t *testing.T) {
	w := newWorld(t)
	if err := os.MkdirAll(w.runner.Records.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(w.runner.Records.Dir, 0o777); err != nil {
		t.Fatal(err)
	}
	data, _ := w.restart(web)
	w.refused("open folder", data, control.CodeOrderUnavailable)
}
