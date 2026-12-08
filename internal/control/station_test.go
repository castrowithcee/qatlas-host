package control

import (
	"strings"
	"testing"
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
	if got := StationQuestions(); strings.Join(got, ",") != StatusCommand+","+HostUsageCommand {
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
