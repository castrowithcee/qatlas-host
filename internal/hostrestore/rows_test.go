package hostrestore

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func TestTheRowsOfAStepAreReadBack(t *testing.T) {
	entries := []Entry{{ID: "a", Kind: "k", Name: "n", Detail: "d", State: New, Selected: true, Reason: "r"}, {ID: "b", State: New}, {ID: "c", State: Present}}
	data, err := json.Marshal(EntryRows(entries))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ParseEntries(data); err != nil || !reflect.DeepEqual(got, entries) {
		t.Errorf("%+v, %v", got, err)
	}
	results := Results(entries, []hostchange.RestoreOutcome{{ID: "a", Status: hostchange.RestoreApplied, Reason: "r"}})
	if data, err = json.Marshal(ResultRows(results)); err != nil {
		t.Fatal(err)
	}
	if got, err := ParseResults(data); err != nil || !reflect.DeepEqual(got, results) {
		t.Errorf("%+v, %v", got, err)
	}
	for _, r := range [][]map[string]any{EntryRows(entries), ResultRows(results)} {
		if len(r[0]) != len(EntryColumns) && len(r[0]) != len(ResultColumns) {
			t.Errorf("a row has other columns: %v", r[0])
		}
	}
}

func TestChooseSaysOnlyWhatDiffersFromThePreset(t *testing.T) {
	preset := []Entry{{ID: "on", State: New, Selected: true}, {ID: "off", State: New}, {ID: "stay", State: New, Selected: true},
		{ID: "here", State: Present}, {ID: "bad", State: Unusable}}
	s := Choose(preset, []string{"off", "stay", "bad"})
	if !slices.Equal(s.Skip, []string{"on"}) || !slices.Equal(s.Add, []string{"off"}) {
		t.Errorf("%+v", s)
	}
	got, err := s.Apply(preset)
	if err != nil {
		t.Fatal(err)
	}
	if a := Action("demo.act", "disk", "0123abcd", got); !slices.Equal(a, []string{"demo.act", "disk", "0123abcd", "off", "stay"}) {
		t.Errorf("%q", a)
	}
}
