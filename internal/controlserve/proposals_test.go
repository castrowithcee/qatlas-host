package controlserve

import (
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func asked(question, args string) string {
	return `{"v":1,"question":"` + question + `","args":` + args + "}\n"
}

func TestTheQuestionsAboutProposalsReachTheHostServiceInEitherRole(t *testing.T) {
	// The host service refuses the role read and logs it, so nothing is held back here.
	for _, role := range []string{control.StationRoleRead, control.StationRolePropose} {
		h := &fakeHost{}
		answers := serveRole(t, h, role, asked(control.StationProposeCommand, `{"action":"user.lock","args":["anna"],"reason":"left"}`)+
			asked(control.StationWithdrawCommand, `{"id":"h-0123456789abcdef"}`)+question(control.StationProposalsCommand)+
			asked(control.StationDeviceCommand, `{"name":"laptop","key":"AAAA","role":"read"}`)+
			asked(control.StationProfileCommand, `{"layer":"role","profile":"format: 1\\n"}`))
		if len(answers) != 5 || strings.Join(h.asked, ",") != strings.Join(control.StationProposalQuestions(), ",") {
			t.Fatalf("%s: answers %+v, asked %v", role, answers, h.asked)
		}
		if got := strings.Join(h.args, " "); got != `{"action":"user.lock","args":["anna"],"reason":"left"} {"id":"h-0123456789abcdef"} null {"name":"laptop","key":"AAAA","role":"read"} {"layer":"role","profile":"format: 1\\n"}` {
			t.Fatalf("%s: args %s", role, got)
		}
	}
}

func TestTheArgumentsOfAQuestionAboutProposalsAreDecodedStrictly(t *testing.T) {
	for name, line := range map[string]string{
		"no arguments":      question(control.StationProposeCommand),
		"kind":              asked(control.StationProposeCommand, `{"action":"user.lock","args":["anna"],"kind":"command"}`),
		"commands":          asked(control.StationProposeCommand, `{"commands":["id"],"reason":"x"}`),
		"password":          asked(control.StationProposeCommand, `{"action":"user.create","args":["anna"],"password":""}`),
		"station":           asked(control.StationProposeCommand, `{"action":"user.lock","args":["anna"],"station":"other"}`),
		"args no list":      asked(control.StationProposeCommand, `{"action":"user.lock","args":"anna"}`),
		"withdraw without":  question(control.StationWithdrawCommand),
		"withdraw with uid": asked(control.StationWithdrawCommand, `{"id":"h-0123456789abcdef","uid":0}`),
		"device without":    question(control.StationDeviceCommand),
		"device with by":    asked(control.StationDeviceCommand, `{"name":"laptop","key":"AAAA","role":"read","by":"other"}`),
		"profile with key":  asked(control.StationProfileCommand, `{"layer":"role","profile":"","password":""}`),
		"profile no UTF-8":  asked(control.StationProfileCommand, "{\"layer\":\"role\",\"profile\":\"\xff\"}"),
		"list with":         asked(control.StationProposalsCommand, `{}`),
	} {
		h := &fakeHost{}
		answers := serveRole(t, h, control.StationRolePropose, line)
		if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != control.CodeBadRequest || len(h.asked) != 0 {
			t.Errorf("%s: answers %+v, asked %v", name, answers, h.asked)
		}
	}
}

func TestTheSizeOfARequestFollowsTheRole(t *testing.T) {
	line := asked(control.StationProposeCommand, `{"action":"user.lock","args":["`+strings.Repeat("a", 60<<10)+`"]}`)
	if a := serveRole(t, &fakeHost{}, control.StationRolePropose, line); len(a) != 1 || !a[0].OK {
		t.Fatalf("propose: %+v", a)
	}
	for role, line := range map[string]string{
		control.StationRoleRead:    line,
		control.StationRolePropose: strings.Repeat("a", control.StationMaxRequest(control.StationRolePropose)+1) + "\n",
	} {
		h := &fakeHost{}
		if a := serveRole(t, h, role, line); len(a) != 1 || a[0].Error == nil || a[0].Error.Code != control.CodeTooLarge || len(h.asked) != 0 {
			t.Fatalf("%s: %+v", role, a)
		}
	}
}

func TestOnlyTheCheckOfAProposalPassesItsTextInOneLine(t *testing.T) {
	for _, c := range []struct {
		err       error
		code, msg string
	}{
		{control.NewError(control.CodeInvalid, "host.reboot cannot\n\x1b[31m be proposed"), control.CodeInvalid, "host.reboot cannot [31m be proposed"},
		{control.NewError(control.CodeProposalLimit, "at most 20"), control.CodeProposalLimit, "at most 20"},
		{control.NewError(control.CodeNotFound, "/var/lib/qhost"), control.CodeNotFound, "no such proposal"},
		{control.NewError(control.CodeNotAllowed, "/var/lib/qhost"), control.CodeNotAllowed, control.ErrNotAllowed().Message},
		{control.NewError(control.CodeInternal, "/var/lib/qhost"), control.CodeInternal, "the host service did not answer the question"},
		{fmt.Errorf("send: %w", control.ErrTooLarge), control.CodeTooLarge, "the request is too large"},
	} {
		a := serve(t, &fakeHost{err: c.err}, question(control.StationProposalsCommand))
		if len(a) != 1 || a[0].Error == nil || a[0].Error.Code != c.code || a[0].Error.Message != c.msg {
			t.Errorf("%v: %+v", c.err, a[0].Error)
		}
	}
}
