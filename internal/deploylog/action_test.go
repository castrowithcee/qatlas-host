package deploylog

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestAnOrderOfAControlStationIsRecordedWithItsAction(t *testing.T) {
	dir := t.TempDir()
	appendReleased(t, dir)
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := Fields{ClientUID: 1, Command: control.StationStackOrderCommand, Station: "desk", Stack: "web", Action: control.GrantActionStackRestart, Origin: control.OriginCLI}
	if err := logger.Append(f); err != nil {
		t.Fatal(err)
	}
	f.Action = "stack.stop"
	if err := logger.Append(f); err == nil {
		t.Error("an action that cannot be ordered was recorded")
	}
	got, err := Read(dir, Query{Limit: 10})
	if err != nil || len(got.Records) != 2 || got.Records[0].Entry.Action != control.GrantActionStackRestart || got.Records[1].Entry.Action != "" {
		t.Fatalf("read = %+v, %v", got, err)
	}
	if strings.Contains(string(dayBytes(t, dir)), "stack.stop") {
		t.Error("the refused entry is in the file")
	}
}
