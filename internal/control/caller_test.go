package control

import (
	"encoding/json"
	"testing"
)

func TestSudoUIDFromEnvTakesOnlyAPlainNumber(t *testing.T) {
	for value, want := range map[string]uint32{
		"1000": 1000, "": 0, "0": 0, "007": 0, "-1": 0, " 1000": 0, "1000\n": 0, "+5": 0, "abc": 0, "99999999999": 0, "2147483648": 0,
	} {
		t.Setenv("SUDO_UID", value)
		if got := SudoUIDFromEnv(); got != want {
			t.Errorf("SUDO_UID %q = %d, want %d", value, got, want)
		}
	}
}

func TestACallerStaysOutOfARequestThatHasNone(t *testing.T) {
	raw, err := json.Marshal(Request{V: Version, Command: StatusCommand})
	if err != nil || string(raw) != `{"v":1,"command":"status"}` {
		t.Fatalf("request = %s, %v", raw, err)
	}
	no := false
	raw, _ = json.Marshal(Request{V: Version, Command: StatusCommand, Caller: Caller{SudoUID: 1000, Terminal: &no, Agent: true}})
	var back Request
	if err := json.Unmarshal(raw, &back); err != nil || back.SudoUID != 1000 || back.Terminal == nil || *back.Terminal || !back.Agent {
		t.Fatalf("round trip = %+v, %v (%s)", back, err, raw)
	}
}
