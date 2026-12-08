package recipe

import (
	"errors"
	"strings"
	"testing"
)

func TestMergeJSONKeepsWhatIsThereAndAddsWhatIsMissing(t *testing.T) {
	for name, c := range map[string]struct{ existing, patch, want string }{
		"empty file":     {"", `{"live-restore": true}`, "{\n  \"live-restore\": true\n}\n"},
		"adds a key":     {`{"data-root": "/d"}`, `{"live-restore": true}`, "{\n  \"data-root\": \"/d\",\n  \"live-restore\": true\n}\n"},
		"existing wins":  {`{"live-restore": false}`, `{"live-restore": true}`, `{"live-restore": false}`},
		"nested objects": {`{"log-opts": {"max-size": "1m"}}`, `{"log-opts": {"max-size": "9m", "max-file": "3"}}`, "{\n  \"log-opts\": {\n    \"max-file\": \"3\",\n    \"max-size\": \"1m\"\n  }\n}\n"},
		"type clash":     {`{"a": 1}`, `{"a": {"b": 2}}`, `{"a": 1}`},
		"numbers intact": {`{"n": 12345678901234567890}`, `{"x": 1}`, "{\n  \"n\": 12345678901234567890,\n  \"x\": 1\n}\n"},
		"nothing to add": {"", `{}`, ""},
		"unchanged":      {`{ "live-restore":true }`, `{"live-restore": true}`, `{ "live-restore":true }`},
	} {
		got, err := MergeJSON([]byte(c.existing), []byte(c.patch))
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

func TestMergeJSONRefusesIptablesOffAndBrokenFiles(t *testing.T) {
	for name, c := range map[string]struct{ existing, patch string }{
		"in the file":  {`{"iptables": false}`, `{"live-restore": true}`},
		"in the patch": {`{}`, `{"iptables": false}`},
	} {
		if _, err := MergeJSON([]byte(c.existing), []byte(c.patch)); !errors.Is(err, ErrIptablesOff) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, err := MergeJSON([]byte(`{"iptables": true}`), []byte(`{"live-restore": true}`)); err != nil || !strings.Contains(string(got), "live-restore") {
		t.Errorf("iptables true: %q %v", got, err)
	}
	for name, existing := range map[string]string{"array": `[]`, "null": `null`, "garbage": `{`, "two values": `{} {}`, "comment": "{} // x"} {
		if _, err := MergeJSON([]byte(existing), []byte(`{"a": 1}`)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
