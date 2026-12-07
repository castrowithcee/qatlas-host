package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// useServices answers systemctl and journalctl with invented output; with noJournal the journal refuses.
func useServices(t *testing.T, noJournal bool) {
	t.Helper()
	hostEnv.services.Exec = func(_ context.Context, argv []string) ([]byte, []byte, error) {
		switch {
		case argv[0] == "journalctl" && noJournal:
			return nil, []byte("No journal files were opened due to insufficient permissions.\n"), nil
		case argv[0] == "journalctl":
			return []byte("2030-01-02T03:04:05+0000 demo demo-web[1]: listening\n"), nil, nil
		case argv[1] == "list-units":
			return []byte("demo-web.service loaded active running Demo web server\ndemo-job.service loaded failed failed Demo job\nqhost.service loaded active running qhost\n"), nil, nil
		case argv[1] == "list-unit-files":
			return []byte("demo-web.service enabled enabled\ndemo-job.service disabled enabled\nqhost.service enabled enabled\n"), nil, nil
		}
		return []byte("LoadState=loaded\nActiveState=failed\nSubState=failed\nUnitFileState=disabled\nDescription=Demo job\nStateChangeTimestamp=@1893553445\nType=simple\n"), nil, nil
	}
}

func TestHostServicesListsFailedFirst(t *testing.T) {
	useHostFixture(t, 1000)
	useServices(t, false)
	code, out, errOut := run(t, "host", "services", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d %s", code, errOut)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var units []string
	for _, r := range rows {
		units = append(units, r["unit"].(string)+" "+r["state"].(string))
	}
	if got := strings.Join(units, ","); got != "demo-job.service failed,demo-web.service running,qhost.service running" {
		t.Errorf("%s", got)
	}
	if rows[2]["own"] != true || rows[1]["own"] != false {
		t.Errorf("own: %v", rows)
	}
}

func TestHostServiceShowsStateAndLog(t *testing.T) {
	useHostFixture(t, 1000)
	useServices(t, false)
	code, out, errOut := run(t, "host", "service", "demo-job.service", "--lines", "5", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d %s", code, errOut)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["state"] != "failed" || got["since"] != "2030-01-02T03:04:05Z" || got["log_available"] != true || len(got["log"].([]any)) != 1 {
		t.Errorf("%v", got)
	}
}

func TestHostServiceWithoutJournalAccessIsNotAnError(t *testing.T) {
	useHostFixture(t, 1000)
	useServices(t, true)
	code, out, _ := run(t, "host", "service", "demo-job.service", "--output", "json")
	var got map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil || got["log_available"] != false || got["log"] != nil {
		t.Errorf("code %d %s", code, out)
	}
}

func TestHostServiceRefusesAnInvalidUnitName(t *testing.T) {
	useHostFixture(t, 1000)
	useServices(t, false)
	if code, _, errOut := run(t, "host", "service", "--", "--now"); code == 0 || !strings.Contains(errOut, "full name of a service") {
		t.Errorf("code %d %s", code, errOut)
	}
}

func TestServiceCallsAnswerWhatTheCommandsPrintAndNeedAnAdmin(t *testing.T) {
	useHostFixture(t, 1000)
	useServices(t, false)
	sameAsCommand(t, "host.services.list", `{}`, "host", "services")
	sameAsCommand(t, "host.service.show", `{"unit":"demo-job.service","lines":20}`, "host", "service", "demo-job.service")
	useHostFixture(t, 1001)
	useServices(t, false)
	for name, args := range map[string]string{"host.services.list": `{}`, "host.service.show": `{"unit":"demo-job.service"}`} {
		if _, err := invoke(t, name, args); !isPermission(err) {
			t.Errorf("%s as a plain user: %v", name, err)
		}
	}
}
