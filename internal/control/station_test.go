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
