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
