package controlserve

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// fakeHost answers every question with its name and records what it was asked, the keys of a swap included.
type fakeHost struct {
	asked []string
	// args are the arguments of each question as JSON.
	args   []string
	err    error
	rekeys []string
}

func (h *fakeHost) ask(_ context.Context, command string, args any) (json.RawMessage, error) {
	raw, _ := json.Marshal(args)
	h.asked, h.args = append(h.asked, command), append(h.args, string(raw))
	if h.err != nil {
		return nil, h.err
	}
	return json.RawMessage(`{"asked":"` + command + `"}`), nil
}

func (h *fakeHost) rekey(_ context.Context, key string) (json.RawMessage, error) {
	h.rekeys = append(h.rekeys, key)
	if h.err != nil {
		return nil, h.err
	}
	return json.RawMessage(`{"id":"office","fingerprint":"SHA256:example"}`), nil
}

// serve runs a session over the lines of input and returns its answers.
func serve(t *testing.T, h *fakeHost, input string) []control.Response {
	t.Helper()
	return serveRole(t, h, control.StationRoleRead, input)
}

func serveRole(t *testing.T, h *fakeHost, role, input string) []control.Response {
	t.Helper()
	var out bytes.Buffer
	if err := Serve(context.Background(), strings.NewReader(input), &out, role, h.ask, h.rekey); err != nil {
		t.Fatal(err)
	}
	var answers []control.Response
	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		var r control.Response
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("answer %q: %v", line, err)
		}
		answers = append(answers, r)
	}
	return answers
}

func question(q string) string { return `{"v":1,"question":"` + q + `"}` + "\n" }

func TestOnlyTheQuestionsOfTheListReachTheHostService(t *testing.T) {
	h := &fakeHost{}
	var input string
	for _, q := range control.StationQuestions() {
		input += question(q)
	}
	others := []string{"", "log.list", "host.record", "notify.add", "usage.stream", "stack.restart", "deploy", "no.such-question", "status;id"}
	for _, q := range others {
		input += question(q)
	}
	answers := serve(t, h, input)
	if len(answers) != len(control.StationQuestions())+len(others) {
		t.Fatalf("answers = %+v", answers)
	}
	if strings.Join(h.asked, ",") != strings.Join(control.StationQuestions(), ",") {
		t.Fatalf("asked = %v", h.asked)
	}
	for i, q := range control.StationQuestions() {
		if a := answers[i]; !a.OK || a.V != control.Version || string(a.Result) != `{"asked":"`+q+`"}` {
			t.Fatalf("answer to %s = %+v", q, a)
		}
	}
	for i, q := range others {
		if a := answers[len(control.StationQuestions())+i]; a.OK || a.Error == nil || a.Error.Code != control.CodeNotAllowed {
			t.Fatalf("answer to %q = %+v", q, a)
		}
	}
}

func TestARequestIsDecodedStrictly(t *testing.T) {
	for name, line := range map[string]string{
		"not json":      "status\n",
		"unknown field": `{"v":1,"question":"status","args":{}}` + "\n",
		"command field": `{"v":1,"command":"status"}` + "\n",
		"trailing data": `{"v":1,"question":"status"} {"v":1,"question":"usage"}` + "\n",
		"wrong type":    `{"v":"1","question":"status"}` + "\n",
	} {
		h := &fakeHost{}
		answers := serve(t, h, line)
		if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != control.CodeBadRequest || len(h.asked) != 0 {
			t.Fatalf("%s: answers %+v, asked %v", name, answers, h.asked)
		}
	}
	h := &fakeHost{}
	if a := serve(t, h, `{"v":2,"question":"status"}`+"\n"); len(a) != 1 || a[0].Error == nil || a[0].Error.Code != control.CodeVersion || len(h.asked) != 0 {
		t.Fatalf("version: %+v", a)
	}
}

func TestALineBeyondTheLimitEndsTheSession(t *testing.T) {
	h := &fakeHost{}
	long := `{"v":1,"question":"` + strings.Repeat("a", control.StationMaxRequest(control.StationRoleRead)) + `"}` + "\n"
	answers := serve(t, h, long+question(control.StatusCommand))
	if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != control.CodeTooLarge || len(h.asked) != 0 {
		t.Fatalf("answers = %+v, asked %v", answers, h.asked)
	}
}

func TestASessionEndsAfterTheLastQuestionItMayAsk(t *testing.T) {
	h := &fakeHost{}
	answers := serve(t, h, strings.Repeat(question(control.StatusCommand), MaxQuestions+3))
	if len(answers) != MaxQuestions || len(h.asked) != MaxQuestions {
		t.Fatalf("%d answers, %d asked", len(answers), len(h.asked))
	}
}

func TestASessionThatRunsOutOfTimeIsToldSo(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	h := &fakeHost{}
	if err := Serve(ctx, r, &out, control.StationRoleRead, h.ask, h.rekey); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"code":"`+CodeLimit+`"`) {
		t.Fatalf("out = %s", out.String())
	}
}

func TestARefusalOrFailureOfTheHostServicePassesNoTextOfIt(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		code string
	}{
		"refusal":   {control.NewError(control.CodeNotAdmin, "detail /var/lib/qhost of another station"), control.CodeNotAdmin},
		"odd code":  {control.NewError("Not A Code /etc", "x"), control.CodeInternal},
		"no answer": {errors.New("dial /run/qhost-control/control.sock: no such file"), CodeUnavailable},
	} {
		answers := serve(t, &fakeHost{err: c.err}, question(control.StatusCommand))
		if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != c.code {
			t.Fatalf("%s: %+v", name, answers)
		}
		if msg := answers[0].Error.Message; strings.Contains(msg, "/") || strings.Contains(msg, "station") {
			t.Fatalf("%s: message %q", name, msg)
		}
	}
}

func TestAnEmptyInputEndsWithoutAnswer(t *testing.T) {
	if answers := serve(t, &fakeHost{}, ""); len(answers) != 0 {
		t.Fatalf("answers = %+v", answers)
	}
}
