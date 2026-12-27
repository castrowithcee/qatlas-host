package roothelper

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/persistence"
)

func TestPersistencePassesTheReportOn(t *testing.T) {
	f := newFixture(t)
	want := persistence.Report{Traces: []persistence.Trace{{Kind: persistence.KindCron, Path: "/etc/crontab", User: "root", Digest: "ab"}},
		Unreadable: []string{"/etc/cron.d"}}
	f.helper.Persistence = func(context.Context) (persistence.Report, error) { return want, nil }
	resp, raw := f.serve(t, `{"task":"persistence"}`)
	var got persistence.Report
	if err := json.Unmarshal(resp.Result, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("answer %s: %v", raw, err)
	}
	if !reflect.DeepEqual(f.kept, [][]int{{unix.CAP_DAC_READ_SEARCH}}) {
		t.Errorf("restricted to %v", f.kept)
	}
	if resp, _ := f.serve(t, `{"task":"persistence","args":{"path":"/etc/shadow"}}`); resp.Error != CodeInvalidRequest {
		t.Errorf("a path in the request: %+v", resp)
	}
	f.helper.Persistence = nil
	if resp, _ := f.serve(t, `{"task":"persistence"}`); resp.Error != CodeFailed {
		t.Errorf("without a scanner: %+v", resp)
	}
}
