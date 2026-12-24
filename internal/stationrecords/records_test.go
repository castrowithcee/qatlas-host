package stationrecords

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
)

// A program of format 1 refuses a field it does not know, so only a record that has the run of a profile is written as 2.
func TestOnlyTheRecordOfAProfileIsFormat2(t *testing.T) {
	r := Records{Dir: filepath.Join(t.TempDir(), "orders"), Owner: uint32(os.Getuid()), Now: time.Now}
	run := &ProfileRun{StationProfileRun: control.StationProfileRun{Aligned: 1, Waiting: 2, Open: 3},
		Steps: []ProfileStep{{Action: "area.on", JournalID: "demo", Result: "applied"}}}
	for want, profile := range map[int]*ProfileRun{1: nil, 2: run} {
		o := stationorder.New("SHA256:demo", "desk", "demo.act", []string{"demo"}, time.Now())
		c, err := r.Claim(o, o.Args, 0)
		if err != nil {
			t.Fatal(err)
		}
		c.Rec.Profile = profile
		if err := r.Finish(c, control.StationOrderDone, "", ""); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(r.Dir, o.Number+".json"))
		var doc struct{ Schema int }
		if err != nil || json.Unmarshal(data, &doc) != nil || doc.Schema != want {
			t.Errorf("format %d, want %d, %v", doc.Schema, want, err)
		}
		got, err := r.Find("desk", o.Number)
		if err != nil || !reflect.DeepEqual(got.Profile, profile) {
			t.Errorf("format %d reads as %+v, %v", want, got.Profile, err)
		}
		if a := got.Answer().Profile; (a == nil) != (profile == nil) || a != nil && *a != run.StationProfileRun {
			t.Errorf("answer %+v", a)
		}
	}
}
