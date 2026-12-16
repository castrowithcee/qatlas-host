package auditlog

import (
	"strings"
	"testing"
)

func TestAnEntryNamesTheControlStationOfAValidForm(t *testing.T) {
	dir := t.TempDir()
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := logger.Append(Fields{ClientUID: 4300, Action: OperationControlStatus, Result: ResultSuccess, Station: "example-station"}); err != nil {
		t.Fatal(err)
	}
	if line := string(dayBytes(t, dir)); !strings.Contains(line, `"station":"example-station"`) {
		t.Fatalf("line = %s", line)
	}
	page, err := Read(dir, Query{Limit: 5})
	if err != nil || len(page.Records) != 1 || page.Records[0].Entry.Station != "example-station" {
		t.Fatalf("read = %+v, %v", page, err)
	}
	for _, id := range []string{"Example", "a b", "-a", strings.Repeat("a", 33), "a\n"} {
		e := Entry{Format: EntryFormat, Action: OperationControlStatus, Result: ResultSuccess, Station: id}
		if e.Validate() == nil {
			t.Errorf("%q passed", id)
		}
	}
}

func TestLastByStationFindsTheNewestEntryOfEachListedStation(t *testing.T) {
	dir := t.TempDir()
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []Fields{
		{Action: OperationControlRequest, Result: ResultSuccess, Station: "alpha"},
		{Action: OperationControlRefuse, Result: ResultFailure, ErrorCode: "not-allowed", Station: "beta"},
		{Action: OperationLogRead, Result: ResultSuccess},
		{Action: OperationControlStatus, Result: ResultSuccess, Station: "alpha"},
		{Action: OperationControlStatus, Result: ResultSuccess, Station: "other"},
		// What this host did as a station of the same id elsewhere is no access here.
		{Action: OperationControlPropose, Result: ResultSuccess, Station: "alpha"},
	} {
		if err := logger.Append(f); err != nil {
			t.Fatal(err)
		}
	}
	page, err := Read(dir, Query{Limit: 10})
	if err != nil || len(page.Records) != 6 {
		t.Fatalf("read = %+v, %v", page, err)
	}
	// Newest first: the status entry of alpha is record 2 of the page, the refusal of beta record 4.
	last, err := LastByStation(dir, []string{"alpha", "beta", "gamma"})
	if err != nil {
		t.Fatal(err)
	}
	if len(last) != 2 || !last["alpha"].Equal(page.Records[2].Time) || !last["beta"].Equal(page.Records[4].Time) {
		t.Fatalf("last = %v", last)
	}
	if got, err := LastByStation(dir, nil); err != nil || len(got) != 0 {
		t.Fatalf("no ids: %v, %v", got, err)
	}
	if got, err := LastByStation(t.TempDir()+"/none", []string{"alpha"}); err != nil || len(got) != 0 {
		t.Fatalf("no log: %v, %v", got, err)
	}
}
