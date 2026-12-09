package controlserve

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func rekeyQuestion(key string) string {
	return `{"v":1,"question":"` + control.StationRekeyCommand + `","key":"` + key + `"}` + "\n"
}

func TestASwapOfTheKeyHandsTheBlobOnAndEndsTheSession(t *testing.T) {
	h := &fakeHost{}
	key := authorizedKey(t)
	answers := serve(t, h, question(control.StatusCommand)+rekeyQuestion(key)+question(control.StatusCommand))
	if len(answers) != 2 || !answers[1].OK || string(answers[1].Result) != `{"id":"office","fingerprint":"SHA256:example"}` {
		t.Fatalf("answers = %+v", answers)
	}
	if len(h.rekeys) != 1 || "ssh-ed25519 "+h.rekeys[0] != key || len(h.asked) != 1 {
		t.Fatalf("rekeys %v, asked %v", h.rekeys, h.asked)
	}
}

func TestASwapOfTheKeyRefusesEveryOtherFormAndStillEndsTheSession(t *testing.T) {
	key := authorizedKey(t)
	blob := strings.TrimPrefix(key, "ssh-ed25519 ")
	for name, c := range map[string]struct{ line, code string }{
		"no key":   {`{"v":1,"question":"station.rekey"}` + "\n", control.CodeBadKey},
		"empty":    {rekeyQuestion(""), control.CodeBadKey},
		"no type":  {rekeyQuestion(blob), control.CodeBadKey},
		"comment":  {rekeyQuestion(key + " laptop"), control.CodeBadKey},
		"rsa type": {rekeyQuestion("ssh-rsa " + blob), control.CodeBadKey},
		"old key":  {`{"v":1,"question":"station.rekey","key":"` + key + `","old":"` + key + `"}` + "\n", control.CodeBadRequest},
		"version":  {`{"v":2,"question":"station.rekey","key":"` + key + `"}` + "\n", control.CodeVersion},
	} {
		h := &fakeHost{}
		answers := serve(t, h, c.line+question(control.StatusCommand))
		if len(h.rekeys) != 0 || answers[0].Error == nil || answers[0].Error.Code != c.code {
			t.Errorf("%s: answers %+v, rekeys %v", name, answers, h.rekeys)
		}
		// A refused swap ends the session only once the question is known to be one.
		if ended := len(answers) == 1; ended != (c.code == control.CodeBadKey) {
			t.Errorf("%s: %d answers", name, len(answers))
		}
	}
}

func TestTheKeyFieldBelongsToTheSwapOnly(t *testing.T) {
	key := authorizedKey(t)
	for _, q := range append(control.StationQuestions(), "", "no.such-question") {
		h := &fakeHost{}
		answers := serve(t, h, `{"v":1,"question":"`+q+`","key":"`+key+`"}`+"\n")
		if len(answers) != 1 || answers[0].Error == nil || answers[0].Error.Code != control.CodeBadRequest || len(h.asked)+len(h.rekeys) != 0 {
			t.Fatalf("%q: answers %+v", q, answers)
		}
	}
}

func TestASwapPassesTheCodeOfTheHostServiceWithItsOwnMessage(t *testing.T) {
	line := rekeyQuestion(authorizedKey(t))
	for err, want := range map[error]*control.Error{
		control.NewError(control.CodeNotRekeyable, "/var/lib/secret"): control.ErrNotRekeyable(),
		control.NewError(control.CodeNotAllowed, "/var/lib/secret"):   control.ErrNotAllowed(),
		control.NewError(control.CodeBadKey, "/var/lib/secret"):       control.ErrBadKey(),
		control.NewError("helper-failed", "/var/lib/secret"):          control.NewError("helper-failed", "the host could not swap the key"),
		errors.New("dial /run/qhost-control/control.sock"):            control.NewError(CodeUnavailable, "the host service is not available"),
	} {
		answers := serve(t, &fakeHost{err: err}, line)
		if len(answers) != 1 || answers[0].Error == nil || *answers[0].Error != *want {
			t.Errorf("%v: answers %+v", err, answers)
		}
	}
}
