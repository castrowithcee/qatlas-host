package control

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/rootresult"
)

func TestTheIDOfAControlStationIsAPlainWord(t *testing.T) {
	for _, id := range []string{"a", "office-1", "0b", strings.Repeat("a", 32)} {
		if !ValidStationID(id) {
			t.Errorf("%q refused", id)
		}
	}
	for _, id := range []string{"", "-a", "Office", "a b", "a;id", "a\"", "a\n", "../a", "a_b", strings.Repeat("a", 33)} {
		if ValidStationID(id) {
			t.Errorf("%q accepted", id)
		}
	}
}

func TestTheQuestionsOfAControlStationAreAFixedList(t *testing.T) {
	if got := StationQuestions(); strings.Join(got, ",") != StatusCommand+","+HostUsageCommand+","+HostAlertsCommand+","+HostBackupCommand+","+HostUpdatesCommand {
		t.Fatalf("questions = %v", got)
	}
	for _, c := range []string{"", HostLogListCommand, HostRecordCommand, HostUsageStreamCommand, DeployCommand, "STATUS"} {
		if StationQuestion(c) {
			t.Errorf("%q is a question", c)
		}
	}
}

func TestDecodeStrictRefusesWhatTheTypeDoesNotHold(t *testing.T) {
	var v struct {
		V int `json:"v"`
	}
	if err := DecodeStrict([]byte(`{"v":1}`), &v); err != nil || v.V != 1 {
		t.Fatalf("plain: %v %+v", err, v)
	}
	for _, raw := range []string{`{"v":1,"x":2}`, `{"v":1}{}`, `{"v":1} x`, `{"v":`, ``} {
		if DecodeStrict([]byte(raw), &v) == nil {
			t.Errorf("%q accepted", raw)
		}
	}
}

func TestStationShellTakesOnlyTheForcedCommandOfAValidID(t *testing.T) {
	for _, id := range []string{"a", "example-station", strings.Repeat("a", 32)} {
		if got, ok := StationShellArgs([]string{"-c", StationCommand(id)}); !ok || strings.Join(got, " ") != "control serve "+id {
			t.Errorf("%s: %q, %v", id, got, ok)
		}
		if got, ok := StationShellArgs([]string{"-c", StationInvitationCommand(id)}); !ok || strings.Join(got, " ") != "control pair "+id {
			t.Errorf("%s: %q, %v", id, got, ok)
		}
	}
	cmd := StationCommand("example-station")
	for name, args := range map[string][]string{
		"no arguments":     nil,
		"interactive":      {"-i"},
		"login":            {"-l"},
		"no command":       {"-c"},
		"command alone":    {cmd},
		"other flag":       {"-x", cmd},
		"extra argument":   {"-c", cmd, "more"},
		"other program":    {"-c", "/bin/sh"},
		"other command":    {"-c", StationProgram + " host apply"},
		"other subcommand": {"-c", StationProgram + " control list"},
		"relative program": {"-c", "qhost control serve example-station"},
		"no id":            {"-c", StationProgram + " control serve "},
		"bad id":           {"-c", StationProgram + " control serve Example"},
		"long id":          {"-c", StationCommand(strings.Repeat("a", 33))},
		"second argument":  {"-c", cmd + " other"},
		"semicolon":        {"-c", cmd + "; id"},
		"substitution":     {"-c", StationCommand("$(id)")},
		"newline":          {"-c", cmd + "\n"},
		"pipe":             {"-c", cmd + " | cat"},
		"quote":            {"-c", cmd + "'"},
		"leading space":    {"-c", " " + cmd},
		"tab":              {"-c", StationProgram + " control serve\texample-station"},
		"pair without id":  {"-c", StationProgram + " control pair "},
		"pair extra":       {"-c", StationInvitationCommand("example-station") + " more"},
		"pair bad id":      {"-c", StationInvitationCommand("Example")},
		"other verb":       {"-c", StationProgram + " control remove example-station"},
	} {
		if got, ok := StationShellArgs(args); ok {
			t.Errorf("%s: accepted %q", name, got)
		}
	}
}

func TestTheAlertsAnswerOfAControlStationHoldsOnlyTimeProgramAndService(t *testing.T) {
	full := HostAlertsResult{
		OOM:          []rootresult.OOMEvent{{Time: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), Program: "demo", Service: "demo-app.service"}},
		BackupNotice: BackupNoticeFailed,
	}
	raw, err := json.Marshal(full.ForStation())
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		OOM []map[string]any `json:"oom"`
	}
	var top map[string]any
	if json.Unmarshal(raw, &got) != nil || json.Unmarshal(raw, &top) != nil {
		t.Fatalf("answer = %s", raw)
	}
	if len(top) != 1 || len(got.OOM) != 1 || len(got.OOM[0]) != 3 {
		t.Fatalf("answer = %s", raw)
	}
	for _, k := range []string{"time", "program", "service"} {
		if _, ok := got.OOM[0][k]; !ok {
			t.Errorf("answer lacks %s: %s", k, raw)
		}
	}
}

func TestTheBackupAnswerOfAControlStationHoldsOnlyTheResultOfTheLastRun(t *testing.T) {
	at := time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)
	run := HostBackupRun{Target: "disk", Finished: at, OK: true, Error: "boom", DumpsFailed: []string{"shop/db"}}
	for name, c := range map[string]struct {
		in   HostBackupResult
		want string
	}{
		"off":        {HostBackupResult{}, `{"enabled":false}`},
		"ok":         {HostBackupResult{Enabled: true, Target: "disk", Last: &HostBackupRun{Finished: at, OK: true}}, `{"enabled":true,"last":{"finished":"2026-01-01T03:00:00Z","result":"ok"}}`},
		"failed":     {HostBackupResult{Enabled: true, Notice: BackupNoticeFailed, Last: &HostBackupRun{Finished: at, Error: "boom"}}, `{"enabled":true,"notice":"failed","last":{"finished":"2026-01-01T03:00:00Z","result":"failed"}}`},
		"incomplete": {HostBackupResult{Enabled: true, Snapshots: []HostBackupSnapshot{{ID: "abc"}}, Last: &run}, `{"enabled":true,"last":{"finished":"2026-01-01T03:00:00Z","result":"incomplete"}}`},
	} {
		raw, _ := json.Marshal(c.in.ForStation())
		if string(raw) != c.want {
			t.Errorf("%s: %s", name, raw)
		}
	}
}
