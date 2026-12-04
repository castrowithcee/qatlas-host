package auditlog

import (
	"strings"
	"testing"
)

func TestALocalChangeEntryNamesItsFunctionAndTheCaller(t *testing.T) {
	dir := t.TempDir()
	logger, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	f := Fields{Action: OperationHostLocal, Result: ResultSuccess, LocalAction: "hook.add", Caller: Caller{SudoUID: 1000, Terminal: &yes}}
	if err := logger.Append(f); err != nil {
		t.Fatal(err)
	}
	if line := string(dayBytes(t, dir)); !strings.Contains(line, `"local_action":"hook.add","sudo_uid":1000,"terminal":true`) {
		t.Fatalf("line = %s", line)
	}
	page, err := Read(dir, Query{Limit: 5})
	if err != nil || len(page.Records) != 1 || page.Records[0].Entry.LocalAction != "hook.add" || page.Records[0].Entry.SudoUID != 1000 {
		t.Fatalf("read = %+v, %v", page, err)
	}
	if rep, err := Verify(dir); err != nil || rep.Broken {
		t.Fatalf("verify = %+v, %v", rep, err)
	}
}

func TestALocalActionFitsOnlyALocalChange(t *testing.T) {
	ok := Entry{Format: EntryFormat, Action: OperationHostLocal, Result: ResultSuccess, LocalAction: "hook-service.setup"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]Entry{
		"none":     {Format: EntryFormat, Action: OperationHostLocal, Result: ResultSuccess},
		"other":    {Format: EntryFormat, Action: OperationLogRead, Result: ResultSuccess, LocalAction: "hook.add"},
		"bad form": {Format: EntryFormat, Action: OperationHostLocal, Result: ResultSuccess, LocalAction: "Hook Add\n"},
	} {
		if e.Validate() == nil {
			t.Errorf("%s passed", name)
		}
	}
}
